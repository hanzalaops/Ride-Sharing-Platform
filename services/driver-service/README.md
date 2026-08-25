# Driver Service

Driver availability, location tracking, ride assignment, and earnings management service for the Ride-Sharing Platform.

## Features

- **Availability State Machine**: offline → online → on_trip → online/offline
- **Real-time Location**: Redis GEO for efficient nearby driver search
- **Ride Assignment**: Timeout-based assignment with accept/reject/expire
- **Shift Tracking**: Online duration, ride count, earnings per shift
- **Earnings Management**: Daily earnings with platform fee calculation

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                        Driver Service                        │
├─────────────────────────────────────────────────────────────┤
│  HTTP API (Gin)                                             │
│  /drivers/availability  /drivers/location                    │
│  /drivers/assignments   /drivers/shifts                      │
│  /drivers/earnings                                            │
├─────────────────────────────────────────────────────────────┤
│  Service Layer                                               │
│  AvailabilityService │ LocationService │ AssignmentService   │
│  EarningsService                                              │
├─────────────────────────────────────────────────────────────┤
│  Repository Layer                                            │
│  AvailabilityRepo │ LocationRepo │ AssignmentRepo            │
│  ShiftRepo │ EarningsRepo                                      │
├─────────────────────────────────────────────────────────────┤
│  PostgreSQL (persistent)  │  Redis (GEO, cache, real-time)  │
└─────────────────────────────────────────────────────────────┘
```

## State Machine

```
┌─────────┐     GoOnline     ┌────────┐     Assigned      ┌─────────┐
│ Offline │ ──────────────▶  │ Online │ ───────────────▶  │ On Trip │
└─────────┘                  └────────┘                   └─────────┘
     ▲                         │    ▲                         │
     │                         │    │                         │
     └──────── GoOffline ─────┘    └──────── Complete ──────┘
              (if not on trip)            (or GoOffline)
```

Valid transitions:
- `offline` → `online`
- `online` → `offline` (if no active ride)
- `online` → `on_trip` (when ride accepted)
- `on_trip` → `online` (when ride completed)
- `on_trip` → `offline` (when ride completed + driver goes offline)

## Quick Start

### Prerequisites

- Go 1.22+
- PostgreSQL 16+ (with PostGIS)
- Redis 7+ (with GEO support)

### Local Development

```bash
# 1. Start dependencies
docker-compose up -d postgres redis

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
  search_radius_km: 5.0          # Search radius for nearby drivers
  max_drivers_to_notify: 5       # Max drivers to notify per ride
  driver_response_timeout_sec: 30 # Time driver has to accept/reject
  max_concurrent_rides: 1        # Max rides per driver at once
```

## API Reference

### Availability Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/drivers/availability/online` | Go online |
| POST | `/drivers/availability/offline` | Go offline |
| GET | `/drivers/availability` | Get current availability |

### Shift Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/drivers/shifts` | Start shift |
| PUT | `/drivers/shifts/current` | End current shift |
| GET | `/drivers/shifts` | Get shift history |

### Location Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/drivers/location` | Update location (called every 3-5s) |
| GET | `/drivers/location` | Get current location |

### Assignment Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/drivers/assignments/pending` | Get pending ride assignments |
| POST | `/drivers/assignments/:id/accept` | Accept ride assignment |
| POST | `/drivers/assignments/:id/reject` | Reject ride assignment |

### Earnings Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/drivers/earnings` | Get today's earnings |
| GET | `/drivers/earnings/history` | Get earnings history |
| GET | `/drivers/earnings/total` | Get lifetime earnings |

### Health Checks

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/health` | Liveness probe |
| GET | `/ready` | Readiness probe |

## Request/Response Examples

### Go Online

```bash
curl -X POST http://localhost:8082/drivers/availability/online \
  -H "Authorization: Bearer <token>" \
  -H "X-Driver-ID: <driver-uuid>" \
  -H "Content-Type: application/json" \
  -d '{
    "vehicle_id": "VEH001",
    "vehicle_type": "sedan"
  }'
```

Response:
```json
{
  "driver_id": "550e8400-e29b-41d4-a716-446655440000",
  "status": "online",
  "vehicle_id": "VEH001",
  "vehicle_type": "sedan",
  "updated_at": "2024-01-15T10:30:00Z"
}
```

### Update Location (called every 3-5 seconds)

```bash
curl -X POST http://localhost:8082/drivers/location \
  -H "Authorization: Bearer <token>" \
  -H "X-Driver-ID: <driver-uuid>" \
  -H "Content-Type: application/json" \
  -d '{
    "latitude": 37.7749,
    "longitude": -122.4194,
    "heading": 90.0,
    "speed": 45.0,
    "accuracy": 5.0
  }'
```

### Get Pending Assignments

```bash
curl -X GET http://localhost:8082/drivers/assignments/pending \
  -H "Authorization: Bearer <token>" \
  -H "X-Driver-ID: <driver-uuid>"
```

Response:
```json
{
  "data": [
    {
      "id": "550e8400-e29b-41d4-a716-446655440001",
      "ride_id": "550e8400-e29b-41d4-a716-446655440002",
      "driver_id": "550e8400-e29b-41d4-a716-446655440000",
      "status": "pending",
      "assigned_at": "2024-01-15T10:30:00Z",
      "expires_at": "2024-01-15T10:30:30Z"
    }
  ]
}
```

### Accept Assignment

```bash
curl -X POST http://localhost:8082/drivers/assignments/550e8400-e29b-41d4-a716-446655440001/accept \
  -H "Authorization: Bearer <token>" \
  -H "X-Driver-ID: <driver-uuid>"
```

### Get Today's Earnings

```bash
curl -X GET http://localhost:8082/drivers/earnings \
  -H "Authorization: Bearer <token>" \
  -H "X-Driver-ID: <driver-uuid>"
```

Response:
```json
{
  "driver_id": "550e8400-e29b-41d4-a716-446655440000",
  "date": "2024-01-15",
  "ride_count": 12,
  "gross_amount": 15000,
  "platform_fee": 3000,
  "net_amount": 12000,
  "currency": "USD"
}
```

### Get Earnings History

```bash
curl -X GET "http://localhost:8082/drivers/earnings/history?from=2024-01-01&to=2024-01-15" \
  -H "Authorization: Bearer <token>" \
  -H "X-Driver-ID: <driver-uuid>"
```

## Redis GEO Indexing

The service uses Redis GEO commands for efficient nearby driver search:

```bash
# Add driver to GEO index (automatic when online + location update)
GEOADD drivers:online:sedan -122.4194 37.7749 "driver-uuid"

# Search nearby drivers (automatic when ride requested)
GEOSEARCH drivers:online:sedan FROMLONLAT -122.4194 37.7749 BYRADIUS 5 km ASC COUNT 5
```

Keys used:
- `driver:availability:{driver_id}` - Hash with status, vehicle info
- `driver:location:{driver_id}` - Hash with lat, lng, heading, speed
- `drivers:online:{vehicle_type}` - Sorted set (GEO) for nearby search

## Database Schema

### Driver Availability
```sql
CREATE TABLE driver_availability (
    driver_id UUID PRIMARY KEY,
    status VARCHAR(50) NOT NULL DEFAULT 'offline',
    vehicle_id VARCHAR(100) NOT NULL,
    vehicle_type VARCHAR(50) NOT NULL,
    current_ride_id UUID,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### Ride Assignments
```sql
CREATE TABLE ride_assignments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ride_id UUID NOT NULL,
    driver_id UUID NOT NULL,
    status VARCHAR(50) NOT NULL DEFAULT 'pending',
    assigned_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    responded_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ NOT NULL
);
```

### Driver Shifts
```sql
CREATE TABLE driver_shifts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    driver_id UUID NOT NULL,
    started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    ended_at TIMESTAMPTZ,
    total_online_sec BIGINT NOT NULL DEFAULT 0,
    total_rides INT NOT NULL DEFAULT 0,
    total_earnings BIGINT NOT NULL DEFAULT 0
);
```

### Driver Earnings
```sql
CREATE TABLE driver_earnings (
    driver_id UUID NOT NULL,
    date DATE NOT NULL,
    ride_count INT NOT NULL DEFAULT 0,
    gross_amount BIGINT NOT NULL DEFAULT 0,
    platform_fee BIGINT NOT NULL DEFAULT 0,
    net_amount BIGINT NOT NULL DEFAULT 0,
    currency VARCHAR(10) NOT NULL DEFAULT 'USD',
    PRIMARY KEY (driver_id, date)
);
```

## Assignment Flow

```
1. Ride Service creates assignment
   └── POST /internal/assignments (ride_id, driver_id, timeout)

2. Driver receives assignment via WebSocket/polling
   └── GET /drivers/assignments/pending

3. Driver accepts/rejects
   └── POST /drivers/assignments/:id/accept|reject

4. On accept:
   ├── Driver status → on_trip
   ├── Other pending assignments for ride → expired
   └── Ride Service notified

5. On reject/expire:
   ├── Assignment status → rejected/expired
   └── Ride Service finds next driver

6. On ride complete:
   ├── Assignment status → completed
   ├── Driver status → online
   └── Earnings recorded
```

## Development

### Project Structure

```
driver-service/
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
│   └── service/                # Business logic
└── migrations/                 # SQL migrations
```

### Adding New Endpoints

1. Add protobuf definition in `shared/proto/v1/driver.proto` (when created)
2. Run `make proto-gen` in shared module
3. Add repository method in `internal/repository/`
4. Add service method in `internal/service/`
5. Add handler in `internal/handler/`
6. Register route in `cmd/main.go`

## License

Part of Ride-Sharing Platform - Internal Use Only