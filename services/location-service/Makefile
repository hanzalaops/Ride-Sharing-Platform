# Makefile for location-service

.PHONY: run build test lint proto-gen deps tools docker-build docker-run migrate-up migrate-down help

BINARY_NAME := location-service
BUILD_DIR := ./bin
CONFIG_FILE := config.yaml
GO_VERSION := 1.22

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

run: deps
	@echo "Starting $(BINARY_NAME)..."
	@go run ./cmd/main.go

build: deps
	@echo "Building $(BINARY_NAME)..."
	@mkdir -p $(BUILD_DIR)
	@CGO_ENABLED=0 go build -ldflags="-s -w" -o $(BUILD_DIR)/$(BINARY_NAME) ./cmd/main.go
	@echo "Binary built at $(BUILD_DIR)/$(BINARY_NAME)"

test:
	@echo "Running tests..."
	@go test -v -race -coverprofile=coverage.out ./...
	@go tool cover -func=coverage.out | tail -5

lint:
	@echo "Running linter..."
	@golangci-lint run ./...

proto-gen:
	@echo "Generating protobuf code..."
	@cd ../../shared && make proto-gen

deps:
	@echo "Downloading dependencies..."
	@go mod download
	@go mod tidy

tools:
	@echo "Installing development tools..."
	@go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@go install github.com/air-verse/air@latest
	@go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
	@go install github.com/pressly/goose/v3/cmd/goose@latest

docker-build:
	@echo "Building Docker image..."
	@docker build -t $(BINARY_NAME):latest .

docker-run:
	@echo "Starting with docker-compose..."
	@docker-compose up -d

docker-stop:
	@docker-compose down

migrate-up:
	@echo "Running migrations..."
	@goose -dir ./migrations postgres "postgres://postgres:postgres@localhost:5432/location_service?sslmode=disable" up

migrate-down:
	@echo "Rolling back migrations..."
	@goose -dir ./migrations postgres "postgres://postgres:postgres@localhost:5432/location_service?sslmode=disable" down

sqlc-gen:
	@sqlc generate

clean:
	@echo "Cleaning..."
	@rm -rf $(BUILD_DIR)
	@rm -f coverage.out

dev:
	@air -c .air.toml

verify: build
	@echo "Verifying binary..."
	@$(BUILD_DIR)/$(BINARY_NAME) --version || true

vuln-check:
	@govulncheck ./...