# Ride-Sharing Platform MVP - Step-by-Step Build Roadmap

> **Philosophy**: Build the application first, then operate it like production. Every infrastructure decision solves a real application problem.

---

## Phase 0: Foundation (Week 1)

### 0.1 Repository Structure
```
ride-sharing-platform/
├── services/                    # Microservices (each independently deployable)
│   ├── auth-service/
│   ├── user-service/
│   ├── driver-service/
│   ├── ride-service/
│   ├── location-service/
│   ├── payment-service/
│   ├── notification-service/
│   └── rating-service/
├── shared/                      # Shared libraries (protobuf, types, utils)
├── infrastructure/              # Terraform, K8s manifests (added LATER)
├── docs/
│   ├── adr/                     # Architecture Decision Records
│   ├── runbooks/
│   └── architecture.md
├── .github/workflows/           # CI/CD pipelines
└── docker-compose.yml           # Local development stack
```

### 0.2 Technology Decisions (Document in ADRs)
| Component | Choice | Rationale |
|-----------|--------|-----------|
| Language (Core) | Go 1.22+ | High throughput, concurrency, small images |
| Language (API) | TypeScript/Node.js 20+ | Velocity, shared types with frontend |
| API Protocol | gRPC + REST (gRPC-Gateway) | Internal gRPC, external REST |
| Database | PostgreSQL 16 + PostGIS | ACID, spatial queries, mature |
| Cache/Realtime | Redis 7 (Stack) | GEO, Streams, Pub/Sub in one |
| Message Bus | NATS JetStream | Lightweight, persistence, replay |
| Auth | Ory Kratos + Hydra | OIDC certified, no custom auth |
| Observability | OpenTelemetry (std) | Vendor-neutral, CNCF graduated |

### 0.3 Shared Contracts First
- Define **protobuf** schemas for all service APIs
- Define **event schemas** (CloudEvents format) for async communication
- Generate Go/TS clients from protobuf
- **Deliverable**: `shared/proto/` with `buf.yaml`, `Makefile` for codegen

---

## Phase 1: Core Domain & Database (Week 1-2)

### 1.1 Database Schema (PostgreSQL + PostGIS)
```sql
-- Core tables with proper indexes, constraints, RLS policies
-- Enable PostGIS extension for geospatial queries
-- Tables: users, drivers, rides, ride_events, payments, ratings, notifications
-- Event sourcing: ride_events table as source of truth for ride lifecycle
```

### 1.2 Domain Models (Go + TypeScript)
- **User**: Profile, auth linkage, roles (customer/driver/admin)
- **Driver**: Profile, verification status, vehicle, availability state machine
- **Ride**: Lifecycle (requested → matched → accepted → started → completed/cancelled)
- **Location**: Driver position (lat/lng, heading, speed, updated_at)
- **Payment**: Transaction, status, provider reference, idempotency key
- **Rating**: Ride linkage, score, comment, rater/type

### 1.3 Database Migrations
- Use **golang-migrate** or **Atlas** for versioned migrations
- **Deliverable**: `migrations/` with up/down SQL, CI runs migrations on test DB

---

## Phase 2: Auth Service (Week 2)

### 2.1 Ory Kratos + Hydra Setup (Docker Compose)
- Kratos: Identity management (registration, login, password reset, MFA)
- Hydra: OAuth2/OIDC provider (tokens, consent, scopes)
- Configure SQL backend (PostgreSQL)

### 2.2 Auth Service (Go)
- **Endpoints**: `/health`, `/ready`, `/auth/validate` (JWT verification)
- **Middleware**: JWT validation, role extraction, request ID propagation
- **Integration**: Calls Kratos admin API for user management
- **Deliverable**: Working auth with JWT issuance/validation, unit tests >80%

---

## Phase 3: User & Driver Services (Week 2-3)

### 3.1 User Service (TypeScript/Node + Fastify)
- **REST API**: CRUD for customer profiles
- **gRPC**: `GetUser`, `UpdateProfile`, `DeleteUser`
- **Events**: Publishes `UserCreated`, `UserUpdated` to NATS
- **Auth**: Requires valid JWT, users can only access own data

### 3.2 Driver Service (Go - State Machine Critical)
- **State Machine**: `offline` → `online` → `on_trip` → `online`/`offline`
- **REST API**: Profile, vehicle, documents, availability toggle
- **gRPC**: `GetDriver`, `UpdateAvailability`, `GetNearbyDrivers` (geospatial)
- **Redis GEO**: `GEOADD` driver location, `GEORADIUS` for matching
- **Events**: `DriverAvailabilityChanged`, `DriverLocationUpdated`
- **Deliverable**: Driver goes online/offline, location updates <100ms latency

---

## Phase 4: Ride Service - The Core (Week 3-4)

### 4.1 Ride Lifecycle (Event Sourcing)
```
Requested → [Match Driver] → Matched → [Driver Accepts] → Accepted
                                                    ↓
                                              [Driver Rejects/Timeout] → Matched (retry)
                                                    ↓
                                                Started → [Complete] → Completed
                                                    ↓
                                              [Cancel] → Cancelled
```

### 4.2 Ride Service (Go)
- **Command API** (REST): `POST /rides` (request), `POST /rides/{id}/accept`, `POST /rides/{id}/start`, `POST /rides/{id}/complete`, `POST /rides/{id}/cancel`
- **Query API** (gRPC): `GetRide`, `ListRides`, `GetRideStatus`
- **Saga Orchestrator**: Coordinates Driver + Payment + Notification
- **Matching Algorithm**: Redis GEORADIUS → filter by vehicle/rating → notify top N
- **Events**: Publishes all ride state changes to NATS JetStream
- **Idempotency**: All mutating endpoints require `Idempotency-Key` header

### 4.3 Critical Business Logic
- **Matching**: Fair dispatch (closest available, not just first)
- **Timeouts**: Driver has 30s to accept → auto-reject → next driver
- **Concurrency**: Optimistic locking on ride state transitions
- **Deliverable**: End-to-end ride flow working locally with `docker-compose up`

---

## Phase 5: Location Service (Week 4)

### 5.1 Real-Time Driver Location (Go + WebSocket)
- **WebSocket Server**: `/ws/location` - drivers push location every 3-5s
- **Redis GEO**: `GEOADD drivers:online {lng} {lat} {driver_id}` (TTL 30s)
- **Redis Streams**: `location:updates` for ride-service consumption
- **gRPC**: `StreamDriverLocation` (server-streaming for customer tracking)
- **Horizontal Scaling**: Sticky sessions via consistent hashing or Redis Pub/Sub fan-out
- **Deliverable**: 1000 concurrent driver connections, <50ms broadcast latency

---

## Phase 6: Payment & Notification Services (Week 4-5)

### 6.1 Payment Service (TypeScript - Simulated)
- **Endpoints**: `POST /payments` (initiate), `GET /payments/{id}`, `POST /payments/{id}/refund`
- **Simulation**: Random success/failure (configurable), webhook callback
- **Idempotency**: Critical - same ride = same payment attempt
- **Events**: Consumes `RideCompleted` → creates payment → publishes `PaymentCompleted/Failed`
- **Deliverable**: Payment flow integrates with ride completion

### 6.2 Notification Service (Go - Async Worker)
- **Consumers**: NATS JetStream push consumers for all ride events
- **Channels**: Push (Firebase/APNs), SMS (Twilio sim), Email (SendGrid sim), In-app
- **Templates**: Go templates per event type + locale
- **Deliverable**: Notifications fire on ride state changes

---

## Phase 7: Rating Service (Week 5)

### 7.1 Rating Service (TypeScript)
- **Endpoints**: `POST /ratings` (customer rates driver, driver rates customer), `GET /ratings/{ride_id}`
- **Aggregation**: Background job computes driver/customer average ratings
- **Events**: Consumes `RideCompleted` → creates rating records → publishes `RatingSubmitted`
- **Deliverable**: Ratings flow completes the ride loop

---

## Phase 8: API Gateway & Integration (Week 5-6)

### 8.1 Kong API Gateway (Docker Compose → K8s later)
- **Routes**: `/auth/*` → auth-service, `/users/*` → user-service, `/drivers/*` → driver-service, `/rides/*` → ride-service, `/payments/*` → payment-service, `/ratings/*` → rating-service
- **Plugins**: JWT validation, rate limiting, request/response transform, correlation ID
- **WebSocket Upgrade**: `/ws/*` → location-service

### 8.2 End-to-End Integration Tests
- **Test Scenarios**: Full ride flow, driver rejection, cancellation, concurrent rides
- **Tools**: `testcontainers-go` + `pytest`/`vitest` for contract tests
- **Deliverable**: `make test-integration` passes locally

---

## Phase 9: Docker & Local Dev Stack (Week 6)

### 9.1 Production-Grade Dockerfiles (Multi-stage)
```dockerfile
# Build stage
FROM golang:1.22-alpine AS builder
# ... build with CGO_ENABLED=0

# Runtime stage (distroless or alpine)
FROM gcr.io/distroless/static-debian12
COPY --from=builder /app/binary /app/binary
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/binary"]
```

### 9.2 docker-compose.yml (Complete Local Stack)
```yaml
services:
  postgres: { image: postgis/postgis:16-3.4, ... }
  redis: { image: redis:7-alpine, ... }
  nats: { image: nats:2.10-jetstream, ... }
  ory-kratos: { ... }
  ory-hydra: { ... }
  kong: { ... }
  auth-service: { build: ./services/auth-service, ... }
  user-service: { build: ./services/user-service, ... }
  driver-service: { build: ./services/driver-service, ... }
  ride-service: { build: ./services/ride-service, ... }
  location-service: { build: ./services/location-service, ... }
  payment-service: { build: ./services/payment-service, ... }
  notification-service: { build: ./services/notification-service, ... }
  rating-service: { build: ./services/rating-service, ... }
```

### 9.3 Local Development Experience
- `make dev` → starts everything with hot reload (Air for Go, nodemon for TS)
- `make test` → unit + integration tests
- `make migrate` → runs DB migrations
- **Deliverable**: New developer runs `make dev` and has full stack in <3 min

---

## Phase 10: Frontend MVP (Week 6-7) - Optional but High Impact

### 10.1 Customer App (React + TypeScript + Vite + Tailwind)
- **Pages**: Login/Register, Ride Request (map + fare estimate), Live Tracking, Ride History, Profile
- **State**: TanStack Query + WebSocket for real-time updates
- **Map**: MapLibre GL (free) or Mapbox

### 10.2 Driver App (React Native / Expo or PWA)
- **Pages**: Login, Verification, Go Online/Offline, Ride Requests (accept/reject), Active Trip, Earnings
- **Location**: Background location updates (expo-location or Capacitor)

### 10.3 Admin Dashboard (React + Admin UI kit)
- **Views**: Users, Drivers, Active Rides, Metrics, System Health

---

## Phase 11: CI/CD Pipeline (Week 7) - NOW Infrastructure

### 11.1 GitHub Actions Workflows
```
.github/workflows/
├── ci.yml              # PR: lint, test, build, scan
├── cd-dev.yml          # Main: deploy to dev AKS
├── cd-prod.yml         # Tag: deploy to prod (manual approval)
├── security.yml        # Scheduled: Trivy, Gitleaks, dependency review
└── load-test.yml       # Manual: k6 against staging
```

### 11.2 Pipeline Stages (ci.yml)
1. **Lint**: `golangci-lint`, `eslint`, `buf lint` (protobuf)
2. **Unit Test**: `go test ./... -coverprofile=coverage.out`, `vitest run --coverage`
3. **Build**: Multi-arch Docker images (`docker buildx`)
4. **Security Scan**: Trivy (fs + image), Syft (SBOM), Gitleaks
5. **Sign**: Cosign keyless signing (GitHub OIDC)
6. **Publish**: Push to GHCR/ACR with digest tags
7. **Contract Test**: Pact or gRPC reflection tests against published images

### 11.3 Dagger.io (Local = CI)
- All pipeline steps as Dagger functions
- `dagger call test` runs locally exactly like CI

---

## Phase 12: Infrastructure as Code (Week 8) - TERRAFORM NOW

### 12.1 Terraform Modules (Reusable)
```
infrastructure/terraform/
├── modules/
│   ├── vpc/              # VNet, subnets, NAT, NSGs
│   ├── aks/              # AKS cluster, node pools, workload identity
│   ├── acr/              # Container registry, geo-replication
│   ├── postgresql/       # Flexible Server, private endpoint, firewall
│   ├── redis/            # Managed Redis, private endpoint
│   ├── keyvault/         # Key Vault, access policies, rotation
│   ├── servicebus/       # Namespace, topics, subscriptions
│   ├── monitoring/       # Log Analytics, Managed Prometheus, Grafana
│   └── frontdoor/        # Front Door, WAF, custom domains
├── environments/
│   ├── dev/
│   │   ├── main.tf
│   │   ├── variables.tf
│   │   └── terraform.tfvars
│   └── prod/
└── providers.tf
```

### 12.2 Key Terraform Practices
- **Workload Identity**: AKS OIDC issuer → Azure AD federated credentials → no secrets
- **Private Endpoints**: All PaaS resources (PG, Redis, Key Vault, ACR) private only
- **Module Versioning**: Git tags, source = `git::https://...//modules/aks?ref=v1.2.0`
- **Plan-Only CI**: `terraform plan` on PR, `apply` on merge to main (dev) / tag (prod)

---

## Phase 13: Kubernetes Deployment (Week 8-9)

### 13.1 Helm Charts (Per Service + Umbrella)
```
infrastructure/helm/
├── ride-sharing/              # Umbrella chart
│   ├── Chart.yaml
│   ├── values.yaml
│   ├── values-dev.yaml
│   ├── values-prod.yaml
│   └── templates/             # Shared: namespace, networkpolicies, servicemonitor
├── auth-service/
├── user-service/
├── driver-service/
├── ride-service/
├── location-service/
├── payment-service/
├── notification-service/
└── rating-service/
```

### 13.2 Production K8s Manifests (Per Service)
- **Deployment**: Resources (requests/limits), probes (startup/ready/live), pod disruption budget
- **Service**: ClusterIP, headless for gRPC
- **Ingress**: Kong/Envoy annotations, TLS, rate limits
- **ConfigMap/Secret**: ExternalSecrets operator → Key Vault
- **HPA**: Custom metrics (ride queue depth, WebSocket connections) via KEDA
- **NetworkPolicy**: Default deny, explicit allow per service
- **ServiceAccount**: Workload Identity annotation

### 13.3 GitOps with Flux (or Argo CD)
- **Flux**: `GitRepository` → `Kustomization` → applies Helm releases
- **Environments**: `flux-system` + `dev` + `prod` namespaces
- **Deliverable**: `git push` → Flux reconciles → running in AKS

---

## Phase 14: Observability Stack (Week 9)

### 14.1 OpenTelemetry Instrumentation (All Services)
- **Traces**: W3C TraceContext propagation, semantic conventions
- **Metrics**: RED (Rate, Errors, Duration) + business metrics (active_rides, driver_online)
- **Logs**: Structured JSON, correlation IDs, log levels

### 14.2 Collector + Backend (Managed or Self-Hosted)
- **OTEL Collector**: DaemonSet + Deployment (gateway)
- **Backend**: Azure Monitor (Managed Prometheus/Grafana) or self-hosted Mimir/Tempo/Loki
- **Dashboards**: Service overview, ride funnel, driver availability, error budgets
- **Alerts**: PrometheusRule → Alertmanager → PagerDuty/Slack

### 14.3 Distributed Tracing Demo
- Single ride request trace: Gateway → Ride → Driver → Location → PG → NATS → Notification
- **Deliverable**: Grafana Tempo trace view showing 423ms total, bottlenecks identified

---

## Phase 15: Reliability & SRE (Week 10)

### 15.1 SLIs/SLOs (Documented in `docs/slo.md`)
| SLI | SLO | Measurement |
|-----|-----|-------------|
| Ride API Availability | 99.9% | HTTP 5xx < 0.1% over 30d |
| Ride Request P95 Latency | <300ms | Histogram bucket |
| Driver Match Success | 95% in 30s | Business metric |
| Payment Success | 99.5% | PaymentCompleted/Total |

### 15.2 Error Budgets & Burn Rate Alerts
- **Fast burn**: 2% budget in 1h → page
- **Slow burn**: 10% budget in 6h → ticket

### 15.3 Chaos Engineering (LitmusChaos or Custom)
| Experiment | Hypothesis | Success Criteria |
|------------|------------|------------------|
| Kill ride-service pod | Kubernetes restarts, traffic continues | 0 failed requests, <30s recovery |
| Add 500ms latency to driver-service | Circuit breaker triggers, fallback works | P99 <2s, no cascade |
| Sever PostgreSQL connection | Retry + circuit breaker, queue buffers | No data loss, auto-recover |
| Fill Redis memory | Eviction policy works, GEO still works | Matching latency <100ms |

### 15.4 Zero-Downtime Deploy Demo
- **Strategy**: Canary (Istio) → 10% → 50% → 100% with automated metric gates
- **Validation**: k6 smoke test + error budget check before promotion
- **Deliverable**: Video of deploy with live traffic, zero errors

---

## Phase 16: Disaster Recovery & Cost (Week 10-11)

### 16.1 DR Strategy
- **RPO**: 15 min (PostgreSQL PITR, Redis AOF)
- **RTO**: 30 min (Terraform reapply + DB restore)
- **Test**: Monthly restore to staging, validate data integrity

### 16.2 Cost Optimization
- **Dev**: Spot instances, scale to zero nights/weekends (KEDA cron)
- **Prod**: Reserved instances, right-sizing via VPA
- **Tracking**: Azure Cost Management → Grafana dashboard
- **Deliverable**: Monthly cost report with optimization decisions

---

## Phase 17: Portfolio Artifacts (Week 11-12)

### 17.1 Documentation
- `docs/architecture.md` - C4 diagrams (Context, Container, Component, Code)
- `docs/security.md` - Threat model, controls, compliance
- `docs/observability.md` - Dashboards, alerts, runbooks
- `docs/disaster-recovery.md` - RPO/RTO, restore procedures
- `docs/cost-optimization.md` - Decisions, savings, trade-offs

### 17.2 Demo Videos (2 min each)
1. **Traffic Spike**: k6 100→2000 req/s, HPA scales 2→12 pods
2. **Pod Kill**: `kubectl delete pod`, traffic continues, replacement ready
3. **Security Gate**: PR with vulnerability → pipeline blocks → fix → passes
4. **Zero-Downtime Deploy**: Canary with live traffic, auto-promote
5. **Distributed Trace**: Open trace, find bottleneck, explain fix

### 17.3 LinkedIn/Resume Content
- **Project Summary**: "Built production-grade ride-sharing platform on AKS with event-driven microservices, GitOps, SLI/SLO-based SRE, chaos engineering"
- **Metrics**: "10K req/s, P95 180ms, 99.97% availability, $47/month dev cost"
- **Links**: GitHub repo, demo videos, architecture diagram

---

## Phase 18: Final Definition of Done Checklist

- [ ] Customer requests ride → driver matched → trip completes end-to-end
- [ ] Real-time driver location updates across multiple replicas
- [ ] Payment + notification events processed asynchronously
- [ ] System runs on AKS (dev + prod environments via Terraform)
- [ ] CI/CD builds, scans, signs, deploys on merge/tag
- [ ] No secrets in source control (Key Vault + Workload Identity)
- [ ] Grafana shows system health, business metrics, SLI compliance
- [ ] Distributed trace follows ride request across all services
- [ ] Load test causes controlled autoscaling (HPA + KEDA)
- [ ] Pod/service failure detected and auto-recovered (<30s)
- [ ] New version deployed without planned downtime (canary)
- [ ] Documented backup/restore test succeeds
- [ ] Azure costs tracked, environment destroyable/recreatable via Terraform
- [ ] Architecture diagrams, runbooks, chaos reports, cost logs published

---

## Execution Order Summary

| Week | Focus | Key Deliverable |
|------|-------|-----------------|
| 1 | Repo, contracts, DB schema, migrations | `shared/proto/`, `migrations/`, `docker-compose.yml` |
| 2 | Auth, User, Driver services | Working auth + user/driver CRUD + availability |
| 3-4 | Ride service (core), Location service | Full ride lifecycle + real-time tracking |
| 4-5 | Payment, Notification, Rating services | Complete business loop |
| 5-6 | API Gateway, integration tests, Frontend | E2E working locally |
| 6 | Dockerfiles, local dev stack | `make dev` = full stack |
| 7 | CI/CD pipeline (Dagger + GitHub Actions) | Push → scanned → signed → deployed |
| 8 | Terraform (Azure infra), Helm charts | `terraform apply` = full Azure env |
| 8-9 | K8s deployment, Flux GitOps | `git push` → running in AKS |
| 9 | Observability (OTEL, Grafana, alerts) | Dashboards + traces + alerts |
| 10 | SRE (SLI/SLO, chaos, zero-downtime) | Error budgets, chaos reports |
| 10-11 | DR, cost optimization | Restore test, cost dashboard |
| 11-12 | Portfolio artifacts | Videos, docs, LinkedIn posts |

---

## Quick Start Commands (After Phase 9)

```bash
# Clone & setup
git clone <repo>
cd ride-sharing-platform
make dev              # Starts full stack locally (docker-compose)

# Develop
make test             # Unit + integration tests
make migrate          # Run DB migrations
make proto            # Regenerate protobuf clients

# Deploy (after Phase 13)
cd infrastructure/terraform/environments/dev
terraform init && terraform apply

# GitOps
flux bootstrap github --owner=<you> --repository=ride-sharing-platform --path=infrastructure/helm/ride-sharing
```

---

## Success Metrics (Track Weekly)

| Metric | Target |
|--------|--------|
| Services with >80% test coverage | 8/8 |
| Build time (CI) | <8 min |
| Deploy time (dev) | <5 min |
| Local dev stack startup | <3 min |
| Ride request P95 (local) | <200ms |
| Ride request P95 (AKS dev) | <300ms |
| Chaos experiment pass rate | 100% |
| Monthly dev cost | <$50 |

---

**Next Step**: Start with **Phase 0.1** - create the repository structure and `shared/proto/` with buf.yaml. This is the foundation everything else builds on.