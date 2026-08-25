# Build stage
FROM golang:1.22-alpine AS builder

RUN apk add --no-cache git make protobuf-dev

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /ride-service ./cmd/main.go

# Runtime stage
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /ride-service /ride-service
COPY config.yaml /config.yaml

USER nonroot:nonroot

EXPOSE 8083 9093

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/ride-service", "healthcheck"] || exit 1

ENTRYPOINT ["/ride-service"]