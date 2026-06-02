# Resilience Patterns Implementation

## Overview

This document describes the implementation of resilience patterns in the REChain Orchestrator to improve stability and reliability of external API interactions.

## Architecture

### Components

```
rechain-ide/orchestrator/internal/
├── resilient_driver.go      # Resilient driver wrapper
├── resilient_driver_test.go # Unit and integration tests
├── health_checker.go        # Service health monitoring
└── utils.go                 # Utility functions
```

### Design Principles

1. **Defense in Depth**: Multiple layers of protection against failures
2. **Fail Fast**: Detect and respond to failures quickly
3. **Graceful Degradation**: Maintain functionality during partial failures
4. **Observability**: Comprehensive monitoring and metrics

## Resilience Patterns

### 1. Circuit Breaker

The circuit breaker pattern prevents cascading failures by stopping requests to failing services.

**States:**
- **Closed**: Normal operation, requests flow through
- **Open**: Service is failing, requests are blocked
- **Half-Open**: Testing if service has recovered

**Configuration:**
```go
config := internal.DefaultResilientDriverConfig()
config.FailureThreshold = 5    // Open after 5 failures
config.SuccessThreshold = 3    // Close after 3 successes
config.CircuitTimeout = 30s    // Stay open for 30 seconds
```

**Usage:**
```go
driver := internal.NewResilientDriver(
    baseDriver,
    config,
    "huggingface-driver",
)

// Circuit state is automatically managed
result, err := driver.Run(ctx, spec)
```

### 2. Retry with Exponential Backoff

Automatic retry for transient failures with exponential backoff and jitter.

**Configuration:**
```go
config := internal.DefaultResilientDriverConfig()
config.MaxAttempts = 3
config.InitialDelay = 100 * time.Millisecond
config.MaxDelay = 3 * time.Second
config.BackoffFactor = 2.0
config.RetryableErrors = []string{} // Retry all errors
```

**Retry Logic:**
```
Attempt 1: Immediate
Attempt 2: 100ms * 2^1 = 200ms
Attempt 3: 100ms * 2^2 = 400ms (capped at MaxDelay)
```

### 3. Timeout

Protects against hanging operations with configurable timeouts.

**Configuration:**
```go
config := internal.DefaultResilientDriverConfig()
config.RequestTimeout = 10 * time.Second
```

**Behavior:**
- Context cancellation on timeout
- Automatic cleanup of resources
- Timeout counted as failure for circuit breaker

### 4. Bulkhead

Limits concurrent calls to prevent resource exhaustion.

**Configuration:**
```go
config := internal.DefaultResilientDriverConfig()
config.MaxConcurrentCalls = 10
config.MaxWaitDuration = 5 * time.Second
```

**Benefits:**
- Prevents thread pool exhaustion
- Isolates failures between components
- Predictable resource usage

## Health Checking

### Service Health Monitoring

The `HealthChecker` provides continuous health monitoring for downstream services.

**Features:**
- Periodic health checks
- Health status tracking
- Latency measurement
- HTTP endpoints for k8s probes

**Registration:**
```go
healthChecker := internal.NewHealthChecker(
    30*time.Second,  // Check interval
    5*time.Second,   // Timeout
    logger,
)

healthChecker.RegisterService("kernel", "http://localhost:8082")
healthChecker.RegisterService("rag", "http://localhost:8083")
```

**Health Endpoints:**
- `/health` - Overall health status
- `/ready` - Readiness probe
- `/live` - Liveness probe

### Health Status

```json
{
  "status": "degraded",
  "summary": {
    "total": 5,
    "healthy": 3,
    "unhealthy": 1,
    "degraded": 1,
    "unknown": 0,
    "avg_latency": 45.2
  },
  "services": {
    "kernel": {
      "url": "http://localhost:8082",
      "status": "healthy",
      "latency_ms": 12.5
    },
    "rag": {
      "url": "http://localhost:8083",
      "status": "unhealthy",
      "error": "connection refused"
    }
  }
}
```

## Driver Integration

### Resilient Driver Wrapper

Wraps any driver implementation with resilience patterns:

```go
// Create base driver
hfDriver := HuggingFaceDriver{
    id:      "hf_model",
    modelID: "ai-sage/GigaChat3-702B",
    // ... other config
}

// Wrap with resilience
resilientDriver := internal.NewResilientDriver(
    hfDriver,
    internal.DefaultResilientDriverConfig(),
    "huggingface-driver",
)

// Use as normal driver
registry.Register(resilientDriver, meta)
```

### Metrics Collection

**Driver Metrics:**
```go
metrics := driver.GetMetrics()
// TotalCalls: int64
// SuccessfulCalls: int64
// FailedCalls: int64
// Retries: int64
// CircuitBreaks: int64
// Timeouts: int64
// AverageLatency: float64
```

**Circuit State:**
```go
state := driver.GetCircuitState()
// "closed", "open", "half-open"
```

## Configuration

### Environment Variables

```bash
# Resilience settings
RESILIENCE_MAX_ATTEMPTS=3
RESILIENCE_INITIAL_DELAY_MS=100
RESILIENCE_MAX_DELAY_MS=3000
RESILIENCE_REQUEST_TIMEOUT_MS=10000

# Circuit breaker
CIRCUIT_FAILURE_THRESHOLD=5
CIRCUIT_SUCCESS_THRESHOLD=3
CIRCUIT_TIMEOUT_MS=30000

# Bulkhead
BULKHEAD_MAX_CONCURRENT=10
BULKHEAD_MAX_WAIT_MS=5000

# Health checking
HEALTH_CHECK_INTERVAL_MS=30000
HEALTH_CHECK_TIMEOUT_MS=5000
```

### Programmatic Configuration

```go
config := internal.ResilientDriverConfig{
    MaxAttempts:     3,
    InitialDelay:    100 * time.Millisecond,
    MaxDelay:        3 * time.Second,
    BackoffFactor:   2.0,
    RequestTimeout:  10 * time.Second,
    FailureThreshold: 5,
    SuccessThreshold: 3,
    CircuitTimeout:  30 * time.Second,
    MaxConcurrentCalls: 10,
    MaxWaitDuration: 5 * time.Second,
}
```

## Testing

### Unit Tests

```bash
cd rechain-ide/orchestrator
go test ./internal -run TestResilientDriver -v
```

**Test Coverage:**
- Success scenarios
- Retry logic
- Circuit breaker state transitions
- Timeout handling
- Bulkhead limits
- Concurrent execution

### Integration Tests

```bash
go test ./internal -run TestHealthChecker -v
```

## Monitoring

### Prometheus Metrics

Exported metrics for monitoring:

```
# Driver metrics
rechain_driver_calls_total{driver="huggingface"}
rechain_driver_success_total{driver="huggingface"}
rechain_driver_failures_total{driver="huggingface"}
rechain_driver_retries_total{driver="huggingface"}
rechain_driver_circuit_breaks_total{driver="huggingface"}
rechain_driver_timeouts_total{driver="huggingface"}
rechain_driver_latency_ms{driver="huggingface"}

# Health check metrics
rechain_health_status{service="kernel"}
rechain_health_latency_ms{service="kernel"}
rechain_health_checks_total{service="kernel"}
rechain_health_checks_failed_total{service="kernel"}
```

### Grafana Dashboard

Recommended dashboard panels:

1. **Driver Health**
   - Circuit breaker state
   - Success/failure rate
   - Latency percentiles

2. **Service Health**
   - Health status by service
   - Average latency
   - Check success rate

3. **Resilience Metrics**
   - Retry rate
   - Circuit breaker events
   - Timeout rate

## Best Practices

### 1. Configure Timeouts Appropriately

- Set timeouts based on SLA requirements
- Use shorter timeouts for health checks
- Consider total timeout across all retries

### 2. Tune Circuit Breaker Thresholds

- Start with conservative thresholds
- Monitor and adjust based on failure patterns
- Consider service criticality

### 3. Implement Proper Error Handling

```go
result, err := driver.Run(ctx, spec)
if err != nil {
    if errors.Is(err, resilience.ErrCircuitOpen) {
        // Circuit is open, use fallback
        return fallbackResult
    }
    if errors.Is(err, resilience.ErrTimeout) {
        // Timeout, may retry
        return timeoutResult
    }
    return err
}
```

### 4. Monitor and Alert

- Set up alerts for circuit breaker opens
- Monitor retry rates
- Track health check failures
- Alert on degraded service status

### 5. Graceful Degradation

- Implement fallback mechanisms
- Cache results when possible
- Queue requests during outages

## Troubleshooting

### Circuit Breaker Frequently Opens

**Symptoms:**
- High circuit breaker open count
- Many requests blocked

**Solutions:**
- Increase failure threshold
- Check service health
- Reduce timeout if too aggressive
- Investigate root cause of failures

### High Retry Rate

**Symptoms:**
- Many retries in metrics
- Increased latency

**Solutions:**
- Check network connectivity
- Review timeout settings
- Verify service capacity
- Consider increasing retry delay

### Health Checks Failing

**Symptoms:**
- Services marked unhealthy
- Ready check fails

**Solutions:**
- Verify service is running
- Check network connectivity
- Review service logs
- Verify health endpoint configuration

## References

- [Resilience Library](../../shared/resilience/resilience.go)
- [Circuit Breaker Pattern](https://martinfowler.com/bliki/CircuitBreaker.html)
- [Retry Pattern](https://docs.microsoft.com/en-us/azure/architecture/patterns/retry)
- [Bulkhead Pattern](https://docs.microsoft.com/en-us/azure/architecture/patterns/bulkhead)
