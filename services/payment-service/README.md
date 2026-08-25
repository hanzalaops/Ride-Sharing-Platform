# Payment Service

Payment processing service for the Ride-Sharing Platform with provider abstraction pattern, supporting mock, Stripe, and sandbox implementations.

## Features

- **Provider Pattern**: Swappable payment providers (Mock, Stripe, Sandbox)
- **Mock Provider** (default): Zero dependencies, deterministic, failure injection
- **Wallet System**: Customer wallets with top-up, balance tracking
- **Payouts**: Driver payouts with ride aggregation
- **Idempotency**: All mutating operations support idempotency keys
- **Refunds**: Full and partial refunds with reason tracking
- **Simulator UI**: Built-in testing endpoints for mock provider
- **Failure Injection**: Configurable failure modes for testing resilience
- **Webhooks**: Stripe-compatible webhook handling
- **PCI Compliant**: No card data stored (tokenization only)

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                    Payment Service                           │
├─────────────────────────────────────────────────────────────┤
│  HTTP API (Fastify)          │  gRPC API (Future)           │
│  /payments                   │  PaymentService.ProcessPayment │
│  /wallets                    │  PaymentService.RefundPayment  │
│  /payouts                    │  PaymentService.TopUpWallet    │
│  /customers                  │  PaymentService.CreatePayout   │
│  /simulator                  │  PaymentService.HandleWebhook  │
├─────────────────────────────────────────────────────────────┤
│  Service Layer (PaymentServiceImpl)                          │
│  - Idempotency handling                                      │
│  - Transaction recording                                     │
│  - Wallet management                                         │
│  - Payout calculation                                        │
├─────────────────────────────────────────────────────────────┤
│  Provider Abstraction (PaymentProvider)                      │
│  ├── MockProvider (default) - In-memory, deterministic       │
│  ├── StripeProvider - Production Stripe integration          │
│  └── SandboxProvider - Stripe test mode                      │
├─────────────────────────────────────────────────────────────┤
│  Data Layer (In-memory for demo, PostgreSQL for production)  │
└─────────────────────────────────────────────────────────────┘
```

## Provider Pattern

### Mock Provider (Default)
- Zero external dependencies
- In-memory storage
- Deterministic behavior
- Configurable success rate & latency
- Failure injection for testing
- Built-in simulator UI

### Stripe Provider (Production)
- Full Stripe integration
- Payment Intents API
- Webhook handling
- Customer management
- Refunds & payouts

### Configuration
```yaml
payment:
  provider: "mock"  # mock | stripe | sandbox
  default_currency: "USD"
  platform_fee_percent: 20.0
  min_amount: 100
  max_amount: 1000000
  refund_window_days: 30
  
  mock:
    success_rate: 0.95
    latency_ms: 100
    failure_modes:
      - "insufficient_funds"
      - "card_declined"
      - "network_error"
      - "expired_card"
      - "fraud_suspected"
  
  stripe:
    api_key: "${STRIPE_API_KEY}"
    webhook_secret: "${STRIPE_WEBHOOK_SECRET}"
    test_mode: true
```

## API Reference

### Payment Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/payments` | Process payment |
| POST | `/payments/:id/refund` | Refund payment |
| GET | `/payments/:id` | Get payment details |
| GET | `/payments` | List payments (by ride/customer) |

### Wallet Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/wallets/:customerId` | Get wallet balance |
| POST | `/wallets/topup` | Top up wallet |
| GET | `/wallets/:customerId/transactions` | Transaction history |

### Payout Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/payouts` | Create driver payout |
| GET | `/payouts/:id` | Get payout details |
| GET | `/drivers/:driverId/payouts` | Driver payout history |

### Customer Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/customers` | Create customer |
| GET | `/customers/:id` | Get customer |

### Webhook Endpoint

| Method | Endpoint | Description |
|--------|----------|-------------|
| POST | `/webhooks` | Stripe webhook handler |

### Simulator Endpoints (Mock Provider Only)

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/simulator/state` | Current simulator state |
| GET | `/simulator/payments` | All payments |
| GET | `/simulator/refunds` | All refunds |
| GET | `/simulator/customers` | All customers |
| GET | `/simulator/wallets` | All wallets |
| POST | `/simulator/failure` | Inject failure mode |
| POST | `/simulator/config` | Update mock config |
| POST | `/simulator/reset` | Reset simulator state |
| POST | `/simulator/charge` | Simulate charge |

## Quick Start

### Prerequisites

- Node.js 20+
- PostgreSQL 16+ (for production)
- Redis 7+
- NATS 2.10+ with JetStream

### Local Development

```bash
# 1. Install dependencies
npm ci

# 2. Start dependencies
docker-compose up -d postgres redis nats

# 3. Run service
npm run dev

# Or with Docker
make docker-run
```

### Configuration

Copy `config.yaml` and modify:

```yaml
payment:
  provider: "mock"  # mock | stripe | sandbox
  mock:
    success_rate: 0.95
    latency_ms: 100
    failure_modes:
      - "insufficient_funds"
      - "card_declined"
```

### Environment Variables

```bash
PAYMENT_SERVER_HOST=0.0.0.0
PAYMENT_SERVER_PORT=8085
PAYMENT_DATABASE_HOST=localhost
PAYMENT_DATABASE_PORT=5432
PAYMENT_DATABASE_USER=postgres
PAYMENT_DATABASE_PASSWORD=postgres
PAYMENT_DATABASE_DBNAME=payment_service
PAYMENT_REDIS_HOST=redis
PAYMENT_REDIS_PORT=6379
PAYMENT_NATS_URL=nats://localhost:4222
PAYMENT_PAYMENT_PROVIDER=mock
PAYMENT_LOG_LEVEL=debug
PAYMENT_LOG_FORMAT=console
```

## Usage Examples

### Process Payment

```bash
curl -X POST http://localhost:8085/payments \
  -H "Content-Type: application/json" \
  -d '{
    "rideId": "550e8400-e29b-41d4-a716-446655440000",
    "customerId": "550e8400-e29b-41d4-a716-446655440001",
    "driverId": "550e8400-e29b-41d4-a716-446655440002",
    "amount": 2500,
    "currency": "USD",
    "paymentMethodType": "card",
    "idempotencyKey": "unique-key-123",
    "description": "Ride payment for trip #123"
  }'
```

Response:
```json
{
  "payment": {
    "id": "550e8400-e29b-41d4-a716-446655440003",
    "rideId": "550e8400-e29b-41d4-a716-446655440000",
    "customerId": "550e8400-e29b-41d4-a716-446655440001",
    "driverId": "550e8400-e29b-41d4-a716-446655440002",
    "amount": 2500,
    "currency": "USD",
    "platformFee": 500,
    "driverAmount": 2000,
    "status": "completed",
    "paymentMethodType": "card",
    "externalTransactionId": "mock_txn_abc123",
    "idempotencyKey": "unique-key-123",
    "description": "Ride payment for trip #123",
    "processedAt": "2024-01-15T10:30:00Z",
    "createdAt": "2024-01-15T10:30:00Z"
  }
}
```

### Refund Payment

```bash
curl -X POST http://localhost:8085/payments/550e8400-e29b-41d4-a716-446655440003/refund \
  -H "Content-Type: application/json" \
  -d '{
    "paymentId": "550e8400-e29b-41d4-a716-446655440003",
    "amount": 2500,
    "reason": "Customer cancelled",
    "idempotencyKey": "refund-key-123"
  }'
```

### Top Up Wallet

```bash
curl -X POST http://localhost:8085/wallets/topup \
  -H "Content-Type: application/json" \
  -d '{
    "customerId": "550e8400-e29b-41d4-a716-446655440001",
    "amount": 5000,
    "currency": "USD",
    "paymentMethodId": "pm_123",
    "idempotencyKey": "topup-key-123"
  }'
```

### Create Driver Payout

```bash
curl -X POST http://localhost:8085/payouts \
  -H "Content-Type: application/json" \
  -d '{
    "driverId": "550e8400-e29b-41d4-a716-446655440002",
    "periodStart": "2024-01-01T00:00:00Z",
    "periodEnd": "2024-01-07T23:59:59Z",
    "rideIds": [
      "550e8400-e29b-41d4-a716-446655440000",
      "550e8400-e29b-41d4-a716-446655440004"
    ]
  }'
```

### Simulator Usage (Mock Provider)

```bash
# Check simulator state
curl http://localhost:8085/simulator/state

# Inject failure
curl -X POST http://localhost:8085/simulator/failure \
  -H "Content-Type: application/json" \
  -d '{"mode": "card_declined", "active": true}'

# Configure mock behavior
curl -X POST http://localhost:8085/simulator/config \
  -H "Content-Type: application/json" \
  -d '{"successRate": 0.5, "latencyMs": 500}'

# Reset simulator
curl -X POST http://localhost:8085/simulator/reset

# Simulate a charge
curl -X POST http://localhost:8085/simulator/charge \
  -H "Content-Type: application/json" \
  -d '{
    "rideId": "550e8400-e29b-41d4-a716-446655440000",
    "customerId": "550e8400-e29b-41d4-a716-446655440001",
    "amount": 2500,
    "currency": "USD",
    "paymentMethodType": "card"
  }'
```

## Failure Injection (Testing)

The mock provider supports injecting failures for resilience testing:

| Mode | Description |
|------|-------------|
| `insufficient_funds` | Wallet balance too low |
| `card_declined` | Card issuer declined |
| `network_error` | Network timeout/error |
| `expired_card` | Card expired |
| `fraud_suspected` | Fraud detection triggered |

```bash
# Enable failure injection
curl -X POST http://localhost:8085/simulator/failure \
  -H "Content-Type: application/json" \
  -d '{"mode": "card_declined", "active": true}'

# Disable
curl -X POST http://localhost:8085/simulator/failure \
  -H "Content-Type: application/json" \
  -d '{"active": false}'
```

## Testing

```bash
# Run tests
npm test

# Run with coverage
npm run test -- --coverage

# Watch mode
npm run test:watch
```

## Production Deployment

### With Stripe

1. Set `provider: "stripe"` in config
2. Add Stripe credentials:
   ```yaml
   stripe:
     api_key: "sk_live_..."
     webhook_secret: "whsec_..."
     test_mode: false
   ```
3. Configure webhook endpoint in Stripe Dashboard:
   - URL: `https://your-domain.com/webhooks`
   - Events: `payment_intent.succeeded`, `payment_intent.payment_failed`, `charge.refunded`

### Environment Variables

```bash
PAYMENT_SERVER_HOST=0.0.0.0
PAYMENT_SERVER_PORT=8085
PAYMENT_DATABASE_HOST=postgres
PAYMENT_DATABASE_PORT=5432
PAYMENT_DATABASE_USER=postgres
PAYMENT_DATABASE_PASSWORD=postgres
PAYMENT_DATABASE_DBNAME=payment_service
PAYMENT_REDIS_HOST=redis
PAYMENT_REDIS_PORT=6379
PAYMENT_NATS_URL=nats://nats:4222
PAYMENT_PAYMENT_PROVIDER=stripe
STRIPE_API_KEY=sk_live_...
STRIPE_WEBHOOK_SECRET=whsec_...
```

## Development

### Project Structure

```
payment-service/
├── cmd/main.ts                 # Entry point
├── config.yaml                 # Configuration
├── docker-compose.yml          # Local stack
├── Dockerfile                  # Container image
├── Makefile                    # Build commands
├── package.json                # Dependencies
├── tsconfig.json               # TypeScript config
├── internal/
│   ├── config/                 # Configuration loading
│   ├── handler/                # HTTP handlers
│   ├── provider/               # Payment providers
│   │   ├── mock.ts             # Mock provider
│   │   ├── stripe.ts           # Stripe provider
│   │   └── factory.ts          # Provider factory
│   ├── service/                # Business logic
│   ├── types/                  # Type definitions
│   └── handler/                # HTTP handlers
└── migrations/                 # SQL migrations
```

### Adding New Provider

1. Implement `PaymentProvider` interface in `internal/provider/`
2. Add to `ProviderFactory.create()`
3. Add configuration schema
4. Update documentation

## License

Part of Ride-Sharing Platform - Internal Use Only