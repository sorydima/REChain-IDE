package performance

import (
	"context"
	"time"
)

// Example benchmarks for testing the performance framework

// SleepBenchmark is a simple benchmark that sleeps for a specified duration
type SleepBenchmark struct {
	name     string
	sleepDur time.Duration
}

// NewSleepBenchmark creates a new sleep benchmark
func NewSleepBenchmark(name string, sleepDur time.Duration) *SleepBenchmark {
	return &SleepBenchmark{
		name:     name,
		sleepDur: sleepDur,
	}
}

// Name returns the benchmark name
func (b *SleepBenchmark) Name() string {
	return b.name
}

// Setup performs setup operations
func (b *SleepBenchmark) Setup(ctx context.Context) error {
	return nil
}

// Run runs the benchmark
func (b *SleepBenchmark) Run(ctx context.Context, iterations int) ([]time.Duration, []error) {
	durations := make([]time.Duration, iterations)
	errors := make([]error, iterations)
	
	for i := 0; i < iterations; i++ {
		select {
		case <-ctx.Done():
			return durations[:i], errors[:i]
		default:
			start := time.Now()
			time.Sleep(b.sleepDur)
			durations[i] = time.Since(start)
		}
	}
	
	return durations, errors
}

// Teardown performs cleanup operations
func (b *SleepBenchmark) Teardown(ctx context.Context) error {
	return nil
}

// HTTPRequestBenchmark simulates HTTP requests (mock implementation)
type HTTPRequestBenchmark struct {
	name      string
	baseURL   string
	client    interface{} // Would be *http.Client in real implementation
}

// NewHTTPRequestBenchmark creates a new HTTP request benchmark
func NewHTTPRequestBenchmark(name, baseURL string) *HTTPRequestBenchmark {
	return &HTTPRequestBenchmark{
		name:    name,
		baseURL: baseURL,
	}
}

// Name returns the benchmark name
func (b *HTTPRequestBenchmark) Name() string {
	return b.name
}

// Setup performs setup operations
func (b *HTTPRequestBenchmark) Setup(ctx context.Context) error {
	// In real implementation, would create HTTP client
	return nil
}

// Run runs the benchmark
func (b *HTTPRequestBenchmark) Run(ctx context.Context, iterations int) ([]time.Duration, []error) {
	durations := make([]time.Duration, iterations)
	errors := make([]error, iterations)
	
	// Simulate HTTP requests with variable latency
	for i := 0; i < iterations; i++ {
		select {
		case <-ctx.Done():
			return durations[:i], errors[:i]
		default:
			start := time.Now()
			
			// Simulate network latency (50-150ms)
			latency := 50*time.Millisecond + time.Duration(i%100)*time.Millisecond
			time.Sleep(latency)
			
			// Simulate occasional errors (5% error rate)
			if i%20 == 0 {
				errors[i] = context.DeadlineExceeded
			} else {
				durations[i] = time.Since(start)
			}
		}
	}
	
	return durations, errors
}

// Teardown performs cleanup operations
func (b *HTTPRequestBenchmark) Teardown(ctx context.Context) error {
	return nil
}

// CacheBenchmark simulates cache operations
type CacheBenchmark struct {
	name        string
	operation   string // "get", "set", "both"
	keyCount    int
	valueSize   int
}

// NewCacheBenchmark creates a new cache benchmark
func NewCacheBenchmark(name, operation string, keyCount, valueSize int) *CacheBenchmark {
	return &CacheBenchmark{
		name:      name,
		operation: operation,
		keyCount:  keyCount,
		valueSize: valueSize,
	}
}

// Name returns the benchmark name
func (b *CacheBenchmark) Name() string {
	return b.name
}

// Setup performs setup operations
func (b *CacheBenchmark) Setup(ctx context.Context) error {
	// In real implementation, would initialize cache
	return nil
}

// Run runs the benchmark
func (b *CacheBenchmark) Run(ctx context.Context, iterations int) ([]time.Duration, []error) {
	durations := make([]time.Duration, iterations)
	errors := make([]error, iterations)
	
	// Simulate cache operations
	for i := 0; i < iterations; i++ {
		select {
		case <-ctx.Done():
			return durations[:i], errors[:i]
		default:
			start := time.Now()
			
			// Simulate cache operation latency (1-10ms)
			latency := time.Duration(1+(i%10)) * time.Millisecond
			time.Sleep(latency)
			
			durations[i] = time.Since(start)
		}
	}
	
	return durations, nil
}

// Teardown performs cleanup operations
func (b *CacheBenchmark) Teardown(ctx context.Context) error {
	return nil
}

// DatabaseBenchmark simulates database operations
type DatabaseBenchmark struct {
	name      string
	queryType string // "select", "insert", "update", "delete"
	rowCount  int
}

// NewDatabaseBenchmark creates a new database benchmark
func NewDatabaseBenchmark(name, queryType string, rowCount int) *DatabaseBenchmark {
	return &DatabaseBenchmark{
		name:      name,
		queryType: queryType,
		rowCount:  rowCount,
	}
}

// Name returns the benchmark name
func (b *DatabaseBenchmark) Name() string {
	return b.name
}

// Setup performs setup operations
func (b *DatabaseBenchmark) Setup(ctx context.Context) error {
	// In real implementation, would connect to database
	return nil
}

// Run runs the benchmark
func (b *DatabaseBenchmark) Run(ctx context.Context, iterations int) ([]time.Duration, []error) {
	durations := make([]time.Duration, iterations)
	errors := make([]error, iterations)
	
	// Simulate database operations with different latencies based on query type
	for i := 0; i < iterations; i++ {
		select {
		case <-ctx.Done():
			return durations[:i], errors[:i]
		default:
			start := time.Now()
			
			var latency time.Duration
			switch b.queryType {
			case "select":
				latency = 5*time.Millisecond + time.Duration(i%20)*time.Millisecond
			case "insert":
				latency = 10*time.Millisecond + time.Duration(i%30)*time.Millisecond
			case "update":
				latency = 8*time.Millisecond + time.Duration(i%25)*time.Millisecond
			case "delete":
				latency = 3*time.Millisecond + time.Duration(i%15)*time.Millisecond
			default:
				latency = 5 * time.Millisecond
			}
			
			time.Sleep(latency)
			durations[i] = time.Since(start)
		}
	}
	
	return durations, nil
}

// Teardown performs cleanup operations
func (b *DatabaseBenchmark) Teardown(ctx context.Context) error {
	return nil
}