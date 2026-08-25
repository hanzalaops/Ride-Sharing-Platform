# Build stage
FROM golang:1.22-alpine AS builder

RUN apk add --no-cache git make protobuf-dev

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download -x || true
RUN go clean -modcache; go mod tidy

COPY . .

RUN CGO_ENABLED=0 GOOS=linux GOPROXY=direct go build -mod=mod -ldflags="-s -w" -o /rating-service ./cmd/main.go

# Runtime stage
FROM gcr.io/distroless/static-debian12:nonroot

COPY --from=builder /rating-service /rating-service
COPY config.yaml /config.yaml

USER nonroot:nonroot

EXPOSE 8087 9097

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD ["/rating-service", "healthcheck"] || exit 1

ENTRYPOINT ["/rating-service"]