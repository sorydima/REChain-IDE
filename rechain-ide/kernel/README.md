# Kernel Module

Core IDE kernel runtime with sandboxed execution, policy enforcement, and driver management.

## Overview

The Kernel module provides a secure, isolated execution environment for AI models, tools, and code execution within the REChain IDE. It enforces security policies, manages resource limits, and provides a driver registry for model backends.

## Features

- **Secure Sandboxing**: Isolated execution environment with resource limits
- **Policy Engine**: Rule-based policy enforcement with priority-based evaluation
- **Driver Registry**: Management of model drivers with health checks
- **Resource Management**: CPU, memory, disk, and timeout limits
- **Monitoring Integration**: Prometheus metrics and monitoring
- **RESTful API**: HTTP endpoints for all kernel operations

## API Endpoints

### `POST /run`

Execute a command in the sandbox with policy enforcement.

**Request:**
```json
{
  "schema_version": "0.2.0",
  "id": "task-123",
  "command": "python",
  "args": ["script.py", "--input", "data"],
  "input": "optional input data",
  "env": ["VAR1=value1", "VAR2=value2"],
  "work_dir": "/tmp",
  "user": "developer",
  "timeout_ms": 30000,
  "resources": {
    "cpu_shares": 1024,
    "memory_mb": 512,
    "disk_mb": 1024
  }
}
```

**Response:**
```json
{
  "schema_version": "0.2.0",
  "id": "task-123",
  "allowed": true,
  "output": "Execution output...",
  "error": "",
  "started_at": "2024-01-01T00:00:00Z",
  "completed_at": "2024-01-01T00:00:05Z",
  "exit_code": 0,
  "duration_ms": 5000,
  "resource_usage": {
    "cpu_time_ms": 4500,
    "memory_kb": 256000,
    "disk_usage_kb": 1024
  }
}
```

### `POST /driver/register`

Register a new model driver.

**Request:**
```json
{
  "schema_version": "0.2.0",
  "id": "python-model",
  "name": "Python Model Driver",
  "type": "local",
  "command": "python",
  "args": ["model_driver.py"],
  "env": {
    "MODEL_PATH": "/models/python",
    "PYTHONPATH": "/src"
  },
  "description": "Python-based AI model driver",
  "enabled": true,
  "health_check": {
    "command": "python -c \"print('ok')\"",
    "timeout": 5
  }
}
```

**Response:**
```json
{
  "schema_version": "0.2.0",
  "id": "python-model",
  "success": true,
  "message": ""
}
```

### `POST /driver/execute`

Execute a registered driver.

**Request:**
```json
{
  "schema_version": "0.2.0",
  "driver_id": "python-model",
  "input": "Model input data",
  "timeout_ms": 10000
}
```

**Response:** Same as `/run` endpoint

### `GET /driver/list`

List all registered drivers.

**Response:**
```json
{
  "schema_version": "0.2.0",
  "drivers": [
    {
      "id": "python-model",
      "name": "Python Model Driver",
      "type": "local",
      "command": "python",
      "args": ["model_driver.py"],
      "enabled": true
    }
  ],
  "count": 1
}
```

### `GET /policy/rules`

Get all policy rules.

**Response:**
```json
{
  "schema_version": "0.2.0",
  "success": true,
  "rules": [
    {
      "id": "allow-safe-commands",
      "name": "Allow Safe Commands",
      "description": "Allow basic safe commands for development",
      "action": "allow",
      "priority": 100,
      "conditions": [
        {
          "field": "command",
          "operator": "in",
          "value": "ls,cat,echo,find,grep,curl,wget,python,node,npm,go,git"
        }
      ]
    }
  ]
}
```

### `POST /policy/rules`

Add a new policy rule.

**Request:**
```json
{
  "schema_version": "0.2.0",
  "rule": {
    "id": "custom-rule",
    "name": "Custom Rule",
    "description": "Custom policy rule",
    "action": "allow",
    "priority": 75,
    "conditions": [
      {
        "field": "command",
        "operator": "equals",
        "value": "custom-tool"
      }
    ]
  }
}
```

### `DELETE /policy/rules/{id}`

Remove a policy rule.

### `GET /health`

Health check endpoint.

**Response:** `ok`

### `GET /metrics`

Prometheus metrics endpoint.

### `GET /monitoring/metrics`

Alternative metrics endpoint (if monitoring is enabled).

## Policy Engine

The policy engine evaluates execution requests against a set of rules with priorities. Rules are evaluated in priority order (higher priority first).

### Rule Structure

```json
{
  "id": "rule-id",
  "name": "Rule Name",
  "description": "Rule description",
  "action": "allow|deny",
  "priority": 100,
  "conditions": [
    {
      "field": "command|arg|user|task_id",
      "operator": "equals|contains|matches|in|startsWith|endsWith",
      "value": "value to match"
    }
  ]
}
```

### Default Rules

1. **Allow Safe Commands**: Basic development commands (ls, cat, echo, etc.)
2. **Deny Dangerous Commands**: Commands that could harm the system (rm, dd, etc.)
3. **Deny Shell Metacharacters**: Commands with shell metacharacters
4. **Deny File System Access**: Access to sensitive file system locations
5. **Allow Model Drivers**: Execution of model driver commands

## Sandboxing

The sandbox provides:

1. **Isolated Execution**: Each execution runs in a temporary directory
2. **Resource Limits**: CPU, memory, disk, and time limits
3. **Policy Enforcement**: All executions are evaluated against policies
4. **Cleanup**: Automatic cleanup of temporary files

### Resource Limits

- **CPU Shares**: Relative CPU allocation (default: 1024)
- **Memory**: Memory limit in MB (default: 512 MB)
- **Disk**: Disk limit in MB (default: 1024 MB)
- **Timeout**: Execution timeout in seconds (default: 30 seconds)

## Driver Registry

The driver registry manages model drivers:

1. **Registration**: Register drivers with configuration
2. **Execution**: Execute drivers with input data
3. **Health Checks**: Periodic health checks for drivers
4. **Management**: Enable/disable drivers dynamically

## Configuration

Environment variables:

- `KERNEL_WORK_DIR`: Sandbox working directory (default: `/tmp/rechain-sandbox`)
- `KERNEL_MAX_TIMEOUT_MS`: Maximum timeout in milliseconds (default: 30000)
- `KERNEL_DEFAULT_MEMORY_MB`: Default memory limit (default: 512)
- `KERNEL_DEFAULT_CPU_SHARES`: Default CPU shares (default: 1024)

## Integration with Orchestrator

The kernel integrates with the orchestrator for model execution:

```go
// Example integration
kernelClient := NewKernelClient("http://kernel:8082")
result, err := kernelClient.ExecuteDriver("python-model", inputData)
```

## Development

### Building

```bash
cd rechain-ide/kernel
go build ./cmd/kernel
```

### Testing

```bash
go test ./...
go test -v ./internal/...
```

### Running

```bash
./kernel
# or with custom port
PORT=9090 ./kernel
```

## Docker

```bash
docker build -t rechain-kernel .
docker run -p 8082:8082 rechain-kernel
```

## Monitoring

The module exposes Prometheus metrics at `/metrics`:

- `rechain_kernel_runs_total`: Total run requests
- `rechain_kernel_allowed_total`: Allowed runs
- `rechain_kernel_denied_total`: Denied runs
- `rechain_kernel_errors_total`: Run errors
- `rechain_kernel_driver_runs_total`: Driver executions
- `rechain_kernel_policy_changes_total`: Policy changes
- `rechain_kernel_run_latency_ms`: Run latency histogram

## Security Considerations

1. **Default Deny**: No rule matches → execution denied
2. **Resource Limits**: Prevent resource exhaustion attacks
3. **Path Restrictions**: Limit filesystem access
4. **Command Validation**: Validate commands and arguments
5. **User Context**: Support user-based policies (future)

## Performance

- Execution overhead: ~10ms for policy evaluation
- Sandbox creation: ~5ms per execution
- Driver execution: Depends on driver implementation
- Concurrent executions: Limited by system resources

## Future Enhancements

1. **Container-based Isolation**: Docker/container runtime integration
2. **Network Policies**: Control network access
3. **Audit Logging**: Detailed execution logging
4. **Dynamic Policy Updates**: Hot-reload of policies
5. **Multi-tenant Support**: Isolation between users/projects
6. **GPU Resource Management**: GPU allocation for ML models
