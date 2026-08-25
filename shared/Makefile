# Makefile for shared protobuf generation

.PHONY: proto-gen proto-lint proto-breaking deps tools help

# Tool versions
BUF_VERSION := v1.32.0
PROTOC_VERSION := 25.3
GO_VERSION := 1.22

# Directories
PROTO_DIR := .
GEN_DIR := gen

# Go module
GO_MODULE := github.com/ride-sharing/platform/shared

# Default target
help:
	@echo "Available targets:"
	@echo "  proto-gen      - Generate code from protobuf definitions"
	@echo "  proto-lint     - Lint protobuf files"
	@echo "  proto-breaking - Check for breaking changes"
	@echo "  deps           - Install buf and protoc plugins"
	@echo "  tools          - Install development tools"
	@echo "  clean          - Remove generated files"

# Install buf
deps:
	@echo "Installing buf $(BUF_VERSION)..."
	@which buf > /dev/null || ( \
		curl -sSL "https://github.com/bufbuild/buf/releases/download/$(BUF_VERSION)/buf-$(shell uname -s)-$(shell uname -m)" -o /usr/local/bin/buf && \
		chmod +x /usr/local/bin/buf \
	)
	@echo "Installing protoc plugins..."
	@go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	@go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
	@go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-grpc-gateway@latest
	@go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-openapiv2@latest
	@npm install -g @bufbuild/protoc-gen-ts @bufbuild/protoc-gen-ts-grpc
	@echo "Dependencies installed."

# Generate code from protobufs
proto-gen: deps
	@echo "Generating code from protobufs..."
	@buf generate $(PROTO_DIR)
	@echo "Code generation complete."

# Lint protobuf files
proto-lint: deps
	@echo "Linting protobuf files..."
	@buf lint $(PROTO_DIR)

# Check for breaking changes against main branch
proto-breaking: deps
	@echo "Checking for breaking changes..."
	@buf breaking $(PROTO_DIR) --against '.git#branch=main'

# Install development tools
tools:
	@echo "Installing development tools..."
	@go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest
	@go install github.com/air-verse/air@latest
	@go install github.com/sqlc-dev/sqlc/cmd/sqlc@latest
	@go install github.com/pressly/goose/v3/cmd/goose@latest
	@echo "Tools installed."

# Clean generated files
clean:
	@echo "Cleaning generated files..."
	@rm -rf $(GEN_DIR)
	@echo "Clean complete."

# Verify generated code compiles
verify: proto-gen
	@echo "Verifying Go code compiles..."
	@cd $(GEN_DIR)/go && go build ./...
	@echo "Verification complete."