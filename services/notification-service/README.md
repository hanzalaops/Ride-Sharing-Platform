# Notification Service

Multi-channel notification service for the Ride-Sharing Platform supporting Email, SMS, Push, and In-App notifications with templates, preferences, rate limiting, and retry logic.

## Features

- **Multi-Channel**: Email (SendGrid/SMTP), SMS (Twilio), Push (Firebase/APNs), In-App
- **Template Engine**: Handlebars with helpers, auto-reload, default templates
- **User Preferences**: Per-channel opt-in/out, quiet hours, timezone, categories
- **Rate Limiting**: Per-user per-channel limits (Redis-backed)
- **Retry Logic**: Exponential backoff, configurable max attempts, dead letter handling
- **Batching**: Configurable batch size and flush intervals
- **Scheduled Notifications**: Future delivery support
- **Idempotency**: All operations support idempotency keys
- **Delivery Receipts**: Webhook endpoint for delivery tracking
- **Internal Event Consumers**: NATS consumers for ride/payment/driver events
- **Templates**: Handlebars with helpers (date, currency, conditionals)
- **Default Templates**: Ride requested, driver assigned, completed, cancelled
- **Admin API**: Health checks, queue stats, retry failed, rate limit status

## Architecture

```
┌─────────────────────────────────────────────────────────────┐
│                    Notification Service                      │
├─────────────────────────────────────────────────────────────┤
│  HTTP API (Fastify)                                          │
│  /notifications      /users/:id/preferences                   │
│  /templates          /internal/events/*                       │
│  /webhooks/delivery  /admin/*                                 │
├─────────────────────────────────────────────────────────────┤
│  Service Layer                                               │
│  - Template rendering (Handlebars)                           │
│  - Channel routing & provider selection                      │
│  - Rate limiting (Redis)                                     │
│  - Retry with exponential backoff                            │
│  - Batch processing                                          │
│  - Scheduling                                                │
├─────────────────────────────────────────────────────────────┤
│  Channel Providers (Pluggable)                               │
│  ├── Email: Mock / SendGrid / SMTP                          │
│  ├── SMS: Mock / Twilio                                      │
│  ├── Push: Mock / Firebase / APNs                           │
│  └── In-App: In-memory (Redis in production)                │
├─────────────────────────────────────────────────────────────┤
│  NATS JetStream Consumers                                    │
│  rides.>  payments.>  drivers.>  notifications.>             │
├─────────────────────────────────────────────────────────────┤
│  Redis (Rate limiting, Queues, Cache)  │  PostgreSQL (Prefs) │
└─────────────────────────────────────────────────────────────┘
```

## Channels

| Channel | Providers | Use Cases |
|---------|-----------|-----------|
| **Email** | Mock, SendGrid, SMTP | Receipts, confirmations, marketing |
| **SMS** | Mock, Twilio | Driver assigned, urgent alerts |
| **Push** | Mock, Firebase, APNs | Real-time updates, ride status |
| **In-App** | In-memory (Redis in prod) | Activity feed, notifications center |

## Default Templates

| Template | Channel | Trigger |
|----------|---------|---------|
| `ride_requested_email` | Email | Customer requests ride |
| `ride_accepted_email` | Email | Driver accepts ride |
| `ride_completed_email` | Email | Ride completes |
| `ride_cancelled_email` | Email | Ride cancelled |
| `ride_requested_sms` | SMS | Ride requested (backup) |
| `driver_assigned_sms` | SMS | Driver assigned |
| `ride_completed_push` | Push | Ride completed |

## Quick Start

### Prerequisites

- Node.js 20+
- PostgreSQL 16+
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

```yaml
notification:
  default_channel: "email"
  retry:
    max_attempts: 5
    base_delay_ms: 1000
    max_delay_ms: 300000
    exponential_base: 2
  batch:
    enabled: true
    max_batch_size: 100
    flush_interval_ms: 5000
  rate_limit:
    per_user_per_hour: 100
    per_user_per_day: 500
  email:
    provider: "mock"  # mock | sendgrid | smtp
    sendgrid:
      api_key: "${SENDGRID_API_KEY}"
      from_email: "noreply@rideshare.com"
  sms:
    provider: "mock"  # mock | twilio
    twilio:
      account_sid: "${TWILIO_ACCOUNT_SID}"
      auth_token: "${TWILIO_AUTH_TOKEN}"
  push:
    provider: "mock"  # mock | firebase | apns
```

### Environment Variables

```bash
NOTIFICATION_SERVER_HOST=0.0.0.0
NOTIFICATION_SERVER_PORT=8086
NOTIFICATION_DATABASE_HOST=postgres
NOTIFICATION_DATABASE_PORT=5432
NOTIFICATION_REDIS_HOST=redis
NOTIFICATION_REDIS_PORT=6379
NOTIFICATION_NATS_URL=nats://localhost:4222
NOTIFICATION_NOTIFICATION_EMAIL_PROVIDER=mock
NOTIFICATION_NOTIFICATION_SMS_PROVIDER=mock
NOTIFICATION_NOTIFICATION_PUSH_PROVIDER=mock
NOTIFICATION_LOG_LEVEL=debug
```

## Usage Examples

### Send Notification

```bash
curl -X POST http://localhost:8086/notifications \
  -H "Content-Type: application/json" \
  -d '{
    "userId": "550e8400-e29b-41d4-a716-446655440000",
    "userType": "customer",
    "templateId": "ride_requested_email",
    "data": {
      "customer_name": "John",
      "pickup_address": "123 Main St",
      "dropoff_address": "456 Oak Ave",
      "estimated_fare": 2500
    },
    "priority": "high"
  }'
```

### Batch Notifications

```bash
curl -X POST http://localhost:8086/notifications/batch \
  -H "Content-Type: application/json" \
  -d '{
    "notifications": [
      {
        "userId": "user-1",
        "userType": "customer",
        "templateId": "ride_completed_email",
        "data": { "customer_name": "John", "total_fare": 2500 }
      },
      {
        "userId": "user-2",
        "userType": "driver",
        "templateId": "ride_completed_push",
        "data": { "total_fare": 2500 }
      }
    ]
  }'
```

### User Preferences

```bash
# Get preferences
curl http://localhost:8086/users/550e8400-e29b-41d4-a716-446655440000/preferences

# Update preferences
curl -X PUT http://localhost:8086/users/550e8400-e29b-41d4-a716-446655440000/preferences \
  -H "Content-Type: application/json" \
  -d '{
    "email": true,
    "sms": false,
    "push": true,
    "inApp": true,
    "quietHoursStart": "22:00",
    "quietHoursEnd": "08:00",
    "timezone": "America/New_York"
  }'
```

### Render Template

```bash
curl -X POST http://localhost:8086/templates/render \
  -H "Content-Type: application/json" \
  -d '{
    "templateId": "ride_requested_email",
    "data": {
      "customer_name": "John",
      "pickup_address": "123 Main St",
      "dropoff_address": "456 Oak Ave",
      "estimated_fare": 2500
    }
  }'
```

### Delivery Receipt (Webhook)

```bash
curl -X POST http://localhost:8086/webhooks/delivery \
  -H "Content-Type: application/json" \
  -d '{
    "notificationId": "550e8400-e29b-41d4-a716-446655440000",
    "channel": "email",
    "status": "delivered",
    "externalId": "sg_12345",
    "deliveredAt": "2024-01-15T10:30:00Z"
  }'
```

### Internal Events (NATS Consumers)

The service automatically handles these internal events:

| Event | Template | Channel | Priority |
|-------|----------|---------|----------|
| `ride.requested` | `ride_requested_email` | Email | High |
| `ride.driver_assigned` | `driver_assigned_sms` | SMS | High |
| `ride.completed` | `ride_completed_email` | Email | Normal |
| `ride.cancelled` | `ride_cancelled_email` | Email | High |

Send via NATS:
```bash
nats pub 'rides.driver_assigned' '{
  "eventId": "uuid",
  "eventType": "ride.driver_assigned",
  "timestamp": "2024-01-15T10:30:00Z",
  "payload": {
    "rideId": "uuid",
    "customerId": "uuid",
    "driverId": "uuid",
    "driver_name": "John",
    "vehicle_type": "sedan",
    "vehicle_plate": "ABC123",
    "eta_minutes": 3
  }
}'
```

## Admin Endpoints

```bash
# Channel health
curl http://localhost:8086/admin/health/channels

# Queue stats
curl http://localhost:8086/admin/stats/queue

# Retry failed notifications
curl -X POST http://localhost:8086/admin/retry

# Rate limit status
curl http://localhost:8086/admin/ratelimit/user-uuid?channel=email
```

## Template Helpers

```handlebars
{{formatDate date "YYYY-MM-DD"}}
{{formatCurrency amount "USD"}}
{{#ifEquals a b}}Equal{{else}}Not equal{{/ifEquals}}
{{#times 3}}Repeat{{/times}}
{{json data}}
```

## Production Deployment

### With Real Providers

```yaml
notification:
  email:
    provider: "sendgrid"
    sendgrid:
      api_key: "SG.xxx"
      from_email: "noreply@rideshare.com"
  sms:
    provider: "twilio"
    twilio:
      account_sid: "ACxxx"
      auth_token: "xxx"
  push:
    provider: "firebase"
    firebase:
      project_id: "rideshare-prod"
      private_key: "-----BEGIN PRIVATE KEY-----\nxxx\n-----END PRIVATE KEY-----\n"
      client_email: "firebase-adminsdk@rideshare-prod.iam.gserviceaccount.com"
```

### Environment Variables

```bash
SENDGRID_API_KEY=SG.xxx
TWILIO_ACCOUNT_SID=ACxxx
TWILIO_AUTH_TOKEN=xxx
TWILIO_FROM_NUMBER=+15550000000
FIREBASE_PROJECT_ID=rideshare-prod
FIREBASE_PRIVATE_KEY="-----BEGIN PRIVATE KEY-----\nxxx\n-----END PRIVATE KEY-----\n"
FIREBASE_CLIENT_EMAIL=firebase-adminsdk@rideshare-prod.iam.gserviceaccount.com
```

## Development

### Project Structure

```
notification-service/
├── cmd/main.ts                 # Entry point
├── config.yaml                 # Configuration
├── docker-compose.yml          # Local stack
├── Dockerfile                  # Container image
├── Makefile                    # Build commands
├── package.json                # Dependencies
├── tsconfig.json               # TypeScript config
├── templates/                  # Handlebars templates
├── internal/
│   ├── config/                 # Configuration loading
│   ├── handler/                # HTTP handlers
│   ├── channel/                # Channel providers
│   │   ├── email.ts            # Email providers
│   │   ├── sms.ts              # SMS providers
│   │   ├── push.ts             # Push providers
│   │   ├── in_app.ts           # In-app provider
│   │   └── factory.ts          # Provider factory
│   ├── service/                # Business logic
│   ├── template/               # Template engine
│   ├── types/                  # Type definitions
│   └── handler/                # HTTP handlers
└── templates/                  # Default templates
```

## License

Part of Ride-Sharing Platform - Internal Use Only