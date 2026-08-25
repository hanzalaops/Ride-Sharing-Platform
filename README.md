# Production-Grade Ride-Sharing Platform

A cloud-native ride-sharing platform (Uber/Careem-inspired MVP) built to demonstrate production-grade engineering: microservices, event-driven architecture, distributed transactions (Saga), real-time geospatial tracking, and full observability.

> **Portfolio project** designed to demonstrate 3+ years of DevOps / DevSecOps / SRE / Kubernetes engineering. Built application-first; cloud infrastructure (Terraform/AKS) is managed separately.

---

## Features

| Category | What's Included |
|----------|----------------|
| **Auth** | JWT access/refresh tokens, RBAC (customer/driver/admin), API keys with scopes, Ory Kratos + Hydra (OIDC/OAuth2) |
| **Users & Drivers** | Customer profiles, driver profiles with verification workflow, preferences |
| **Driver Ops** | Availability state machine (`offline -> online -> on_trip`), Redis GEO nearby search, ride assignments with 30s timeout, shifts and earnings |
| **Rides** | Event-sourced lifecycle, Saga orchestration with compensation, fare calculation, idempotency keys |
| **Real-Time Location** | WebSocket push (drivers) + tracking (customers), Redis GEO indexing, Redis Streams |
| **Payments** | Provider abstraction (Mock default, zero external deps, Stripe-ready), wallets, top-ups, driver payouts, failure injection |
| **Notifications** | Email (SendGrid/SMTP), SMS (Twilio), Push (Firebase/APNs), In-App - Handlebars templates, rate limiting, retry with backoff, batching |
| **Ratings** | Bidirectional ratings, multi-dimensional scores, driver tiers (Bronze to Platinum), dispute resolution, leaderboards |

## Architecture

```text
                        +---------------+
                        | Kong Gateway  | :8000
                        +-------+-------+
                                |
     +---------+---------+------+--------+----------+-------------+---------+
     v         v         v               v          v             v         v
   Auth      User     Driver           Ride     Location     Payment   Notification  Rating
   :8080     :8081    :8082            :8083    :8084        :8085     :8086         :8087
   (Go)      (Go)     (Go)             (Go)     (Go)         (TS)      (TS)          (Go)
     |         |        |                |        |            |         |             |
     +---------+--------+-------+--------+--------+------------+---------+-------------+
                                |
          +---------------------+---------------------+
          v                     v                     v
    PostgreSQL 16         Redis 7              NATS JetStream
    (+ PostGIS)           (GEO / Streams)      (event bus)
          |
          +- Ory Kratos (:4433) - identity management
          +- Ory Hydra  (:4444) - OAuth2 / OIDC provider
          +- Jaeger (:16686) | Prometheus (:9090) | Grafana (:3000)
```

**Patterns used:** Saga orchestration - Event sourcing - CQRS-lite - Provider abstraction - Idempotency keys - Health probes everywhere

## Tech Stack

| Layer | Technology |
|-------|-----------|
| Languages | Go 1.22+ (core services), TypeScript / Node 20+ (payment, notification) |
| Frameworks | Gin (Go), Fastify (TS), Uber FX (dependency injection) |
| Data | PostgreSQL 16 + PostGIS, Redis 7 (GEO, Streams, Pub/Sub) |
| Messaging | NATS 2.10 + JetStream |
| Identity | Ory Kratos v1.2, Ory Hydra v2.1 |
| API Contracts | Protobuf + Buf (gRPC internal, REST external via gateway) |
| Observability | OpenTelemetry -> Jaeger, Prometheus, Grafana |
| Containers | Multi-stage Dockerfiles, distroless runtime images |
| Local Dev | Docker Compose, hot reload (Air / tsx watch), Makefiles |

## Project Structure

```text
ride-sharing-platform/
+-- services/
|   +-- auth-service/            # JWT, RBAC, API keys, Ory integration
|   +-- user-service/            # Customer/driver profiles and preferences
|   +-- driver-service/          # Availability FSM, Redis GEO, assignments
|   +-- ride-service/            # Event sourcing + Saga orchestration
|   +-- location-service/        # WebSocket, Redis GEO/Streams
|   +-- payment-service/         # Provider pattern (Mock/Stripe), wallets
|   +-- notification-service/    # Multi-channel, templates, retry/batching
|   +-- rating-service/          # Bidirectional ratings, tiers, disputes
+-- shared/
|   +-- proto/v1/                # Protobuf contracts (single source of truth)
|   +-- Makefile                 # buf codegen (Go + TS clients)
+-- infrastructure/
|   +-- kong/kong.yml            # API gateway declarative config
|   +-- otel/                    # OpenTelemetry Collector config
+-- scripts/
|   +-- init-multi-db.sh         # Creates one DB per service + extensions
+-- docker-compose.yml           # Full local stack (all services + infra)
+-- quickstart.sh                # One-command startup with health checks
+-- .env.example                 # Environment template (copy to .env)
+-- roadmap.md                   # Full build roadmap (18 phases)
```

Each service follows the same layout: `cmd/` entry point, `internal/{config,handler,service,repository,model}`, its own `Dockerfile`, `Makefile`, `docker-compose.yml`, and `README.md` with full API docs.

---

## Quick Start

### Prerequisites

| Tool | Version | Check |
|------|---------|-------|
| Docker Desktop | 24+ | `docker --version` |
| Docker Compose | v2.20+ | `docker compose version` |
| Go (only for native runs) | 1.22+ | `go version` |
| Node.js (payment + notification) | 20+ | `node --version` |
| Make (Windows: use Git Bash) | any | `make --version` |

### Option A - One Command (Full Stack)

```bash
git clone https://github.com/your-username/ride-sharing-platform.git
cd ride-sharing-platform

# 1. Configure environment (mock providers work with zero API keys)
cp .env.example .env

# 2. Start everything: infra + all 8 services + observability
./quickstart.sh
# On Windows PowerShell: bash quickstart.sh
```

Verify everything is running:

```bash
docker compose ps                          # all healthy/running
curl http://localhost:8080/health          # auth
curl http://localhost:8085/simulator/state # payment mock state
```

### Option B - Infrastructure Only + Run Services Natively

Best while actively developing one service:

```bash
# 1. Start shared infra
docker compose up -d postgres redis nats ory-kratos ory-hydra jaeger otel-collector

# 2. Run the service you are working on (example: rating)
cd services/rating-service
go mod download
make run        # serves on :8087
make dev        # or hot reload with Air
```

### Option C - Single Service in Docker

```bash
cd services/rating-service
docker compose up -d   # isolated stack from that folder's own compose file
```

> Per-service compose files create isolated networks/databases - great for testing one service alone; cross-service communication needs the root `docker-compose.yml`.

## Service Ports Reference

| Service | HTTP | gRPC | Notes |
|---------|-----:|-----:|-------|
| Auth | 8080 | 9090 | health: GET /health |
| User | 8081 | 9091 | health: GET /health |
| Driver | 8082 | 9092 | health: GET /health |
| Ride | 8083 | 9093 | health: GET /health |
| Location | 8084 | 9094 | WebSocket on same port |
| Payment | 8085 | 9095 | simulator endpoints included |
| Notification | 8086 | 9096 | NATS consumers built in |
| Rating | 8087 | 9097 | leaderboards, disputes |
| Kong Gateway | 8000 | - | admin API on :8001 |
| Ory Kratos | 4433 / 4434 | - | public / admin |
| Ory Hydra | 4444 / 4445 | - | public / admin |
| NATS | 4222 | - | monitoring :8222 |
| PostgreSQL | 5432 | - | postgres / postgres |
| Redis | 6379 | - | no password (dev) |
| Jaeger UI | 16686 | - | distributed tracing |
| OTel Collector | 4317 / 4318 | - | OTLP gRPC / HTTP |
| Prometheus | 9090 | - | metrics |
| Grafana | 3000 | - | admin / admin |

## Smoke Test the Platform

```bash
# 1. Register a customer
curl -X POST http://localhost:8080/auth/register \
  -H "Content-Type: application/json" \
  -d '{"email":"demo@ride.dev","password":"Passw0rd!","role":"customer"}'

# 2. Login (copy access_token from the JSON response)
curl -s -X POST http://localhost:8080/auth/login \
  -H "Content-Type: application/json" \
  -d '{"email":"demo@ride.dev","password":"Passw0rd!"}'

# 3. Process a mock payment (no keys needed)
curl -X POST http://localhost:8085/payments \
  -H "Content-Type: application/json" \
  -d '{"rideId":"550e8400-e29b-41d4-a716-446655440000","customerId":"550e8400-e29b-41d4-a716-446655440001","amount":2500,"currency":"USD","paymentMethodType":"card","idempotencyKey":"smoke-test-1","description":"Smoke test charge"}'

# 4. Inject a payment failure and watch resilience
curl -X POST http://localhost:8085/simulator/failure \
  -H "Content-Type: application/json" \
  -d '{"mode":"card_declined","active":true}'

# 5. Send a test notification (mock channel logs to container stdout)
curl -X POST http://localhost:8086/notifications \
  -H "Content-Type: application/json" \
  -d '{"userId":"550e8400-e29b-41d4-a716-446655440001","userType":"customer","templateId":"ride_requested_email","data":{"customer_name":"Demo"}}'

# 6. Submit a rating
curl -X POST http://localhost:8087/ratings \
  -H "Content-Type: application/json" \
  -d '{"ride_id":"550e8400-e29b-41d4-a716-446655440000","customer_id":"550e8400-e29b-41d4-a716-446655440001","driver_id":"550e8400-e29b-41d4-a716-446655440002","overall_rating":5,"comment":"Great ride"}'
```

Then open **Jaeger** at http://localhost:16686, pick a service, and click *Find Traces* to see end-to-end distributed traces.


## Common Operations

```bash
# View logs of a specific service (follow mode)
docker compose logs -f ride-service

# Rebuild one service after code changes
docker compose up -d --build ride-service

# Stop everything (keeps data volumes)
docker compose down

# Full reset - WARNING: deletes all databases and data volumes
docker compose down -v

# Scale a service horizontally (load testing)
docker compose up -d --scale location-service=3

# Regenerate protobuf clients after editing shared/proto
cd shared && make proto-gen

# Run unit tests for one service
cd services/rating-service && make test

# Inspect a service container interactively
docker exec -it rideshare-postgres psql -U postgres -d rating_service
```

## Secrets and Environment

- Copy `.env.example` to `.env` and fill values before using non-mock providers.
- **Every external provider defaults to a mock implementation** - the entire platform runs locally with zero API keys.
- Switching to real providers is one config change (see each service README):
  - Payment: `PAYMENT_PROVIDER=stripe` + `STRIPE_API_KEY`
  - Notifications: set provider per channel (`sendgrid`, `twilio`, `firebase`) + keys in `.env`
- `.env` is git-ignored. Never commit real secrets.
- Ory Kratos/Hydra dev configs contain placeholder secrets in `services/auth-service/config/` - replace them before any non-local deployment.

## Documentation

| Doc | Location |
|-----|----------|
| Per-service API reference | `services/<name>/README.md` |
| Protobuf contracts | `shared/proto/v1/` |
| Build roadmap (18 phases) | `roadmap.md` |
| API gateway config | `infrastructure/kong/kong.yml` |
| Tracing config | `infrastructure/otel/otel-collector-config.yaml` |

## Roadmap Highlights

The platform follows an 18-phase build plan (`roadmap.md`) from application MVP through GitOps, SRE practices, disaster recovery, and portfolio artifacts:

1. Application MVP (all 8 services) - **complete**
2. Docker + local orchestration - **complete**
3. Terraform/Azure provisioning (VNet, AKS, managed services)
4. Kubernetes manifests + Helm charts + Flux GitOps
5. CI/CD with security gates (Trivy, Semgrep, Gitleaks, Checkov)
6. Observability hardening (SLOs, error budgets, alerting)
7. Chaos engineering and zero-downtime deploy demos
8. DR testing, cost optimization reports, LinkedIn case studies

## License

This project is for portfolio/educational purposes.

