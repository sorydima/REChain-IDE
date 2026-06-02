#!/bin/bash

# Development deployment script for REChain IDE
# This script deploys the full stack using Docker Compose

set -e

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
PROJECT_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
cd "$PROJECT_ROOT"

echo "🚀 Starting REChain IDE development deployment..."
echo "📁 Project root: $PROJECT_ROOT"

# Check if Docker is running
if ! docker info > /dev/null 2>&1; then
    echo "❌ Docker is not running. Please start Docker and try again."
    exit 1
fi

# Check if Docker Compose is available
if ! command -v docker-compose &> /dev/null; then
    echo "❌ Docker Compose is not installed. Please install Docker Compose."
    exit 1
fi

# Create necessary directories
echo "📁 Creating necessary directories..."
mkdir -p monitoring/data/prometheus
mkdir -p monitoring/data/grafana
mkdir -p data/postgres
mkdir -p data/redis
mkdir -p data/rag-cache
mkdir -p data/graph-cache

# Set permissions
chmod -R 755 monitoring/data
chmod -R 755 data

# Build and start services
echo "🏗️  Building and starting services..."
docker-compose -f docker-compose.full.yml up -d --build

# Wait for services to be ready
echo "⏳ Waiting for services to be ready..."
sleep 10

# Check service health
echo "🔍 Checking service health..."
services=("orchestrator" "kernel" "quantum" "rag" "web6-3d" "postgres" "redis" "prometheus" "grafana" "nginx")

for service in "${services[@]}"; do
    if docker-compose -f docker-compose.full.yml ps | grep -q "$service.*Up"; then
        echo "✅ $service is running"
    else
        echo "⚠️  $service may not be running properly"
    fi
done

# Display service URLs
echo ""
echo "🌐 Service URLs:"
echo "   Orchestrator API: http://localhost:8080"
echo "   Kernel API:       http://localhost:8081"
echo "   Quantum API:      http://localhost:8083"
echo "   RAG API:          http://localhost:8082"
echo "   Web6-3D UI:       http://localhost:3000"
echo "   Prometheus:       http://localhost:9090"
echo "   Grafana:          http://localhost:3001"
echo "   Nginx (proxy):    http://localhost:80"
echo ""
echo "📊 Monitoring:"
echo "   Grafana dashboard: http://localhost:3001 (admin/admin)"
echo "   Prometheus metrics: http://localhost:9090"
echo ""
echo "🛑 To stop all services: docker-compose -f docker-compose.full.yml down"
echo "📋 To view logs: docker-compose -f docker-compose.full.yml logs -f"
echo ""
echo "✅ Development deployment completed!"