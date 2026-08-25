# Auth Service

Authentication and authorization service for the Ride-Sharing Platform. Provides user registration, login, JWT token management, API keys, and integrates with Ory Kratos (identity) and Ory Hydra (OAuth2/OIDC).

## Features

- **User Authentication**: Email/password registration and login
- **JWT Tokens**: Access tokens (15min) + Refresh tokens (7 days)
- **Role-Based Access**: Customer, Driver, Admin roles
- **API Keys**: Service-to-service authentication with scopes
- **OIDC Integration**: Ory Kratos + Hydra for production-grade identity
- **Security**: bcrypt password hashing, token rotation, revocation
- **Observability**: Structured logging, health checks, request IDs

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                        Auth Service                          │
├─────────────────────────────────────────────────────────────┤
│  HTTP API (Gin)          │  gRPC API (Future)               │
│  /auth/register          │  AuthService.ValidateToken       │
│  /auth/login             │  AuthService.GetUserInfo         │
│  /auth/refresh           │  AuthService.RefreshToken        │
│  /auth/logout            │  AuthService.RevokeToken         │
│  /auth/me                │  AuthService.CreateAPIKey        │
│  /auth/api-keys          │  AuthService.ValidateAPIKey      │
├─────────────────────────────────────────────────────────────┤
│  Service Layer                                              │
│  AuthService (business logic, token management)             │
├─────────────────────────────────────────────────────────────┤
│  Repository Layer                                           │
│  UserRepo │ RefreshTokenRepo │ APIKeyRepo                    │
├─────────────────────────────────────────────────────────────┤
│  PostgreSQL (Users, Tokens, API Keys)  │  Redis (Sessions)  │
└─────────────────────────────────────────────────────────────┘
```

## Quick Start

### Prerequisites

- Go 1.22+
- PostgreSQL 16+
- Redis 7+
- Docker & Docker Compose (for full stack)

### Local Development

```bash
# 1. Start dependencies
docker-compose up -d postgres redis ory-kratos ory-hydra

# 2. Run migrations (auto-run on startup)
# Or manually:
make migrate-up

# 3. Run service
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
  dbname: "auth_service"

jwt:
  secret_key: "your-strong-random-secret-key-min-32-chars"
  access_token_ttl: "15m"
  refresh_token_ttl: "168h"
```

### Environment Variables

All config can be overridden with `AUTH_` prefix:

```bash
AUTH_DATABASE_HOST=localhost
AUTH_JWT_SECRET_KEY=your-secret
AUTH_LOG_LEVEL=debug
```

## API Reference

### Public Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/auth/register` | Register new user |
| POST | `/auth/login` | Login and get tokens |
| POST | `/auth/refresh` | Refresh access token |
| POST | `/auth/logout` | Revoke refresh token |

### Protected Endpoints (Require Bearer Token)

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/auth/logout-all` | Revoke all user tokens |
| GET | `/auth/me` | Get current user profile |

### Admin Endpoints (Require Admin Role)

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/auth/api-keys` | Create API key |
| GET | `/auth/api-keys` | List API keys |
| DELETE | `/auth/api-keys/:id` | Revoke API key |

### Health Checks

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/health` | Liveness probe |
| GET | `/ready` | Readiness probe |

## Request/Response Examples

### Register

```bash
curl -X POST http://localhost:8080/auth/register \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user@example.com",
    "phone": "+1234567890",
    "password": "securepassword123",
    "role": "customer"
  }'
```

Response:
```json
{
  "user_id": "550e8400-e29b-41d4-a716-446655440000",
  "email": "user@example.com",
  "role": "customer",
  "created_at": "2024-01-15T10:30:00Z"
}
```

### Login

```bash
curl -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{
    "email": "user@example.com",
    "password": "securepassword123"
  }'
```

Response:
```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9...",
  "refresh_token": "dGhpcyBpcyBhIHJlZnJlc2ggdG9rZW4...",
  "expires_in": 900,
  "token_type": "Bearer"
}
```

### Use Access Token

```bash
curl -X GET http://localhost:8080/auth/me \
  -H "Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9..."
```

### Create API Key (Admin)

```bash
curl -X POST http://localhost:8080/auth/api-keys \
  -H "Authorization: Bearer <admin-token>" \
  -H "Content-Type: application/json" \
  -d '{
    "name": "ride-service",
    "service_name": "ride-service",
    "scopes": ["rides:read", "rides:write"],
    "ttl_seconds": 0
  }'
```

Response (key only shown once!):
```json
{
  "key_id": "550e8400-e29b-41d4-a716-446655440001",
  "name": "ride-service",
  "key": "rk_live_abc123...",
  "service_name": "ride-service",
  "scopes": ["rides:read", "rides:write"],
  "created_at": "2024-01-15T10:30:00Z"
}
```

## Database Schema

### Users
```sql
CREATE TABLE users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email VARCHAR(255) UNIQUE NOT NULL,
    phone VARCHAR(50) UNIQUE,
    password_hash VARCHAR(255) NOT NULL,
    role VARCHAR(50) NOT NULL DEFAULT 'customer',
    email_verified BOOLEAN NOT NULL DEFAULT FALSE,
    phone_verified BOOLEAN NOT NULL DEFAULT FALSE,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    last_login_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);
```

### Refresh Tokens
```sql
CREATE TABLE refresh_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash VARCHAR(64) UNIQUE NOT NULL,
    user_agent TEXT,
    ip_address INET,
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

### API Keys
```sql
CREATE TABLE api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name VARCHAR(255) NOT NULL,
    key_hash VARCHAR(64) UNIQUE NOT NULL,
    key_prefix VARCHAR(20) NOT NULL,
    service_name VARCHAR(100) NOT NULL,
    scopes TEXT[] NOT NULL DEFAULT '{}',
    expires_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ
);
```

## Testing

```bash
# Run all tests
make test

# Run with coverage
go test -v -coverprofile=coverage.out ./...
go tool cover -html=coverage.out

# Run integration tests (requires running services)
go test -v -tags=integration ./...
```

## Docker

```bash
# Build image
make docker-build

# Run with compose
make docker-run

# Stop
make docker-stop
```

## Ory Integration

### Kratos (Identity)
- Public API: `http://localhost:4433`
- Admin API: `http://localhost:4434`
- Handles: Registration, login, recovery, verification, sessions

### Hydra (OAuth2/OIDC)
- Public API: `http://localhost:4444`
- Admin API: `http://localhost:4445`
- Handles: OAuth2 flows, token introspection, JWKS

### Client Registration

```bash
# Register OAuth2 client for a service
curl -X POST http://localhost:4445/admin/clients \
  -H "Content-Type: application/json" \
  -d '{
    "client_id": "ride-service",
    "client_secret": "secret",
    "grant_types": ["client_credentials", "authorization_code", "refresh_token"],
    "response_types": ["code", "token"],
    "scope": "rides:read rides:write",
    "redirect_uris": ["http://localhost:8080/callback"],
    "token_endpoint_auth_method": "client_secret_post"
  }'
```

## Security Checklist

- [ ] Use strong JWT secret (32+ chars, random)
- [ ] Enable HTTPS in production
- [ ] Set secure cookie flags (Secure, HttpOnly, SameSite)
- [ ] Configure rate limiting on auth endpoints
- [ ] Enable audit logging for sensitive operations
- [ ] Rotate secrets regularly
- [ ] Use Ory Kratos/Hydra for production identity management
- [ ] Implement MFA for admin accounts
- [ ] Monitor failed login attempts
- [ ] Set up alerting for security events

## Development

### Project Structure

```
auth-service/
├── cmd/main.go                 # Entry point
├── config.yaml                 # Configuration
├── docker-compose.yml          # Local stack
├── Dockerfile                  # Container image
├── Makefile                    # Build commands
├── go.mod / go.sum             # Dependencies
├── config/
│   ├── kratos/                 # Ory Kratos config
│   └── hydra/                  # Ory Hydra config
├── internal/
│   ├── config/                 # Configuration loading
│   ├── handler/                # HTTP handlers
│   ├── middleware/             # Auth, logging, recovery
│   ├── model/                  # Data models
│   ├── repository/             # Data access
│   └── service/                # Business logic
└── migrations/                 # SQL migrations
```

### Adding New Endpoints

1. Add protobuf definition in `shared/proto/v1/auth.proto`
2. Run `make proto-gen` in shared module
3. Add repository method in `internal/repository/`
4. Add service method in `internal/service/`
5. Add handler in `internal/handler/`
6. Register route in `cmd/main.go`

## License

Part of Ride-Sharing Platform - Internal Use Only