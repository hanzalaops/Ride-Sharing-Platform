# Location Service

Real-time driver location tracking and ride monitoring service for the Ride-Sharing Platform. Handles WebSocket connections for drivers and customers, Redis GEO indexing for nearby search, and live location broadcasting.

## Features

- **WebSocket Server**: High-performance connections for drivers (location push) and customers (real-time tracking)
- **Redis GEO**: Efficient nearby driver search using Redis GEO commands
- **Redis Streams**: Durable location update stream for replay and analytics
- **Real-time Broadcasting**: Sub-millisecond location updates to subscribed customers
- **Connection Management**: Connection pooling, health checks, auto-reconnection
- **Horizontal Scaling**: Stateless design with Redis Pub/Sub for multi-instance coordination

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                       Location Service                       │
├─────────────────────────────────────────────────────────────┤
│  HTTP API (Gin)           │  WebSocket API                   │
│  /drivers/location        │  /ws/driver (location push)      │
│  /rides/:id/subscribe     │  /ws/customer/ride/:id (tracking)│
│  /rides/:id/tracking      │                                  │
├─────────────────────────────────────────────────────────────┤
│  Service Layer                                               │
│  LocationService │ WebSocketService                          │
├─────────────────────────────────────────────────────────────┤
│  Repository Layer                                            │
│  LocationRepo │ TrackingRepo │ RideTrackingRepo              │
├─────────────────────────────────────────────────────────────┤
│  Redis (GEO, Streams, Pub/Sub, Hashes)  │  NATS (async)     │
│  PostgreSQL (subscriptions)             │                     │
└─────────────────────────────────────────────────────────────┘
```

## Data Flow

```
Driver (every 3-5s)          Location Service           Customer (real-time)
     │                            │                          │
     ├── POST /drivers/location  │                          │
     │   {lat, lng, heading,     │                          │
     │    speed, accuracy}       │                          │
     │                            │                          │
     │                            ├── Update Redis Hash      │
     │                            ├── Update Redis GEO        │
     │                            ├── Append to Redis Stream  │
     │                            ├── Publish to Redis Channel│
     │                            │                          │
     │                            ◄── Broadcast to WebSocket │
     │                            │     Connections            │
     │                            │                          ├── SSE/WebSocket
     │                            │                          │   {driver_lat, driver_lng, 
     │                            │                          │    heading, speed, eta}
     │                            │                          │
```

## Quick Start

### Prerequisites

- Go 1.22+
- PostgreSQL 16+ (with PostGIS)
- Redis 7+ (with GEO + Streams)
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
websocket:
  read_buffer_size: 1024
  write_buffer_size: 1024
  ping_interval: "25s"
  pong_timeout: "60s"
  max_message_size: 512
  max_connections: 10000
  broadcast_interval: "100ms"
```

## API Reference

### Driver Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/drivers/location` | Update driver location (called every 3-5s) |
| GET | `/drivers/location` | Get current driver location |
| GET | `/ws/driver` | WebSocket for location push |

### Customer Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/rides/:id/subscribe` | Subscribe to ride tracking |
| DELETE | `/subscriptions/:id` | Unsubscribe from tracking |
| GET | `/rides/:id/tracking` | Get current ride tracking |
| GET | `/ws/customer/ride/:id` | WebSocket for real-time tracking |

### Stats & Monitoring

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/stats/connections` | Connection statistics |
| GET | `/health` | Liveness probe |
| GET | `/ready` | Readiness probe |

## Request/Response Examples

### Update Driver Location (every 3-5 seconds)

```bash
curl -X POST http://localhost:8084/drivers/location \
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

Response: `204 No Content`

### Subscribe to Ride Tracking (Customer)

```bash
curl -X POST http://localhost:8084/rides/550e8400-e29b-41d4-a716-446655440000/subscribe \
  -H "Authorization: Bearer <token>" \
  -H "X-User-ID: <customer-uuid>"
```

Response:
```json
{
  "subscription_id": "550e8400-e29b-41d4-a716-446655440001",
  "expires_at": "2024-01-15T12:30:00Z"
}
```

### Get Ride Tracking

```bash
curl -X GET http://localhost:8084/rides/550e8400-e29b-41d4-a716-446655440000/tracking \
  -H "Authorization: Bearer <token>" \
  -H "X-User-ID: <customer-uuid>"
```

Response:
```json
{
  "ride_id": "550e8400-e29b-41d4-a716-446655440000",
  "driver_id": "550e8400-e29b-41d4-a716-446655440002",
  "driver_lat": 37.7749,
  "driver_lng": -122.4194,
  "driver_heading": 90.0,
  "driver_speed": 45.0,
  "eta_seconds": 180,
  "status": "active",
  "updated_at": "2024-01-15T10:30:00Z"
}
```

### WebSocket Connection (Driver)

```javascript
const ws = new WebSocket('ws://localhost:8084/ws/driver', {
  headers: {
    'Authorization': 'Bearer <token>',
    'X-Driver-ID': '<driver-uuid>'
  }
});

ws.onopen = () => {
  // Send location every 3 seconds
  setInterval(() => {
    ws.send(JSON.stringify({
      latitude: 37.7749,
      longitude: -122.4194,
      heading: 90.0,
      speed: 45.0,
      accuracy: 5.0
    }));
  }, 3000);
};

ws.onmessage = (event) => {
  const msg = JSON.parse(event.data);
  if (msg.type === 'location_confirmed') {
    console.log('Location confirmed:', msg.payload);
  }
};
```

### WebSocket Connection (Customer)

```javascript
const ws = new WebSocket('ws://localhost:8084/ws/customer/ride/550e8400-e29b-41d4-a716-446655440000', {
  headers: {
    'Authorization': 'Bearer <token>',
    'X-User-ID': '<customer-uuid>'
  }
});

ws.onmessage = (event) => {
  const msg = JSON.parse(event.data);
  if (msg.type === 'driver_location_update') {
    const loc = msg.payload;
    // Update map marker
    updateDriverMarker(loc.latitude, loc.longitude, loc.heading);
    // Update ETA
    updateETA(loc.eta_seconds);
  } else if (msg.type === 'tracking_update') {
    const tracking = msg.payload;
    console.log('Initial tracking:', tracking);
  }
};
```

## Redis Data Structures

| Key Pattern | Type | Purpose |
|-------------|------|---------|
| `driver:location:{driver_id}` | Hash | Current location + metadata |
| `drivers:online:{vehicle_type}` | Sorted Set (GEO) | Nearby driver search |
| `location:updates` | Stream | Durable location history |
| `location:broadcast:{driver_id}` | Channel | Real-time pub/sub |
| `ride:tracking:{ride_id}` | Hash | Current ride tracking state |
| `subscription:{subscription_id}` | Hash | Subscription metadata |
| `ride:subscriptions:{ride_id}` | Set | Active subscriptions for ride |

## Connection Handling

### Driver Connection Flow
```
1. Driver connects to /ws/driver
2. Server validates auth (X-Driver-ID header)
3. Server stores connection in driverConns map
4. Driver sends location updates every 3-5s
5. Server processes each update:
   - Updates Redis Hash (driver:location:{id})
   - Updates Redis GEO (drivers:online:{type})
   - Appends to Redis Stream (location:updates)
   - Broadcasts to subscribed customers
6. Ping/pong every 25s for keepalive
7. On disconnect: cleanup, remove from GEO
```

### Customer Connection Flow
```
1. Customer calls POST /rides/:id/subscribe
2. Server creates subscription (2hr TTL)
3. Customer connects to /ws/customer/ride/:id
4. Server sends initial tracking state
5. Server stores connection in customerConns map
6. Receives real-time driver location updates
7. On disconnect: cleanup, deactivate subscription
```

## Scaling Strategy

### Horizontal Scaling
- **Stateless**: All state in Redis, no local state
- **Redis Pub/Sub**: Cross-instance message broadcasting
- **Sticky Sessions**: Not required - Redis coordinates
- **Load Balancer**: Layer 4 (TCP) or Layer 7 with WebSocket support

### Connection Limits
- Default: 10,000 concurrent connections per instance
- Configure via `websocket.max_connections`
- Monitor via `/stats/connections` endpoint

### Broadcast Optimization
- **Batching**: Updates buffered for 100ms, then batch-sent
- **Filtering**: Only send to relevant subscriptions
- **Compression**: Consider MessagePack for high throughput

## Database Schema

### Location Subscriptions
```sql
CREATE TABLE location_subscriptions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL,
    user_type VARCHAR(50) NOT NULL,
    ride_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL,
    active BOOLEAN NOT NULL DEFAULT TRUE
);
```

## NATS Subjects

| Subject | Purpose |
|---------|---------|
| `location.updates` | Cross-service location broadcasts |
| `rides.driver.notify` | Ride assignment notifications |

## Development

### Project Structure

```
location-service/
├── cmd/main.go                 # Entry point
├── config.yaml                 # Configuration
├── docker-compose.yml          # Local stack
├── Dockerfile                  # Container image
├── Makefile                    # Build commands
├── go.mod / go.sum             # Dependencies
├── internal/
│   ├── config/                 # Configuration loading
│   ├── handler/                # HTTP + WebSocket handlers
│   ├── model/                  # Data models
│   ├── repository/             # Data access (Redis + PostgreSQL)
│   └── service/                # Business logic
└── migrations/                 # SQL migrations
```

### Adding New Endpoints

1. Add protobuf definition in `shared/proto/v1/location.proto` (when created)
2. Run `make proto-gen` in shared module
3. Add repository method in `internal/repository/`
4. Add service method in `internal/service/`
5. Add handler in `internal/handler/`
6. Register route in `cmd/main.go`

## License

Part of Ride-Sharing Platform - Internal Use Only