#!/bin/bash
# Quickstart script for Ride-Sharing Platform MVP
# Run this to start the entire development environment

set -e

echo "🚀 Ride-Sharing Platform - Quickstart"
echo "======================================"

# Colors
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
RED='\033[0;31m'
NC='\033[0m' # No Color

# Check prerequisites
check_command() {
    if ! command -v $1 &> /dev/null; then
        echo -e "${RED}❌ $1 is not installed${NC}"
        echo "   Please install $1 to continue"
        exit 1
    fi
    echo -e "${GREEN}✅ $1 found${NC}"
}

echo ""
echo "🔍 Checking prerequisites..."
check_command docker
check_command docker-compose
check_command go
check_command make

# Check Go version
GO_VERSION=$(go version | awk '{print $3}' | sed 's/go//')
REQUIRED_VERSION="1.22"
if [ "$(printf '%s\n' "$REQUIRED_VERSION" "$GO_VERSION" | sort -V | head -n1)" != "$REQUIRED_VERSION" ]; then
    echo -e "${YELLOW}⚠️  Go version $GO_VERSION detected, recommended: $REQUIRED_VERSION+${NC}"
fi

# Generate protobuf code
echo ""
echo "📦 Generating protobuf code..."
cd shared && make proto-gen && cd ..

# Start infrastructure
echo ""
echo "🐳 Starting infrastructure (PostgreSQL, Redis, NATS, Ory)..."
docker-compose up -d postgres redis nats ory-kratos ory-hydra

# Wait for services to be healthy
echo ""
echo "⏳ Waiting for services to be healthy..."
sleep 10

# Check service health
check_service() {
    local service=$1
    local max_attempts=30
    local attempt=1
    
    while [ $attempt -le $max_attempts ]; do
        if docker-compose ps $service | grep -q "healthy"; then
            echo -e "${GREEN}✅ $service is healthy${NC}"
            return 0
        fi
        echo -e "${YELLOW}⏳ Waiting for $service... (attempt $attempt/$max_attempts)${NC}"
        sleep 2
        attempt=$((attempt + 1))
    done
    
    echo -e "${RED}❌ $service failed to become healthy${NC}"
    docker-compose logs $service
    return 1
}

check_service postgres
check_service redis
check_service nats
check_service ory-kratos
check_service ory-hydra

# Start auth service
echo ""
echo "🔐 Starting Auth Service..."
docker-compose up -d auth-service

# Wait for auth service
sleep 5
check_service auth-service

# Start remaining services (placeholders)
echo ""
echo "🔧 Starting placeholder services..."
docker-compose up -d user-service driver-service ride-service location-service payment-service notification-service rating-service

# Start observability
echo ""
echo "📊 Starting observability stack..."
docker-compose up -d prometheus grafana

# Wait for all
sleep 5

# Summary
echo ""
echo "======================================"
echo -e "${GREEN}🎉 Ride-Sharing Platform is running!${NC}"
echo "======================================"
echo ""
echo "📋 Service URLs:"
echo "   Auth Service:       http://localhost:8080"
echo "   Auth gRPC:          localhost:9090"
echo "   User Service:       http://localhost:8081 (placeholder)"
echo "   Driver Service:     http://localhost:8082 (placeholder)"
echo "   Ride Service:       http://localhost:8083 (placeholder)"
echo "   Location Service:   http://localhost:8084 (placeholder)"
echo "   Payment Service:    http://localhost:8085 (placeholder)"
echo "   Notification Svc:   http://localhost:8086 (placeholder)"
echo "   Rating Service:     http://localhost:8087 (placeholder)"
echo ""
echo "🔐 Identity & Auth:"
echo "   Ory Kratos Public:  http://localhost:4433"
echo "   Ory Kratos Admin:   http://localhost:4434"
echo "   Ory Hydra Public:   http://localhost:4444"
echo "   Ory Hydra Admin:    http://localhost:4445"
echo ""
echo "🌐 API Gateway:"
echo "   Kong Proxy:         http://localhost:8000"
echo "   Kong Admin:         http://localhost:8001"
echo ""
echo "📊 Observability:"
echo "   Grafana:            http://localhost:3000 (admin/admin)"
echo "   Prometheus:         http://localhost:9090"
echo ""
echo "🗄️  Infrastructure:"
echo "   PostgreSQL:         localhost:5432 (postgres/postgres)"
echo "   Redis:              localhost:6379"
echo "   NATS:               localhost:4222 (monitoring: 8222)"
echo ""
echo "======================================"
echo "📝 Next Steps:"
echo "   1. Test auth: curl -X POST http://localhost:8080/auth/register -H 'Content-Type: application/json' -d '{\"email\":\"test@example.com\",\"password\":\"password123\",\"role\":\"customer\"}'"
echo "   2. View logs: docker-compose logs -f auth-service"
echo "   3. Stop all:  docker-compose down"
echo "   4. Clean up:  docker-compose down -v (removes data)"
echo "======================================"