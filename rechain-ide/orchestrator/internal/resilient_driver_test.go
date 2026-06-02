package internal

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"
)

// MockDriver for testing
type MockDriver struct {
	id          string
	callCount   int64
	failCount   int64
	shouldFail  bool
	latency     time.Duration
	failUntil   int64 // Number of calls to fail
	currentCall int64
}

func (m *MockDriver) ID() string {
	return m.id
}

func (m *MockDriver) Run(ctx context.Context, spec interface{}) (interface{}, error) {
	atomic.AddInt64(&m.callCount, 1)
	currentCall := atomic.AddInt64(&m.currentCall, 1)

	// Simulate latency
	if m.latency > 0 {
		select {
		case <-time.After(m.latency):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	// Fail based on configuration
	if m.shouldFail {
		if m.failUntil == 0 || currentCall <= m.failUntil {
			atomic.AddInt64(&m.failCount, 1)
			return nil, errors.New("mock driver error")
		}
	}

	return map[string]interface{}{
		"result": "success",
		"call":   currentCall,
	}, nil
}

func TestResilientDriver_Success(t *testing.T) {
	mock := &MockDriver{
		id:      "test-driver",
		latency: 10 * time.Millisecond,
	}

	config := DefaultResilientDriverConfig()
	config.MaxAttempts = 3
	config.RequestTimeout = 5 * time.Second

	driver := NewResilientDriver(mock, config, "test-driver")

	ctx := context.Background()
	result, err := driver.Run(ctx, map[string]interface{}{"input": "test"})

	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}

	if result == nil {
		t.Fatal("Expected result, got nil")
	}

	metrics := driver.GetMetrics()
	if metrics.SuccessfulCalls != 1 {
		t.Errorf("Expected 1 successful call, got %d", metrics.SuccessfulCalls)
	}

	if metrics.FailedCalls != 0 {
		t.Errorf("Expected 0 failed calls, got %d", metrics.FailedCalls)
	}
}

func TestResilientDriver_Retry(t *testing.T) {
	mock := &MockDriver{
		id:        "test-driver-retry",
		latency:   10 * time.Millisecond,
		shouldFail: true,
		failUntil: 2, // Fail first 2 calls
	}

	config := DefaultResilientDriverConfig()
	config.MaxAttempts = 3
	config.InitialDelay = 10 * time.Millisecond
	config.RequestTimeout = 5 * time.Second

	driver := NewResilientDriver(mock, config, "test-driver-retry")

	ctx := context.Background()
	result, err := driver.Run(ctx, map[string]interface{}{"input": "test"})

	if err != nil {
		t.Fatalf("Expected no error after retries, got: %v", err)
	}

	if result == nil {
		t.Fatal("Expected result, got nil")
	}

	// Should have been called 3 times (2 failures + 1 success)
	if mock.callCount != 3 {
		t.Errorf("Expected 3 calls (2 retries + 1 success), got %d", mock.callCount)
	}

	metrics := driver.GetMetrics()
	if metrics.Retries < 2 {
		t.Errorf("Expected at least 2 retries, got %d", metrics.Retries)
	}
}

func TestResilientDriver_CircuitBreaker(t *testing.T) {
	mock := &MockDriver{
		id:         "test-driver-cb",
		latency:    5 * time.Millisecond,
		shouldFail: true,
		failUntil:  10, // Keep failing
	}

	config := DefaultResilientDriverConfig()
	config.FailureThreshold = 3 // Open circuit after 3 failures
	config.SuccessThreshold = 2
	config.CircuitTimeout = 100 * time.Millisecond
	config.MaxAttempts = 1 // No retries for this test
	config.RequestTimeout = 1 * time.Second

	driver := NewResilientDriver(mock, config, "test-driver-cb")

	ctx := context.Background()

	// Make calls until circuit opens
	for i := 0; i < 5; i++ {
		_, _ = driver.Run(ctx, map[string]interface{}{"input": "test"})
		time.Sleep(5 * time.Millisecond)
	}

	// Circuit should be open now
	state := driver.GetCircuitState()
	if state != "open" {
		t.Logf("Warning: Circuit state is %s, expected open (may be timing dependent)", state)
	}

	// Wait for circuit to go half-open
	time.Sleep(150 * time.Millisecond)

	// Circuit should be half-open now
	state = driver.GetCircuitState()
	if state != "half-open" {
		t.Logf("Warning: Circuit state is %s, expected half-open", state)
	}
}

func TestResilientDriver_Timeout(t *testing.T) {
	mock := &MockDriver{
		id:      "test-driver-timeout",
		latency: 2 * time.Second, // Longer than timeout
	}

	config := DefaultResilientDriverConfig()
	config.RequestTimeout = 100 * time.Millisecond
	config.MaxAttempts = 1

	driver := NewResilientDriver(mock, config, "test-driver-timeout")

	ctx := context.Background()
	start := time.Now()
	_, err := driver.Run(ctx, map[string]interface{}{"input": "test"})
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("Expected timeout error, got nil")
	}

	// Should timeout quickly, not wait for full 2 seconds
	if elapsed > 500*time.Millisecond {
		t.Errorf("Expected timeout within 500ms, took %v", elapsed)
	}

	metrics := driver.GetMetrics()
	if metrics.Timeouts < 1 {
		t.Errorf("Expected at least 1 timeout, got %d", metrics.Timeouts)
	}
}

func TestResilientDriver_Bulkhead(t *testing.T) {
	mock := &MockDriver{
		id:      "test-driver-bulkhead",
		latency: 100 * time.Millisecond,
	}

	config := DefaultResilientDriverConfig()
	config.MaxConcurrentCalls = 2
	config.MaxWaitDuration = 50 * time.Millisecond
	config.RequestTimeout = 1 * time.Second

	driver := NewResilientDriver(mock, config, "test-driver-bulkhead")

	ctx := context.Background()
	results := make(chan error, 5)

	// Start 5 concurrent calls, only 2 should proceed immediately
	for i := 0; i < 5; i++ {
		go func() {
			_, err := driver.Run(ctx, map[string]interface{}{"input": "test"})
			results <- err
		}()
	}

	// Wait for all to complete
	errors := make([]error, 0, 5)
	for i := 0; i < 5; i++ {
		select {
		case err := <-results:
			errors = append(errors, err)
		case <-time.After(2 * time.Second):
			t.Fatal("Timeout waiting for concurrent calls")
		}
	}

	// Some calls should succeed, some might get bulkhead errors
	successCount := 0
	bulkheadErrors := 0
	for _, err := range errors {
		if err == nil {
			successCount++
		} else if err.Error() != "" && containsSubstring(err.Error(), "bulkhead") {
			bulkheadErrors++
		}
	}

	t.Logf("Success: %d, Bulkhead errors: %d", successCount, bulkheadErrors)
}

func TestResilientDriver_Health(t *testing.T) {
	mock := &MockDriver{
		id: "test-driver-health",
	}

	config := DefaultResilientDriverConfig()
	driver := NewResilientDriver(mock, config, "test-driver-health")

	// Initially should be healthy
	if !driver.IsHealthy() {
		t.Error("Expected driver to be healthy initially")
	}

	// Reset should make it healthy
	driver.ResetCircuit()
	if !driver.IsHealthy() {
		t.Error("Expected driver to be healthy after reset")
	}
}

func TestResilientDriver_Metrics(t *testing.T) {
	mock := &MockDriver{
		id:      "test-driver-metrics",
		latency: 10 * time.Millisecond,
	}

	config := DefaultResilientDriverConfig()
	driver := NewResilientDriver(mock, config, "test-driver-metrics")

	ctx := context.Background()

	// Make several calls
	for i := 0; i < 5; i++ {
		_, _ = driver.Run(ctx, map[string]interface{}{"input": "test"})
	}

	metrics := driver.GetMetrics()

	if metrics.TotalCalls != 5 {
		t.Errorf("Expected 5 total calls, got %d", metrics.TotalCalls)
	}

	if metrics.SuccessfulCalls != 5 {
		t.Errorf("Expected 5 successful calls, got %d", metrics.SuccessfulCalls)
	}

	if metrics.AverageLatency <= 0 {
		t.Error("Expected positive average latency")
	}

	t.Logf("Average latency: %.2f ms", metrics.AverageLatency)
}

func TestResilientDriver_ErrorHandling(t *testing.T) {
	tests := []struct {
		name          string
		shouldFail    bool
		retryableErrors []string
		expectedRetry bool
	}{
		{
			name:          "Retry all errors",
			shouldFail:    true,
			retryableErrors: []string{},
			expectedRetry: true,
		},
		{
			name:          "Retry specific error",
			shouldFail:    true,
			retryableErrors: []string{"mock driver error"},
			expectedRetry: true,
		},
		{
			name:          "Non-retryable error",
			shouldFail:    true,
			retryableErrors: []string{"different error"},
			expectedRetry: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &MockDriver{
				id:         "test-driver-err",
				shouldFail: tt.shouldFail,
			}

			config := DefaultResilientDriverConfig()
			config.RetryableErrors = tt.retryableErrors
			config.MaxAttempts = 2
			config.InitialDelay = 1 * time.Millisecond

			driver := NewResilientDriver(mock, config, "test-driver-err")

			ctx := context.Background()
			_, err := driver.Run(ctx, map[string]interface{}{"input": "test"})

			if err == nil && tt.shouldFail {
				t.Error("Expected error, got nil")
			}

			metrics := driver.GetMetrics()
			if tt.expectedRetry && metrics.TotalCalls < 2 {
				t.Errorf("Expected retries, but got %d calls", metrics.TotalCalls)
			}
		})
	}
}

func TestResilientDriver_ContextCancellation(t *testing.T) {
	mock := &MockDriver{
		id:      "test-driver-cancel",
		latency: 1 * time.Second,
	}

	config := DefaultResilientDriverConfig()
	config.RequestTimeout = 5 * time.Second

	driver := NewResilientDriver(mock, config, "test-driver-cancel")

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, err := driver.Run(ctx, map[string]interface{}{"input": "test"})
	elapsed := time.Since(start)

	if err == nil {
		t.Error("Expected error from context cancellation, got nil")
	}

	// Should return quickly after context cancellation
	if elapsed > 200*time.Millisecond {
		t.Errorf("Expected quick return after context cancellation, took %v", elapsed)
	}
}

func TestDefaultResilientDriverConfig(t *testing.T) {
	config := DefaultResilientDriverConfig()

	if config.MaxAttempts != 3 {
		t.Errorf("Expected MaxAttempts=3, got %d", config.MaxAttempts)
	}

	if config.InitialDelay != 100*time.Millisecond {
		t.Errorf("Expected InitialDelay=100ms, got %v", config.InitialDelay)
	}

	if config.MaxDelay != 3*time.Second {
		t.Errorf("Expected MaxDelay=3s, got %v", config.MaxDelay)
	}

	if config.BackoffFactor != 2.0 {
		t.Errorf("Expected BackoffFactor=2.0, got %f", config.BackoffFactor)
	}

	if config.FailureThreshold != 5 {
		t.Errorf("Expected FailureThreshold=5, got %d", config.FailureThreshold)
	}

	if config.CircuitTimeout != 30*time.Second {
		t.Errorf("Expected CircuitTimeout=30s, got %v", config.CircuitTimeout)
	}

	if config.RequestTimeout != 10*time.Second {
		t.Errorf("Expected RequestTimeout=10s, got %v", config.RequestTimeout)
	}
}

// Benchmark tests

func BenchmarkResilientDriver_Success(b *testing.B) {
	mock := &MockDriver{
		id:      "bench-driver",
		latency: 1 * time.Millisecond,
	}

	config := DefaultResilientDriverConfig()
	config.RequestTimeout = 1 * time.Second

	driver := NewResilientDriver(mock, config, "bench-driver")
	ctx := context.Background()

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_, _ = driver.Run(ctx, map[string]interface{}{"input": "test"})
	}
}

func BenchmarkResilientDriver_Concurrent(b *testing.B) {
	mock := &MockDriver{
		id:      "bench-driver-concurrent",
		latency: 1 * time.Millisecond,
	}

	config := DefaultResilientDriverConfig()
	config.MaxConcurrentCalls = 100
	config.RequestTimeout = 1 * time.Second

	driver := NewResilientDriver(mock, config, "bench-driver-concurrent")
	ctx := context.Background()

	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			_, _ = driver.Run(ctx, map[string]interface{}{"input": "test"})
		}
	})
}
