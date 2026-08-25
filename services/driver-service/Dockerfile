# Build stage
FROM golang:1.22-alpine AS builder

RUN apk add --no-cache git make protobuf-dev

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /driver-service ./cmd/main.go

# Runtime stage
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /driver-service /driver-service
COPY config.yaml /config.yaml

USER nonroot:nonroot

EXPOSE 8082 9092

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/driver-service", "healthcheck"] || exit 1

ENTRYPOINT ["/driver-service"]