# Orchestrator Runbook

## Overview
The REChain Quantum-CrossAI IDE Engine Orchestrator is responsible for coordinating AI model tasks, managing workflows, and integrating various microservices. This runbook provides operational guidance for running, monitoring, and troubleshooting the orchestrator.

## Service Architecture

### Components
1. **Orchestrator Core** - Main task processing engine
2. **Service Discovery** - Dynamic service registration and discovery
3. **Load Balancer** - Distributes requests across service instances
4. **Monitoring System** - Metrics, alerts, and dashboards
5. **Caching System** - In-memory and distributed caching
6. **Authentication/Authorization** - JWT-based security
7. **Rollback/Recovery** - Task state management and recovery

### Dependencies
- RAG Service (Context retrieval)
- Kernel Service (Code execution)
- Web6-3D Service (Visualization)
- Quantum Service (Optimization)
- Agent Compiler Service (Agent generation)
- HuggingFace Inference API (AI models)

## Deployment

### Prerequisites
- Go 1.21+
- Redis (for distributed caching, optional)
- Environment variables configured

### Environment Variables
```bash
# Core configuration
ORCH_QUEUE_SIZE=200
ORCH_WORKERS=4

# External services
RAG_URL=http://localhost:8083
KERNEL_URL=http://localhost:8082
WEB6_URL=http://localhost:8084
QUANTUM_URL=http://localhost:8085
AGENT_COMPILER_URL=http://localhost:8086

# HuggingFace
HF_TOKEN=your_token_here
HF_MODEL_ID=ai-sage/GigaChat3-702B-A36B-preview
HF_API_URL=https://router.huggingface.co/hf-inference/models

# Authentication
JWT_SECRET=your_jwt_secret_here

# Monitoring
METRICS_ENABLED=true
ALERTING_ENABLED=true

# Caching
CACHE_TYPE=memory  # or "redis"
REDIS_HOST=localhost
REDIS_PORT=6379
REDIS_PASSWORD=
```

### Building and Running
```bash
# Build
cd rechain-ide/orchestrator
go build -o orchestrator ./cmd/orchestrator

# Run
./orchestrator

# Or with custom port
PORT=8081 ./orchestrator
```

### Docker
```bash
docker build -t rechain-orchestrator -f Dockerfile.orchestrator .
docker run -p 8081:8081 rechain-orchestrator
```

## Monitoring

### Metrics Endpoints
- `/metrics` - Prometheus metrics (comprehensive monitoring)
- `/legacy-metrics` - Legacy Prometheus metrics (backward compatibility)
- `/dashboard/summary` - Orchestrator dashboard summary
- `/health` - Health check endpoint
- `/ping-metrics` - HuggingFace ping metrics

### Key Metrics to Monitor
1. **Task Processing**
   - `rechain_tasks_total` - Total tasks by state
   - `task_duration_seconds` - Task processing duration
   - `task_queue_size` - Current queue depth

2. **HTTP Requests**
   - `http_requests_total` - Total HTTP requests
   - `http_request_duration_seconds` - Request latency

3. **System Resources**
   - `memory_usage_bytes` - Memory usage
   - `cpu_usage_percent` - CPU usage
   - `goroutines_count` - Goroutine count

4. **Cache Performance**
   - `cache_hits_total` - Cache hits
   - `cache_misses_total` - Cache misses
   - `cache_size` - Cache size

### Alert Rules
The following alert rules are configured by default:

1. **High Error Rate** (`high_error_rate`)
   - Trigger: Error rate > 5% for 5 minutes
   - Severity: Warning
   - Action: Check logs for error patterns

2. **High Latency** (`high_latency`)
   - Trigger: Average task latency > 10 seconds for 2 minutes
   - Severity: Warning
   - Action: Investigate slow tasks or resource constraints

3. **High Queue Depth** (`high_queue_depth`)
   - Trigger: Task queue depth > 100 for 1 minute
   - Severity: Critical
   - Action: Scale up workers or investigate task processing bottlenecks

4. **High Memory Usage** (`high_memory_usage`)
   - Trigger: Memory usage > 80% for 3 minutes
   - Severity: Warning
   - Action: Check for memory leaks or scale resources

## Troubleshooting

### Common Issues

#### 1. High Task Queue Depth
**Symptoms:**
- Slow task processing
- Increasing queue size
- High latency alerts

**Diagnosis:**
```bash
# Check queue metrics
curl http://localhost:8081/legacy-metrics | grep rechain_queue_depth

# Check worker status
curl http://localhost:8081/dashboard/summary | jq '.workers'
```

**Resolution:**
- Increase `ORCH_WORKERS` environment variable
- Check if external services (RAG, Kernel) are responding
- Verify HuggingFace API availability

#### 2. HuggingFace API Errors
**Symptoms:**
- Task failures with HF errors
- Increased `rechain_hf_errors_total` metric
- Model health status showing "fail"

**Diagnosis:**
```bash
# Check model health
curl http://localhost:8081/models/health | jq '.summary'

# Check HF ping metrics
curl http://localhost:8081/ping-metrics
```

**Resolution:**
- Verify `HF_TOKEN` is valid and has sufficient quota
- Check HuggingFace API status page
- Consider enabling fallback models

#### 3. Memory Leaks
**Symptoms:**
- Steadily increasing memory usage
- Frequent garbage collection
- `high_memory_usage` alerts

**Diagnosis:**
```bash
# Check memory metrics
curl http://localhost:8081/metrics | grep memory_usage

# Profile memory (requires pprof endpoint)
go tool pprof http://localhost:8081/debug/pprof/heap
```

**Resolution:**
- Restart orchestrator with fresh memory
- Check for goroutine leaks
- Review cache configuration (`CACHE_MAX_SIZE`)

#### 4. Authentication Failures
**Symptoms:**
- 401 Unauthorized responses
- JWT validation errors in logs
- Users unable to access protected endpoints

**Diagnosis:**
```bash
# Check auth service health
curl http://localhost:8081/health

# Verify JWT_SECRET is set
echo $JWT_SECRET
```

**Resolution:**
- Ensure `JWT_SECRET` is consistent across services
- Check token expiration
- Verify role-based access configuration

### Log Analysis

#### Log Levels
- `DEBUG`: Detailed debugging information
- `INFO`: General operational information
- `WARN`: Warning conditions
- `ERROR`: Error conditions
- `FATAL`: Critical conditions requiring immediate attention

#### Key Log Patterns to Monitor
```
# Task processing
INFO: Task completed - task_id=... duration=...

# HTTP requests
INFO: HTTP request - method=GET path=/tasks status=200 duration=...

# Service discovery
INFO: Service instance registered - name=rag url=...

# Cache operations
DEBUG: Cache hit - cache_type=task_cache key=...
DEBUG: Cache miss - cache_type=task_cache key=...

# Errors
ERROR: Failed to process task - task_id=... error=...
WARN: Service health check failed - name=... url=...
```

## Maintenance Procedures

### Regular Maintenance
1. **Log Rotation**
   - Configure log rotation to prevent disk space issues
   - Retain logs for 30 days minimum

2. **Cache Maintenance**
   - Monitor cache hit rates
   - Adjust cache size based on usage patterns
   - Clear cache during deployments if needed

3. **Database Maintenance** (if using persistent storage)
   - Regular backups
   - Index optimization
   - Vacuum/cleanup operations

### Deployment Procedures

#### Rolling Update
1. **Pre-deployment checks**
   ```bash
   # Verify current health
   curl http://localhost:8081/health
   
   # Check metrics baseline
   curl http://localhost:8081/metrics > metrics-before.txt
   ```

2. **Deploy new version**
   ```bash
   # Stop orchestrator
   systemctl stop rechain-orchestrator
   
   # Backup current version
   cp orchestrator orchestrator.backup
   
   # Deploy new binary
   cp new-orchestrator orchestrator
   
   # Start orchestrator
   systemctl start rechain-orchestrator
   ```

3. **Post-deployment verification**
   ```bash
   # Verify health
   curl http://localhost:8081/health
   
   # Check for errors in logs
   tail -f /var/log/rechain/orchestrator.log | grep -i error
   
   # Compare metrics
   curl http://localhost:8081/metrics > metrics-after.txt
   diff metrics-before.txt metrics-after.txt | head -20
   ```

#### Blue-Green Deployment
1. Deploy new version to separate environment
2. Redirect traffic gradually using load balancer
3. Monitor new version performance
4. Complete cutover or rollback as needed

### Disaster Recovery

#### Data Recovery
1. **Task State Recovery**
   - Use rollback checkpoints for failed tasks
   - Manual intervention may be required for critical tasks

2. **Cache Recovery**
   - In-memory cache: Lost on restart
   - Redis cache: Configure persistence for critical data

#### Service Recovery
1. **Orchestrator Failure**
   - Restart service
   - Check logs for root cause
   - Verify dependencies are available

2. **Dependency Failure**
   - Implement circuit breakers for external services
   - Use fallback mechanisms where available
   - Manual failover to backup services if configured

## Performance Tuning

### Configuration Tuning
```bash
# Adjust based on workload
ORCH_QUEUE_SIZE=500          # Increase for high throughput
ORCH_WORKERS=8               # Increase for parallel processing
CACHE_MAX_SIZE=1073741824    # 1GB cache size
CACHE_DEFAULT_TTL=10m        # 10 minute default TTL
```

### Monitoring Tuning
- Adjust alert thresholds based on observed baselines
- Fine-tune metric collection intervals
- Configure dashboard refresh rates

### Resource Allocation
- **CPU**: 2-4 cores minimum, scale based on workload
- **Memory**: 2-4GB minimum, monitor usage patterns
- **Disk**: 10GB for logs and temporary storage
- **Network**: Low latency to dependent services

## Security

### Authentication
- Use strong `JWT_SECRET`
- Implement token rotation
- Monitor for suspicious authentication patterns

### Authorization
- Role-based access control (RBAC)
- Principle of least privilege
- Regular access review

### Network Security
- Use TLS for all external communications
- Implement rate limiting
- Configure firewall rules
- Use private networks for internal service communication

### Secret Management
- Use environment variables or secret manager
- Never commit secrets to version control
- Regular secret rotation

## Appendix

### Useful Commands

#### Health Checks
```bash
# Basic health
curl http://localhost:8081/health

# Detailed health
curl http://localhost:8081/dashboard/summary | jq .

# Service discovery status
curl http://localhost:8081/service-discovery/status
```

#### Metrics
```bash
# All metrics (Prometheus format)
curl http://localhost:8081/metrics

# Specific metric
curl http://localhost:8081/metrics | grep rechain_tasks_total

# Convert to JSON (requires jq)
curl -s http://localhost:8081/legacy-metrics | \
  grep -v '^#' | \
  awk '{print $1 " " $2}' | \
  jq -R 'split(" ") | {metric: .[0], value: .[1]}'
```

#### Task Management
```bash
# List recent tasks
curl http://localhost:8081/tasks?limit=10

# Get task status
curl http://localhost:8081/tasks/{task_id}

# Submit test task
curl -X POST http://localhost:8081/tasks/submit \
  -H "Content-Type: application/json" \
  -d '{"type": "test", "input": "Test input"}'
```

#### Cache Management
```bash
# Cache statistics
curl http://localhost:8081/cache/stats

# Clear cache (if endpoint implemented)
curl -X POST http://localhost:8081/cache/clear
```

### Contact Information
- **Primary On-Call**: [Team Contact]
- **Secondary On-Call**: [Backup Contact]
- **Escalation Path**: [Manager Contact]
- **Incident Response**: [Incident Response Team]

### References
- [Architecture Documentation](./architecture.md)
- [API Documentation](./api.md)
- [Monitoring Setup Guide](./monitoring-setup.md)
- [Deployment Guide](./deployment.md)