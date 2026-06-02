# Orchestrator

## Overview

The Orchestrator is the core component of the REChain Quantum-CrossAI IDE Engine. It manages multi-model AI task execution, result merging, and provides resilience against failures.

## Scope
- Task routing across multiple models
- Merge strategy for model outputs
- Artifact generation and task tracking
- **Resilience patterns** (circuit breaker, retry, timeout, bulkhead)
- **Health monitoring** for downstream services

## Responsibilities
- Accept TaskSpec and emit TaskStatus updates
- Route tasks to model drivers based on constraints
- Merge results into deterministic diffs
- Implement resilience patterns for reliability
- Monitor health of downstream services

## Deliverables (MVP)
- Router for 2 models
- Merge with rationale and confidence score
- Artifact store for diffs and logs
- **Resilient driver wrapper with circuit breaker**
- **Health checker for service monitoring**

## Architecture

### Components

```
rechain-ide/orchestrator/
├── cmd/
│   ├── orchestrator/      # Main orchestrator service
│   └── orchctl/           # CLI tool
├── internal/
│   ├── resilient_driver.go    # Resilience patterns wrapper
│   ├── health_checker.go      # Service health monitoring
│   ├── service_discovery.go   # Service discovery & load balancing
│   ├── cache_middleware.go    # Caching layer
│   ├── auth_middleware.go     # Authentication
│   └── merge.go               # Result merging logic
├── k8s/                       # Kubernetes manifests
└── Dockerfile
```

## Resilience Implementation

### Circuit Breaker

Prevents cascading failures when downstream services are unavailable.

**States:**
- **Closed**: Normal operation
- **Open**: Service failing, requests blocked
- **Half-Open**: Testing recovery

**Configuration:**
```go
config := internal.DefaultResilientDriverConfig()
config.FailureThreshold = 5
config.SuccessThreshold = 3
config.CircuitTimeout = 30 * time.Second
```

### Retry with Exponential Backoff

Automatic retry for transient failures.

```go
config.MaxAttempts = 3
config.InitialDelay = 100 * time.Millisecond
config.MaxDelay = 3 * time.Second
config.BackoffFactor = 2.0
```

### Health Checking

Continuous monitoring of downstream services.

```go
healthChecker := internal.NewHealthChecker(
    30*time.Second,  // Check interval
    5*time.Second,   // Timeout
    logger,
)
healthChecker.Start()
```

## API Endpoints

### Task Management

```http
POST /tasks
GET /tasks/:id
GET /tasks?limit=10&state=completed
```

### Model Management

```http
GET /models
GET /models/health
GET /drivers
```

### Health & Monitoring

```http
GET /health          # Overall health
GET /ready           # Readiness probe
GET /live            # Liveness probe
GET /metrics         # Prometheus metrics
GET /dashboard/summary
```

## Configuration

### Environment Variables

```bash
# Server
ORCH_PORT=8081
ORCH_QUEUE_SIZE=200
ORCH_WORKERS=4

# HuggingFace
HF_MODEL_ID=ai-sage/GigaChat3-702B
HF_API_URL=https://router.huggingface.co/hf-inference/models
HF_TOKEN=your_token
HF_TIMEOUT_MS=8000

# Resilience
RESILIENCE_MAX_ATTEMPTS=3
RESILIENCE_REQUEST_TIMEOUT_MS=10000
CIRCUIT_FAILURE_THRESHOLD=5
CIRCUIT_TIMEOUT_MS=30000

# Downstream Services
KERNEL_URL=http://localhost:8082
RAG_URL=http://localhost:8083
WEB6_URL=http://localhost:8084
QUANTUM_URL=http://localhost:8085
```

## Running

### Local Development

```bash
cd rechain-ide/orchestrator/cmd/orchestrator
go run main.go
```

### Docker

```bash
docker build -t rechain-orchestrator .
docker run -p 8081:8081 \
  -e HF_TOKEN=your_token \
  rechain-orchestrator
```

### Kubernetes

```bash
kubectl apply -f k8s/
```

## Testing

```bash
# Unit tests
go test ./internal -v

# Resilience tests
go test ./internal -run TestResilientDriver -v

# Health checker tests
go test ./internal -run TestHealthChecker -v
```

## Metrics

### Prometheus

```
rechain_tasks_total{state="..."}
rechain_driver_calls_total
rechain_driver_circuit_breaks_total
rechain_health_status{service="..."}
rechain_queue_depth
```

## Best Practices

1. **Configure timeouts appropriately** - Based on SLA requirements
2. **Use circuit breakers** - Prevent cascading failures
3. **Monitor health** - Continuous service monitoring
4. **Handle failures gracefully** - Implement fallbacks

## Documentation

- [Resilience Implementation](../../docs/RESILIENCE_IMPLEMENTATION.md)
- [Architecture Overview](../../docs/ARCHITECTURE.md)
- [API Documentation](../../docs/api.md)

## License

MIT License - see [LICENSE](../../LICENSE)
