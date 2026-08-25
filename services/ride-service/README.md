# Ride Service

Core ride lifecycle management service for the Ride-Sharing Platform. Implements event-sourced ride lifecycle with saga pattern orchestration for distributed transactions.

## Features

- **Event Sourcing**: Complete audit trail of ride lifecycle events
- **Saga Pattern**: Distributed transaction orchestration with compensation
- **Driver Matching**: Geo-based matching with timeout and retry logic
- **Real-time Updates**: Redis pub/sub for live ride tracking
- **Idempotency**: Duplicate request prevention via idempotency keys
- **Fare Calculation**: Dynamic pricing based on distance/time

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                        Ride Service                          │
├─────────────────────────────────────────────────────────────┤
│  HTTP API (Gin)           │  gRPC API (Generated from proto) │
│  /rides                   │  RideService.RequestRide         │
│  /driver/rides            │  RideService.GetRide             │
│  /rides/:id/stream        │  RideService.AcceptRide          │
│                           │  RideService.StartRide           │
│                           │  RideService.CompleteRide        │
├─────────────────────────────────────────────────────────────┤
│  Service Layer                                               │
│  RideService (business logic, fare calc, authorization)      │
├─────────────────────────────────────────────────────────────┤
│  Saga Orchestrator (distributed transactions)                │
│  MatchDriver → NotifyDriver → DriverResponse → StartTrip     │
│  → CompleteTrip → ProcessPayment → SendNotification          │
├─────────────────────────────────────────────────────────────┤
│  Repository Layer                                            │
│  RideRepo │ EventRepo │ SagaRepo │ MatchingRepo              │
├─────────────────────────────────────────────────────────────┤
│  PostgreSQL (events, sagas, rides)  │  Redis (cache, pub/sub)│
│  NATS JetStream (async messaging)   │                         │
└─────────────────────────────────────────────────────────────┘
```

## Ride Lifecycle (Event Sourcing)

```
Requested → Matched → Accepted → Arrived → Started → Completed
    │                                                        │
    └───────────── Cancelled ────────────────────────────────┘
    (at any point before Completed)
```

Each transition emits an event stored in `ride_events` table for complete audit trail.

## Saga Orchestration

```
┌─────────────────────────────────────────────────────────────┐
│                    Ride Saga States                          │
├─────────────────────────────────────────────────────────────┤
│  Pending → InProgress → Completed                            │
│                  ↓                                           │
│             Compensating → Failed                            │
└─────────────────────────────────────────────────────────────┘
```

### Saga Steps

| Step | Action | Compensation |
|------|--------|--------------|
| `match_driver` | Find nearby drivers | Cancel matching |
| `notify_driver` | Send ride offer via NATS | Notify driver of cancellation |
| `driver_response` | Wait for accept/reject (30s) | Timeout → retry or next driver |
| `start_trip` | Driver confirms pickup | N/A (trip started) |
| `complete_trip` | Trip finished, calculate fare | N/A (trip completed) |
| `process_payment` | Charge customer | Refund if needed |
| `send_notification` | Notify both parties | Retry notification |

## Quick Start

### Prerequisites

- Go 1.22+
- PostgreSQL 16+ (with PostGIS)
- Redis 7+
- NATS 2.10+ with JetStream

### Local Development

```bash
# 1. Start dependencies
docker-compose up -d postgres redis nats

# 2. Run migrations (auto-run on startup)
# Or manually:
make migrate-up

# 3. Generate protobuf (from shared)
make proto-gen

# 4. Run service
make run
# Or with hot reload:
make dev
```

### Configuration

```yaml
matching:
  search_radius_km: 5.0
  max_drivers_to_notify: 5
  driver_response_timeout_sec: 30

saga:
  step_timeout_sec: 30
  max_retries: 3
  compensation_timeout_sec: 60
```

## API Reference

### Customer Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/rides` | Request a ride |
| GET | `/rides` | List rides |
| GET | `/rides/:id` | Get ride details |
| POST | `/rides/:id/cancel` | Cancel ride |
| POST | `/rides/:id/rate` | Rate completed ride |
| GET | `/rides/:id/stream` | SSE real-time updates |

### Driver Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/driver/rides` | Get assigned rides |
| POST | `/driver/rides/:id/accept` | Accept ride |
| POST | `/driver/rides/:id/start` | Start trip |
| POST | `/driver/rides/:id/complete` | Complete trip |
| POST | `/driver/rides/:id/reject` | Reject ride |

### Health Checks

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/health` | Liveness probe |
| GET | `/ready` | Readiness probe |

## Request/Response Examples

### Request Ride

```bash
curl -X POST http://localhost:8083/rides \
  -H "Authorization: Bearer <token>" \
  -H "X-User-ID: <customer-uuid>" \
  -H "Content-Type: application/json" \
  -d '{
    "pickup_lat": 37.7749,
    "pickup_lng": -122.4194,
    "pickup_address": "123 Market St, San Francisco, CA",
    "dropoff_lat": 37.7849,
    "dropoff_lng": -122.4094,
    "dropoff_address": "456 Mission St, San Francisco, CA",
    "payment_method_id": "pm_123",
    "vehicle_type": "sedan",
    "idempotency_key": "unique-request-key"
  }'
```

Response:
```json
{
  "ride_id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "requested",
  "pickup": {"latitude": 37.7749, "longitude": -122.4194, "address": "123 Market St..."},
  "dropoff": {"latitude": 37.7849, "longitude": -122.4094, "address": "456 Mission St..."},
  "fare": {"amount": 1500, "currency": "USD"},
  "requested_at": "2024-01-15T10:30:00Z"
}
```

### Accept Ride (Driver)

```bash
curl -X POST http://localhost:8083/driver/rides/550e8400-e29b-41d4-a716-446655440000/accept \
  -H "Authorization: Bearer <token>" \
  -H "X-Driver-ID: <driver-uuid>"
```

### Start Trip (Driver)

```bash
curl -X POST http://localhost:8083/driver/rides/550e8400-e29b-41d4-a716-446655440000/start \
  -H "Authorization: Bearer <token>" \
  -H "X-Driver-ID: <driver-uuid>" \
  -H "Content-Type: application/json" \
  -d '{"latitude": 37.7749, "longitude": -122.4194}'
```

### Complete Trip (Driver)

```bash
curl -X POST http://localhost:8083/driver/rides/550e8400-e29b-41d4-a716-446655440000/complete \
  -H "Authorization: Bearer <token>" \
  -H "X-Driver-ID: <driver-uuid>" \
  -H "Content-Type: application/json" \
  -d '{
    "latitude": 37.7849,
    "longitude": -122.4094,
    "distance_meters": 2500,
    "duration_seconds": 600
  }'
```

### Rate Ride

```bash
curl -X POST http://localhost:8083/rides/550e8400-e29b-41d4-a716-446655440000/rate \
  -H "Authorization: Bearer <token>" \
  -H "X-User-ID: <customer-uuid>" \
  -H "Content-Type: application/json" \
  -d '{"rating": 5, "feedback": "Great ride!"}'
```

### Real-time Updates (SSE)

```bash
curl -N http://localhost:8083/rides/550e8400-e29b-41d4-a716-446655440000/stream \
  -H "Authorization: Bearer <token>" \
  -H "X-User-ID: <customer-uuid>"
```

Events:
```
event: location_update
data: {"ride_id":"...","driver_id":"...","latitude":37.7749,"longitude":-122.4194,"timestamp":"..."}

event: status_change
data: {"ride_id":"...","status":"accepted","timestamp":"..."}
```

## Fare Calculation

```go
// Base fare + distance + time
total = base_fare + (distance_km * per_km_rate) + (duration_min * per_min_rate)

// With surge multiplier
total = (base + distance + time) * surge_multiplier / 100 - discount
```

Default rates (configurable):
- Base fare: $3.00
- Per km: $1.50
- Per minute: $0.30

## NATS JetStream Subjects

| Subject | Purpose |
|---------|---------|
| `rides.matching.request` | Request driver matching |
| `rides.matching.result.<ride_id>` | Matching result |
| `rides.driver.notify` | Notify driver of ride offer |
| `rides.driver.response.<ride_id>` | Driver accept/reject |
| `payments.process` | Process payment |
| `payments.result.<ride_id>` | Payment result |
| `notifications.send` | Send notifications |

## Database Schema

### Rides
```sql
CREATE TABLE rides (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    customer_id UUID NOT NULL,
    driver_id UUID,
    status VARCHAR(50) NOT NULL DEFAULT 'requested',
    pickup_lat DOUBLE PRECISION NOT NULL,
    pickup_lng DOUBLE PRECISION NOT NULL,
    pickup_address VARCHAR(500),
    dropoff_lat DOUBLE PRECISION NOT NULL,
    dropoff_lng DOUBLE PRECISION NOT NULL,
    dropoff_address VARCHAR(500),
    fare_amount BIGINT NOT NULL DEFAULT 0,
    fare_currency VARCHAR(10) NOT NULL DEFAULT 'USD',
    distance_meters BIGINT,
    duration_seconds BIGINT,
    requested_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    matched_at TIMESTAMPTZ,
    accepted_at TIMESTAMPTZ,
    arrived_at TIMESTAMPTZ,
    started_at TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    cancellation_reason VARCHAR(100),
    cancelled_by VARCHAR(50),
    payment_method_id VARCHAR(255),
    payment_status VARCHAR(50) NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### Ride Events (Event Store)
```sql
CREATE TABLE ride_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ride_id UUID NOT NULL REFERENCES rides(id) ON DELETE CASCADE,
    event_type VARCHAR(100) NOT NULL,
    event_data JSONB NOT NULL DEFAULT '{}',
    sequence INT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### Ride Sagas
```sql
CREATE TABLE ride_sagas (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ride_id UUID NOT NULL REFERENCES rides(id) ON DELETE CASCADE,
    current_step VARCHAR(100) NOT NULL,
    state VARCHAR(50) NOT NULL DEFAULT 'pending',
    step_data JSONB NOT NULL DEFAULT '{}',
    compensation_data JSONB NOT NULL DEFAULT '{}',
    retry_count INT NOT NULL DEFAULT 0,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

## Development

### Project Structure

```
ride-service/
├── cmd/main.go                 # Entry point
├── config.yaml                 # Configuration
├── docker-compose.yml          # Local stack
├── Dockerfile                  # Container image
├── Makefile                    # Build commands
├── go.mod / go.sum             # Dependencies
├── internal/
│   ├── config/                 # Configuration loading
│   ├── handler/                # HTTP handlers
│   ├── model/                  # Data models
│   ├── repository/             # Data access (PostgreSQL + Redis)
│   ├── saga/                   # Saga orchestrator
│   └── service/                # Business logic
└── migrations/                 # SQL migrations
```

### Adding New Endpoints

1. Add protobuf definition in `shared/proto/v1/ride.proto`
2. Run `make proto-gen` in shared module
3. Add repository method in `internal/repository/`
4. Add service method in `internal/service/`
5. Add handler in `internal/handler/`
6. Register route in `cmd/main.go`

## License

Part of Ride-Sharing Platform - Internal Use Only