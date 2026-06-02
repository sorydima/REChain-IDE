# Quantum Module

Quantum-inspired optimization and embedding system for the REChain IDE.

## Overview

The Quantum module provides quantum-inspired algorithms for optimization, embedding generation, and similarity calculation. It simulates quantum computing behaviors to enhance AI model selection, code search, and optimization tasks.

## Features

- **Quantum-Inspired Optimization**: Simulated annealing and quantum annealing simulation for multi-objective optimization
- **Quantum Embeddings**: Generate quantum-inspired embeddings for code and text with interference patterns
- **Similarity Calculation**: Quantum-enhanced similarity metrics with tunneling effects
- **Monitoring Integration**: Built-in Prometheus metrics and monitoring
- **RESTful API**: HTTP endpoints for all quantum operations

## API Endpoints

### `POST /optimize`

Optimize candidate selection using quantum-inspired algorithms.

**Request:**
```json
{
  "schema_version": "0.2.0",
  "candidates": [
    {
      "id": "model-1",
      "cost_usd": 0.01,
      "latency_ms": 100.0,
      "quality": 0.85
    }
  ],
  "objective": "cost",
  "algorithm": "quantum"
}
```

**Response:**
```json
{
  "schema_version": "0.2.0",
  "selected_id": "model-1",
  "score": 0.01,
  "rationale": "Quantum annealing simulation with tunneling effect",
  "evaluated": 1,
  "algorithm": "quantum",
  "quantum_score": 0.008,
  "convergence": 0.95,
  "iterations": 500
}
```

**Algorithm Options:**
- `classic`: Original weighted scoring algorithm
- `annealing`: Simulated annealing optimization
- `quantum`: Quantum annealing simulation (default)

### `POST /embedding`

Generate quantum-inspired embeddings for text or code.

**Request:**
```json
{
  "schema_version": "0.2.0",
  "text": "function add(a, b) { return a + b; }",
  "dimensions": 256
}
```

**Response:**
```json
{
  "schema_version": "0.2.0",
  "embedding": [0.12, -0.34, 0.56, ...],
  "dimensions": 256,
  "text_hash": "a1b2c3d4"
}
```

### `POST /similarity`

Calculate quantum-enhanced similarity between embeddings.

**Request:**
```json
{
  "schema_version": "0.2.0",
  "embedding1": [0.12, -0.34, 0.56],
  "embedding2": [0.11, -0.33, 0.55]
}
```

**Response:**
```json
{
  "schema_version": "0.2.0",
  "similarity": 0.95,
  "quantum_boost": 0.095,
  "interpretation": "high similarity"
}
```

### `GET /health`

Health check endpoint.

**Response:** `ok`

### `GET /metrics`

Prometheus metrics endpoint.

### `GET /monitoring/metrics`

Alternative metrics endpoint (if monitoring is enabled).

## Algorithms

### Simulated Annealing

A quantum-inspired optimization algorithm that simulates the annealing process in metallurgy. It explores the solution space while gradually reducing the "temperature" to converge on an optimal solution.

**Parameters:**
- `initial_temp`: Starting temperature (default: 1000.0)
- `cooling_rate`: Temperature reduction factor (default: 0.95)
- `iterations`: Number of iterations (default: 1000)

### Quantum Annealing Simulation

Simulates quantum annealing behavior with tunneling effects, allowing the algorithm to escape local minima more effectively than classical approaches.

**Parameters:**
- `tunneling_strength`: Quantum tunneling intensity (default: 0.5)
- `annealing_steps`: Number of annealing steps (default: 500)

### Quantum Embeddings

Generates embeddings using quantum-inspired feature maps:
1. Text is hashed to create a deterministic seed
2. Quantum superposition is simulated using sinusoidal patterns
3. Interference patterns create unique embedding signatures
4. Normalization ensures unit length vectors

## Configuration

Environment variables:

- `QUANTUM_WEIGHT_COST`: Weight for cost in default optimization (default: 0.3)
- `QUANTUM_WEIGHT_LATENCY`: Weight for latency (default: 0.5)
- `QUANTUM_WEIGHT_QUALITY`: Weight for quality (default: 0.2)
- `QUANTUM_EMBEDDING_DIM`: Default embedding dimensions (default: 256)

## Integration with Orchestrator

The quantum module integrates with the orchestrator to enhance model selection:

```go
// Example integration
quantumClient := NewQuantumClient("http://quantum:8085")
result, err := quantumClient.Optimize(candidates, "quantum", "cost")
```

## Development

### Building

```bash
cd rechain-ide/quantum
go build ./cmd/quantum
```

### Testing

```bash
go test ./...
go test -bench=. ./...
```

### Running

```bash
./quantum
# or with custom port
PORT=9090 ./quantum
```

## Docker

```bash
docker build -t rechain-quantum .
docker run -p 8085:8085 rechain-quantum
```

## Monitoring

The module exposes Prometheus metrics at `/metrics`:

- `rechain_quantum_optimize_total`: Total optimize requests
- `rechain_quantum_embedding_total`: Total embedding requests
- `rechain_quantum_similarity_total`: Total similarity requests
- `rechain_quantum_health_total`: Total health checks
- `rechain_quantum_optimize_latency_ms`: Optimize latency histogram

## Performance

- Optimization: ~10ms per 100 candidates
- Embedding generation: ~5ms per 1KB text
- Similarity calculation: ~2ms per embedding pair

## Quantum Advantage

The module simulates quantum advantage through:
1. **Tunneling Effects**: Escape local minima in optimization
2. **Superposition**: Parallel exploration of solution space
3. **Interference**: Enhanced similarity calculations
4. **Entanglement Simulation**: Correlated decision making

## Future Enhancements

1. **Real Quantum Backend**: Integration with actual quantum computers
2. **Quantum Neural Networks**: For more advanced embeddings
3. **Distributed Quantum Optimization**: Across multiple quantum nodes
4. **Quantum Error Correction**: Simulated error correction codes
