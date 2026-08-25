# Makefile for auth-service

.PHONY: run build test lint proto-gen deps tools docker-build docker-run migrate-up migrate-down help

# Variables
BINARY_NAME := auth-service
BUILD_DIR := ./bin
CONFIG_FILE := config.yaml
GO_VERSION := 1.22

# Default target
help:
	@echo "Available targets:"
	@echo "  run           - Run the service locally"
	@echo "  build         - Build the binary"
	@echo "  test          - Run tests"
	@echo "  lint          - Run linter"
	@echo "  proto-gen     - Generate protobuf code"
	@echo "  deps          - Download dependencies"
	@echo "  tools         - Install development tools"
	@echo "  docker-build  - Build Docker image"
	@echo "  docker-run    - Run with docker-compose"
	@echo "  migrate-up    - Run database migrations"
	@echo "  migrate-down  - Rollback database migrations"
	@echo "  clean         - Clean build artifacts"

# Run locally
run: deps
	@echo "Starting $(BINARY_NAME)..."
	@go run ./cmd/main.go

# Build binary
build: deps
	@echo "Building $(BINARY_NAME)..."
	@mkdir -p $(BUILD_DIR)
	@CGO_ENABLED=0 go build -ldflags="-s -w" -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/main.go
	@echo "Binary built at $(BUILD_DIR)/$(BINARY_NAME)"

# Run tests
test:
	@echo "Running tests..."
	@go test -v -race -coverprofile=coverage.out ./...
	@go tool cover -func=coverage.out | tail -5

# Run linter
lint:
	@echo "Running linter..."
	@golangci-lint run ./...

# Generate protobuf code
proto-gen:
	@echo "Generating protobuf code..."
	@cd ../../shared && make proto-gen

# Download dependencies
deps:
	@echo "Downloading dependencies..."
	@go mod download
	@go mod tidy

# Install development tools
tools:
	@echo "Installing development tools..."
	@go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@go install github.com/air-verse/air@latest
	@go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
	@go install github.com/pressly/goose/v3/cmd/goose@latest

# Docker build
docker-build:
	@echo "Building Docker image..."
	@docker build -t $(BINARY_NAME):latest .

# Docker run with compose
docker-run:
	@echo "Starting with docker-compose..."
	@docker-compose up -d

# Stop docker compose
docker-stop:
	@docker-compose down

# Database migrations
migrate-up:
	@echo "Running migrations..."
	@goose -dir ./migrations postgres "postgres://postgres:postgres@localhost:5432/auth_service?sslmode=disable" up

migrate-down:
	@echo "Rolling back migrations..."
	@goose -dir ./migrations postgres "postgres://postgres:postgres@localhost:5432/auth_service?sslmode=disable" down

# Generate SQL code with sqlc
sqlc-gen:
	@sqlc generate

# Clean build artifacts
clean:
	@echo "Cleaning..."
	@rm -rf $(BUILD_DIR)
	@rm -f coverage.out

# Run with hot reload (air)
dev:
	@air -c .air.toml

# Verify build
verify: build
	@echo "Verifying binary..."
	@$(BUILD_DIR)/$(BINARY_NAME) --version || true

# Check for vulnerabilities
vuln-check:
	@govulncheck ./...