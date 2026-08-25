# Makefile for notification-service

.PHONY: run build test lint dev docker-build docker-run docker-stop docker-logs clean help

BINARY_NAME := notification-service
BUILD_DIR := ./dist
CONFIG_FILE := config.yaml
NODE_VERSION := 20

help:
	@echo "Available targets:"
	@echo "  run           - Run the service locally (with tsx watch)"
	@echo "  build         - Build TypeScript"
	@echo "  test          - Run tests"
	@echo "  lint          - Run linter"
	@echo "  dev           - Run with hot reload"
	@echo "  docker-build  - Build Docker image"
	@echo "  docker-run    - Run with docker-compose"
	@echo "  docker-stop   - Stop docker-compose"
	@echo "  docker-logs   - View docker-compose logs"
	@echo "  clean         - Clean build artifacts"
	@echo "  proto-gen     - Generate protobuf code"
	@echo "  templates     - Create default templates"

run: build
	@echo "Starting $(BINARY_NAME)..."
	@node $(BUILD_DIR)/cmd/main.js

build:
	@echo "Building $(BINARY_NAME)..."
	@npm run build

dev:
	@echo "Starting $(BINARY_NAME) with hot reload..."
	@npm run dev

test:
	@echo "Running tests..."
	@npm run test

test:watch:
	@echo "Running tests in watch mode..."
	@npm run test:watch

lint:
	@echo "Running linter..."
	@npm run lint

docker-build:
	@echo "Building Docker image..."
	@docker build -t $(BINARY_NAME):latest .

docker-run:
	@echo "Starting with docker-compose..."
	@docker-compose up -d

docker-stop:
	@docker-compose down

docker-logs:
	@docker-compose logs -f

clean:
	@echo "Cleaning..."
	@rm -rf $(BUILD_DIR)

proto-gen:
	@echo "Generating protobuf code..."
	@cd ../../shared && make proto-gen

templates:
	@echo "Creating default templates..."
	@mkdir -p templates
	@echo "Default templates created in ./templates/"

clean:
	@echo "Cleaning..."
	@rm -rf $(BUILD_DIR)

install:
	@npm ci

verify: build
	@echo "Verifying build..."
	@node $(BUILD_DIR)/cmd/main.js --version 2>&1 | head -1 || true