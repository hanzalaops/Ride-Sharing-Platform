# User Service

User profile management service for the Ride-Sharing Platform. Handles customer profiles, driver profiles, and user preferences.

## Features

- **Customer Profiles**: Name, phone, avatar, preferences
- **Driver Profiles**: License, vehicle info, verification status
- **Preferences**: Notification settings, language, currency, vehicle preference
- **Verification Workflow**: Pending → Approved/Rejected/Expired
- **gRPC + REST**: Full API compatibility

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                        User Service                          │
├─────────────────────────────────────────────────────────────┤
│  HTTP API (Gin)          │  gRPC API (Generated from proto)  │
│  /customers              │  UserService.CreateCustomer       │
│  /drivers                │  UserService.GetCustomer          │
│  /preferences            │  UserService.UpdateCustomer       │
│                          │  UserService.CreateDriverProfile  │
│                          │  UserService.GetDriverProfile     │
│                          │  UserService.UpdateDriverProfile  │
├─────────────────────────────────────────────────────────────┤
│  Service Layer                                              │
│  CustomerService │ DriverService │ PreferencesService       │
├─────────────────────────────────────────────────────────────┤
│  Repository Layer                                           │
│  CustomerRepo │ DriverRepo │ PreferencesRepo                 │
├─────────────────────────────────────────────────────────────┤
│  PostgreSQL (profiles, preferences)  │  Redis (cache)       │
└─────────────────────────────────────────────────────────────┘
```

## Quick Start

### Prerequisites

- Go 1.22+
- PostgreSQL 16+ (with PostGIS)
- Redis 7+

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

Copy `config.yaml` and modify:

```yaml
database:
  host: "localhost"
  port: 5432
  user: "postgres"
  password: "postgres"
  dbname: "user_service"

auth:
  jwt_secret: "your-strong-random-secret-key"
  auth_service: "localhost:9090"  # Auth service gRPC
```

## API Reference

### Customer Endpoints

| Method | Endpoint | Description | Auth |
|--------|----------|-------------|------|
| POST | `/customers` | Create customer profile | ✓ |
| GET | `/customers/me` | Get own profile | ✓ |
| PUT | `/customers/me` | Update own profile | ✓ |
| DELETE | `/customers/me` | Delete own profile | ✓ |
| GET | `/customers/:id` | Get profile by ID | ✓ |
| GET | `/customers` | List all (admin) | ✓ |

### Driver Endpoints

| Method | Endpoint | Description | Auth |
|--------|----------|-------------|------|
| POST | `/drivers` | Create driver profile | ✓ |
| GET | `/drivers/me` | Get own driver profile | ✓ |
| PUT | `/drivers/me` | Update own driver profile | ✓ |
| GET | `/drivers/:id` | Get driver profile by ID | ✓ |
| PUT | `/drivers/:id/verification` | Update verification (admin) | ✓ |
| GET | `/drivers` | List drivers (admin) | ✓ |

### Preferences Endpoints

| Method | Endpoint | Description | Auth |
|--------|----------|-------------|------|
| GET | `/preferences` | Get preferences | ✓ |
| PUT | `/preferences` | Update preferences | ✓ |

### Health Checks

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/health` | Liveness probe |
| GET | `/ready` | Readiness probe |

## Request/Response Examples

### Create Customer Profile

```bash
curl -X POST http://localhost:8081/customers \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{
    "first_name": "John",
    "last_name": "Doe",
    "phone": "+1234567890",
    "avatar_url": "https://example.com/avatar.jpg"
  }'
```

Response:
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "user_id": "550e8400-e29b-41d4-a716-446655440001",
  "first_name": "John",
  "last_name": "Doe",
  "phone": "+1234567890",
  "avatar_url": "https://example.com/avatar.jpg",
  "created_at": "2024-01-15T10:30:00Z"
}
```

### Create Driver Profile

```bash
curl -X POST http://localhost:8081/drivers \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{
    "license_number": "DL123456789",
    "license_expiry": "2026-12-31",
    "vehicle_id": "VEH001",
    "vehicle_type": "sedan",
    "vehicle_plate": "ABC1234",
    "vehicle_color": "black",
    "vehicle_year": 2022
  }'
```

Response:
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440002",
  "user_id": "550e8400-e29b-41d4-a716-446655440001",
  "license_number": "DL123456789",
  "license_expiry": "2026-12-31",
  "vehicle_id": "VEH001",
  "vehicle_type": "sedan",
  "vehicle_plate": "ABC1234",
  "vehicle_color": "black",
  "vehicle_year": 2022,
  "verification_status": "pending",
  "created_at": "2024-01-15T10:30:00Z"
}
```

### Update Driver Verification (Admin)

```bash
curl -X PUT http://localhost:8081/drivers/550e8400-e29b-41d4-a716-446655440002/verification \
  -H "Authorization: Bearer <admin-token>" \
  -H "Content-Type: application/json" \
  -d '{"status": "approved"}'
```

### Get Preferences

```bash
curl -X GET http://localhost:8081/preferences \
  -H "Authorization: Bearer <token>"
```

Response:
```json
{
  "user_id": "550e8400-e29b-41d4-a716-446655440001",
  "preferred_vehicle": "sedan",
  "notification_enabled": true,
  "language": "en",
  "currency": "USD"
}
```

### Update Preferences

```bash
curl -X PUT http://localhost:8081/preferences \
  -H "Authorization: Bearer <token>" \
  -H "Content-Type: application/json" \
  -d '{
    "preferred_vehicle": "suv",
    "notification_enabled": true,
    "language": "es",
    "currency": "EUR"
  }'
```

## Database Schema

### Customers
```sql
CREATE TABLE customers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID UNIQUE NOT NULL,
    first_name VARCHAR(100) NOT NULL,
    last_name VARCHAR(100) NOT NULL,
    phone VARCHAR(50),
    avatar_url VARCHAR(500),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### Driver Profiles
```sql
CREATE TABLE driver_profiles (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID UNIQUE NOT NULL,
    license_number VARCHAR(100) NOT NULL,
    license_expiry DATE NOT NULL,
    vehicle_id VARCHAR(100),
    vehicle_type VARCHAR(50),  -- sedan, suv, van, bike
    vehicle_plate VARCHAR(50),
    vehicle_color VARCHAR(50),
    vehicle_year INTEGER,
    verification_status VARCHAR(50) NOT NULL DEFAULT 'pending',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### Customer Preferences
```sql
CREATE TABLE customer_preferences (
    user_id UUID PRIMARY KEY,
    preferred_vehicle VARCHAR(50),
    notification_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    language VARCHAR(10) NOT NULL DEFAULT 'en',
    currency VARCHAR(10) NOT NULL DEFAULT 'USD',
    metadata JSONB NOT NULL DEFAULT '{}',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

## gRPC API

Defined in `shared/proto/v1/user.proto`:

```protobuf
service UserService {
  rpc CreateCustomer(CreateCustomerRequest) returns (Customer);
  rpc GetCustomer(GetCustomerRequest) returns (Customer);
  rpc UpdateCustomer(UpdateCustomerRequest) returns (Customer);
  rpc DeleteCustomer(DeleteCustomerRequest) returns (Empty);
  rpc ListCustomers(ListCustomersRequest) returns (ListCustomersResponse);

  rpc CreateDriverProfile(CreateDriverProfileRequest) returns (DriverProfile);
  rpc GetDriverProfile(GetDriverProfileRequest) returns (DriverProfile);
  rpc UpdateDriverProfile(UpdateDriverProfileRequest) returns (DriverProfile);
  rpc GetDriverProfileByUserId(GetDriverProfileByUserIdRequest) returns (DriverProfile);

  rpc GetProfile(GetProfileRequest) returns (Profile);
}
```

## Verification Workflow

```
┌─────────┐     ┌─────────┐     ┌─────────┐
│ Pending │────▶│Approved │     │ Rejected│
└─────────┘     └─────────┘     └─────────┘
    │              │                 │
    │         ┌────┴────┐            │
    │         │         │            │
    ▼         ▼         ▼            ▼
  Submit   Approve   Reject        Expire
  Docs     (Admin)   (Admin)       (Auto)
```

## Vehicle Types

| Type | Description |
|------|-------------|
| `sedan` | Standard 4-door car |
| `suv` | SUV / crossover |
| `van` | Minivan / passenger van |
| `bike` | Motorcycle / scooter |

## Development

### Project Structure

```
user-service/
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
│   ├── repository/             # Data access
│   └── service/                # Business logic
└── migrations/                 # SQL migrations
```

### Adding New Endpoints

1. Add protobuf definition in `shared/proto/v1/user.proto`
2. Run `make proto-gen` in shared module
3. Add repository method in `internal/repository/`
4. Add service method in `internal/service/`
5. Add handler in `internal/handler/`
6. Register route in `cmd/main.go`

## License

Part of Ride-Sharing Platform - Internal Use Only