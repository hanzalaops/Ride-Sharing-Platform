# Rating Service

Bidirectional rating system for the Ride-Sharing Platform. Handles driver-to-customer and customer-to-driver ratings with multi-dimensional scoring, driver tier system, dispute resolution, and aggregate analytics.

## Features

- **Bidirectional Ratings**: Driver→Customer and Customer→Driver
- **Multi-dimensional Scoring**: Overall, Driving, Cleanliness, Communication, Punctuality, Safety
- **Driver Tier System**: Bronze → Silver → Gold → Platinum with configurable thresholds
- **Dispute Resolution**: Full dispute lifecycle with evidence and resolution tracking
- **Aggregate Analytics**: Rolling averages, percentile ranks, distribution analysis
- **Event Sourcing**: Complete audit trail of rating lifecycle events
- **Real-time Leaderboards**: Top drivers by tier and rating
- **Idempotency**: Duplicate protection via idempotency keys

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                      Rating Service                          │
├─────────────────────────────────────────────────────────────┤
│  HTTP API (Gin)          │  gRPC API (Generated from proto) │
│  /ratings                │  RatingService.SubmitRating       │
│  /drivers                │  RatingService.GetRating          │
│  /disputes               │  RatingService.SubmitDispute      │
├─────────────────────────────────────────────────────────────┤
│  Service Layer                                                │
│  RatingService (business logic, aggregation, disputes)       │
├─────────────────────────────────────────────────────────────┤
│  Repository Layer                                             │
│  RatingRepo │ DriverProfileRepo │ DisputeRepo │ EventRepo    │
├─────────────────────────────────────────────────────────────┤
│  PostgreSQL (ratings, profiles, disputes)  │  Redis (cache) │
└─────────────────────────────────────────────────────────────┘
```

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

Copy `config.yaml` and modify:

```yaml
rating:
  default_rating: 5.0
  min_rating: 1
  max_rating: 5
  driver_tier_thresholds:
    bronze: 3.5
    silver: 4.0
    gold: 4.5
    platinum: 4.8
  aggregation_interval: "5m"
```

### Environment Variables

```bash
RATING_SERVER_HOST=0.0.0.0
RATING_SERVER_PORT=8087
RATING_DATABASE_HOST=localhost
RATING_DATABASE_PORT=5432
RATING_DATABASE_USER=postgres
RATING_DATABASE_PASSWORD=postgres
RATING_DATABASE_DBNAME=rating_service
RATING_REDIS_HOST=redis
RATING_REDIS_PORT=6379
RATING_NATS_URL=nats://localhost:4222
RATING_AUTH_JWT_SECRET=dev-secret-change-in-production
RATING_AUTH_AUTH_SERVICE=localhost:9090
RATING_LOG_LEVEL=debug
RATING_LOG_FORMAT=console
```

## API Reference

### Rating Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/ratings` | Submit driver rating (customer→driver) |
| POST | `/ratings/customer` | Submit customer rating (driver→customer) |
| GET | `/ratings/:id` | Get rating by ID |
| GET | `/ratings/ride/:id` | Get rating for ride |
| GET | `/ratings` | List ratings (with filters) |
| POST | `/ratings/:id/dispute` | Submit dispute |
| GET | `/ratings/:id/dispute` | Get dispute |
| PUT | `/ratings/:id/dispute/resolve` | Resolve dispute |

### Driver Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/drivers/leaderboard` | Top drivers |
| GET | `/drivers/tier/:tier` | Drivers by tier |
| GET | `/drivers/:id/profile` | Driver profile |
| GET | `/drivers/:id/rating/aggregate` | Aggregate rating |

### Dispute Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/ratings/:id/dispute` | Submit dispute |
| GET | `/ratings/:id/dispute` | Get dispute |
| PUT | `/ratings/:id/dispute/resolve` | Resolve dispute |

### Health Checks

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/health` | Liveness probe |
| GET | `/ready` | Readiness probe |

## Request/Response Examples

### Submit Driver Rating

```bash
curl -X POST http://localhost:8087/ratings \
  -H "Content-Type: application/json" \
  -H "X-User-ID: 550e8400-e29b-41d4-a716-446655440001" \
  -d '{
    "ride_id": "550e8400-e29b-41d4-a716-446655440000",
    "customer_id": "550e8400-e29b-41d4-a716-446655440001",
    "driver_id": "550e8400-e29b-41d4-a716-446655440002",
    "overall_rating": 5,
    "driving_rating": 5,
    "cleanliness_rating": 4,
    "communication_rating": 5,
    "punctuality_rating": 4,
    "safety_rating": 5,
    "comment": "Excellent driver, very professional!",
    "idempotency_key": "unique-key-123"
  }'
```

Response:
```json
{
  "rating_id": "550e8400-e29b-41d4-a716-446655440003",
  "ride_id": "550e8400-e29b-41d4-a716-446655440000",
  "customer_id": "550e8400-e29b-41d4-a716-446655440001",
  "driver_id": "550e8400-e29b-41d4-a716-446655440002",
  "overall_rating": 5,
  "status": "submitted",
  "submitted_at": "2024-01-15T10:30:00Z"
}
```

### Submit Customer Rating

```bash
curl -X POST http://localhost:8087/ratings/customer \
  -H "Content-Type: application/json" \
  -H "X-User-ID: 550e8400-e29b-41d4-a716-446655440002" \
  -d '{
    "ride_id": "550e8400-e29b-41d4-a716-446655440000",
    "driver_id": "550e8400-e29b-41d4-a716-446655440002",
    "customer_id": "550e8400-e29b-41d4-a716-446655440001",
    "overall_rating": 4,
    "comment": "Polite and safe driving",
    "idempotency_key": "unique-key-456"
  }'
```

### Submit Dispute

```bash
curl -X POST http://localhost:8087/ratings/550e8400-e29b-41d4-a716-446655440003/dispute \
  -H "Content-Type: application/json" \
  -d '{
    "disputer_id": "550e8400-e29b-41d4-a716-446655440001",
    "reason": "Driver took longer route",
    "evidence": "GPS shows 2km longer route"
  }'
```

### Resolve Dispute (Admin)

```bash
curl -X PUT http://localhost:8087/ratings/550e8400-e29b-41d4-a716-446655440003/dispute/resolve \
  -H "Content-Type: application/json" \
  -H "X-User-ID: 550e8400-e29b-41d4-a716-446655440003" \
  -H "X-User-Type: admin" \
  -d '{
    "resolution": "Partial refund issued",
    "resolver_id": "550e8400-e29b-41d4-a716-446655440003"
  }'
```

### Get Driver Profile

```bash
curl -X GET http://localhost:8087/drivers/550e8400-e29b-41d4-a716-446655440002/profile
```

### Get Driver Aggregate Rating

```bash
curl -X GET http://localhost:8087/drivers/550e8400-e29b-41d4-a716-446655440002/rating/aggregate
```

Response:
```json
{
  "entity_id": "550e8400-e29b-41d4-a716-446655440002",
  "entity_type": "driver",
  "overall_average": 4.7,
  "total_ratings": 127,
  "rating_distribution": {"1": 2, "2": 3, "3": 12, "4": 45, "5": 65},
  "dimension_averages": {
    "driving": 4.8,
    "cleanliness": 4.6,
    "communication": 4.7,
    "punctuality": 4.5,
    "safety": 4.9
  },
  "last_updated": "2024-01-15T10:30:00Z"
}
```

### Get Driver Leaderboard

```bash
curl -X GET "http://localhost:8087/drivers/leaderboard?limit=10"
```

### Get Drivers by Tier

```bash
curl -X GET "http://localhost:8087/drivers/tier/gold?limit=20"
```

## Database Schema

### Ratings
```sql
CREATE TABLE ratings (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ride_id UUID NOT NULL,
    rater_id UUID NOT NULL,
    ratee_id UUID NOT NULL,
    type VARCHAR(50) NOT NULL DEFAULT 'driver_to_customer',
    overall_rating INT NOT NULL CHECK (overall_rating >= 1 AND overall_rating <= 5),
    driving_rating INT CHECK (driving_rating >= 1 AND driving_rating <= 5),
    cleanliness_rating INT CHECK (cleanliness_rating >= 1 AND cleanliness_rating <= 5),
    communication_rating INT CHECK (communication_rating >= 1 AND communication_rating <= 5),
    punctuality_rating INT CHECK (punctuality_rating >= 1 AND punctuality_rating <= 5),
    safety_rating INT CHECK (safety_rating >= 1 AND safety_rating <= 5),
    comment TEXT,
    status VARCHAR(50) NOT NULL DEFAULT 'pending',
    submitted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### Driver Profiles
```sql
CREATE TABLE driver_profiles (
    driver_id UUID PRIMARY KEY,
    current_tier VARCHAR(50) NOT NULL DEFAULT 'bronze',
    overall_rating DECIMAL(3,2) NOT NULL DEFAULT 5.0,
    total_ratings BIGINT NOT NULL DEFAULT 0,
    driving_avg DECIMAL(3,2),
    cleanliness_avg DECIMAL(3,2),
    communication_avg DECIMAL(3,2),
    punctuality_avg DECIMAL(3,2),
    safety_avg DECIMAL(3,2),
    completed_rides BIGINT NOT NULL DEFAULT 0,
    cancelled_rides BIGINT NOT NULL DEFAULT 0,
    last_calculated TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### Rating Disputes
```sql
CREATE TABLE rating_disputes (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    rating_id UUID NOT NULL REFERENCES ratings(id) ON DELETE CASCADE,
    disputer_id UUID NOT NULL,
    reason TEXT NOT NULL,
    evidence TEXT,
    status VARCHAR(50) NOT NULL DEFAULT 'open',
    resolution TEXT,
    resolved_by UUID,
    resolved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### Rating Events (Event Sourcing)
```sql
CREATE TABLE rating_events (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    event_type VARCHAR(100) NOT NULL,
    payload JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

## Tier Thresholds

| Tier | Minimum Rating |
|------|----------------|
| Bronze | < 3.5 |
| Silver | ≥ 3.5 |
| Gold | ≥ 4.0 |
| Platinum | ≥ 4.5 |

## Development

### Project Structure

```
rating-service/
├── cmd/main.go                 # Entry point
├── config.yaml                 # Configuration
├── docker-compose.yml          # Local stack
├── Dockerfile                  # Container image
├── Makefile                    # Build commands
├── go.mod / go.sum             # Dependencies
├── config.yaml                 # Configuration
├── internal/
│   ├── config/                 # Configuration loading
│   ├── handler/                # HTTP handlers
│   ├── model/                  # Data models
│   ├── repository/             # Data access
│   └── service/                # Business logic
└── migrations/                 # SQL migrations
```

### Adding New Endpoints

1. Add protobuf definition in `shared/proto/v1/rating.proto`
2. Run `make proto-gen` in shared module
3. Add repository method in `internal/repository/`
4. Add service method in `internal/service/`
5. Add handler in `internal/handler/`
6. Register route in `cmd/main.go`

## License

Part of Ride-Sharing Platform - Internal Use Only