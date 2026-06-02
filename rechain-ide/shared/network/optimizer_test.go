package network

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"rechain-ide/shared/logging"
)

// MockLogger is a mock logger for testing
type MockLogger struct {
	infos  []string
	errors []string
	warns  []string
}

func (m *MockLogger) Debug(msg string, fields ...logging.Field) {}
func (m *MockLogger) Info(msg string, fields ...logging.Field) {
	m.infos = append(m.infos, msg)
}
func (m *MockLogger) Warn(msg string, fields ...logging.Field) {
	m.warns = append(m.warns, msg)
}
func (m *MockLogger) Error(msg string, fields ...logging.Field) {
	m.errors = append(m.errors, msg)
}
func (m *MockLogger) Fatal(msg string, fields ...logging.Field) {
	panic(msg)
}
func (m *MockLogger) Panic(msg string, fields ...logging.Field) {
	panic(msg)
}
func (m *MockLogger) With(fields ...logging.Field) logging.Logger {
	return m
}
func (m *MockLogger) SetLevel(level logging.LogLevel) {}

// MockMetrics is a mock metrics collector for testing
type MockMetrics struct {
	errors []struct {
		errorType string
		component string
		severity  string
	}
}

func (m *MockMetrics) RecordError(errorType, component, severity string) {
	m.errors = append(m.errors, struct {
		errorType string
		component string
		severity  string
	}{errorType, component, severity})
}

// Other methods that might be called (stubs)
func (m *MockMetrics) RecordRetry(component, operation string) {}
func (m *MockMetrics) RecordTask(taskType, status, model string, duration time.Duration) {}
func (m *MockMetrics) RecordAIRequest(model, provider, status string, duration time.Duration, tokens int, cost float64) {}
func (m *MockMetrics) RecordDBQuery(operation, table, status string, duration time.Duration) {}
func (m *MockMetrics) RecordCacheHit(cache, keyPattern string) {}
func (m *MockMetrics) RecordCacheMiss(cache, keyPattern string) {}
func (m *MockMetrics) SetTaskQueueSize(size int) {}
func (m *MockMetrics) SetTaskQueueDuration(taskType, priority string, duration time.Duration) {}
func (m *MockMetrics) SetSystemMetrics(memoryBytes, cpuPercent float64, goroutines int) {}
func (m *MockMetrics) SetDBConnections(connections int) {}
func (m *MockMetrics) SetCacheSize(size int) {}
func (m *MockMetrics) Handler() http.Handler { return nil }

func TestNewOptimizedHTTPClient(t *testing.T) {
	logger := &MockLogger{}
	metrics := &MockMetrics{}
	config := DefaultHTTPClientConfig()
	
	client := NewOptimizedHTTPClient(config, logger, metrics)
	defer client.Close()
	
	if client == nil {
		t.Fatal("Expected OptimizedHTTPClient to be created")
	}
	
	if client.client == nil {
		t.Error("Expected HTTP client to be initialized")
	}
	
	if client.circuitBreaker == nil {
		t.Error("Expected circuit breaker to be initialized")
	}
}

func TestOptimizedHTTPClient_Get(t *testing.T) {
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status": "ok"}`))
	}))
	defer server.Close()
	
	logger := &MockLogger{}
	metrics := &MockMetrics{}
	config := DefaultHTTPClientConfig()
	config.Timeout = 5 * time.Second
	
	client := NewOptimizedHTTPClient(config, logger, metrics)
	defer client.Close()
	
	// Test GET request
	resp, err := client.Get(server.URL)
	if err != nil {
		t.Fatalf("Failed to make GET request: %v", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}
}

func TestOptimizedHTTPClient_Post(t *testing.T) {
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		
		if r.Header.Get("Content-Type") != "application/json" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{"id": 123, "status": "created"}`))
	}))
	defer server.Close()
	
	logger := &MockLogger{}
	metrics := &MockMetrics{}
	config := DefaultHTTPClientConfig()
	config.Timeout = 5 * time.Second
	
	client := NewOptimizedHTTPClient(config, logger, metrics)
	defer client.Close()
	
	// Test POST request
	requestBody := map[string]interface{}{
		"name":  "test",
		"value": 123,
	}
	
	resp, err := client.Post(server.URL, requestBody)
	if err != nil {
		t.Fatalf("Failed to make POST request: %v", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusCreated {
		t.Errorf("Expected status 201, got %d", resp.StatusCode)
	}
}

func TestOptimizedHTTPClient_Retry(t *testing.T) {
	attempts := 0
	
	// Create test server that fails first two attempts
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"attempt": ` + string(rune(attempts)) + `}`))
	}))
	defer server.Close()
	
	logger := &MockLogger{}
	metrics := &MockMetrics{}
	config := DefaultHTTPClientConfig()
	config.Timeout = 5 * time.Second
	config.MaxRetries = 3
	config.RetryDelay = 10 * time.Millisecond // Short delay for testing
	
	client := NewOptimizedHTTPClient(config, logger, metrics)
	defer client.Close()
	
	// Test GET request with retries
	resp, err := client.Get(server.URL)
	if err != nil {
		t.Fatalf("Failed to make GET request: %v", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}
	
	if attempts != 3 {
		t.Errorf("Expected 3 attempts, got %d", attempts)
	}
}

func TestOptimizedHTTPClient_CircuitBreaker(t *testing.T) {
	failures := 0
	
	// Create test server that always fails
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		failures++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	
	logger := &MockLogger{}
	metrics := &MockMetrics{}
	config := DefaultHTTPClientConfig()
	config.Timeout = 5 * time.Second
	config.MaxRetries = 0 // Disable retries for this test
	config.CircuitBreaker.FailureThreshold = 2
	config.CircuitBreaker.Timeout = 100 * time.Millisecond
	
	client := NewOptimizedHTTPClient(config, logger, metrics)
	defer client.Close()
	
	// Make requests until circuit breaker opens
	circuitBreakerKey := "test-service"
	
	for i := 0; i < 5; i++ {
		req, _ := http.NewRequest("GET", server.URL, nil)
		_, err := client.Do(req, RequestOptions{
			CircuitBreakerKey: circuitBreakerKey,
		})
		
		if i < 2 {
			// First two requests should go through
			if err == nil {
				t.Errorf("Request %d should have failed", i)
			}
		} else {
			// After circuit breaker opens, requests should be rejected
			if err == nil || err.Error() != "circuit breaker is open" {
				t.Errorf("Request %d should have been rejected by circuit breaker, got error: %v", i, err)
			}
		}
		
		// Small delay
		time.Sleep(10 * time.Millisecond)
	}
	
	// Wait for circuit breaker timeout
	time.Sleep(150 * time.Millisecond)
	
	// Circuit breaker should be half-open now
	state := client.circuitBreaker.State()
	if state != CircuitBreakerHalfOpen {
		t.Errorf("Expected circuit breaker to be half-open, got %s", state)
	}
}

func TestOptimizedHTTPClient_ExecuteBatch(t *testing.T) {
	requestCount := 0
	
	// Create test server
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"request": ` + string(rune(requestCount)) + `}`))
	}))
	defer server.Close()
	
	logger := &MockLogger{}
	metrics := &MockMetrics{}
	config := DefaultHTTPClientConfig()
	config.Timeout = 5 * time.Second
	
	client := NewOptimizedHTTPClient(config, logger, metrics)
	defer client.Close()
	
	// Create batch request
	batch := BatchRequest{
		Requests: []BatchRequestItem{
			{
				Method: "GET",
				URL:    server.URL + "/1",
			},
			{
				Method: "GET",
				URL:    server.URL + "/2",
			},
			{
				Method: "GET",
				URL:    server.URL + "/3",
			},
		},
		Parallel: true,
	}
	
	// Execute batch
	result := client.ExecuteBatch(batch)
	
	if len(result.Responses) != 3 {
		t.Errorf("Expected 3 responses, got %d", len(result.Responses))
	}
	
	for i, item := range result.Responses {
		if item.Error != nil {
			t.Errorf("Request %d failed: %v", i, item.Error)
		}
		if item.Response == nil {
			t.Errorf("Request %d has nil response", i)
		} else if item.Response.StatusCode != http.StatusOK {
			t.Errorf("Request %d expected status 200, got %d", i, item.Response.StatusCode)
		}
	}
}

func TestOptimizedHTTPClient_ContextCancellation(t *testing.T) {
	// Create test server with delay
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	
	logger := &MockLogger{}
	metrics := &MockMetrics{}
	config := DefaultHTTPClientConfig()
	config.Timeout = 5 * time.Second
	
	client := NewOptimizedHTTPClient(config, logger, metrics)
	defer client.Close()
	
	// Create context with short timeout
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	
	req, _ := http.NewRequest("GET", server.URL, nil)
	_, err := client.Do(req, RequestOptions{
		Context: ctx,
	})
	
	if err == nil {
		t.Error("Expected context cancellation error")
	}
	
	if !isContextError(err) {
		t.Errorf("Expected context error, got: %v", err)
	}
}

func TestDefaultHTTPClientConfig(t *testing.T) {
	config := DefaultHTTPClientConfig()
	
	if config.MaxIdleConns != 100 {
		t.Errorf("Expected MaxIdleConns=100, got %d", config.MaxIdleConns)
	}
	
	if config.MaxIdleConnsPerHost != 10 {
		t.Errorf("Expected MaxIdleConnsPerHost=10, got %d", config.MaxIdleConnsPerHost)
	}
	
	if config.IdleConnTimeout != 90*time.Second {
		t.Errorf("Expected IdleConnTimeout=90s, got %v", config.IdleConnTimeout)
	}
	
	if config.MaxRetries != 3 {
		t.Errorf("Expected MaxRetries=3, got %d", config.MaxRetries)
	}
}

func TestCircuitBreaker_StateTransitions(t *testing.T) {
	config := CircuitBreakerConfig{
		FailureThreshold: 2,
		SuccessThreshold: 2,
		Timeout:          100 * time.Millisecond,
		HalfOpenMaxRequests: 1,
	}
	
	cb := NewCircuitBreaker(config)
	
	// Initial state should be closed
	if cb.State() != CircuitBreakerClosed {
		t.Errorf("Expected initial state closed, got %s", cb.State())
	}
	
	// Record failures until circuit opens
	cb.RecordFailure("test")
	if cb.State() != CircuitBreakerClosed {
		t.Errorf("Expected state closed after 1 failure, got %s", cb.State())
	}
	
	cb.RecordFailure("test")
	if cb.State() != CircuitBreakerOpen {
		t.Errorf("Expected state open after 2 failures, got %s", cb.State())
	}
	
	// Should not allow requests when open
	if cb.Allow("test") {
		t.Error("Expected circuit breaker to not allow requests when open")
	}
	
	// Wait for timeout
	time.Sleep(150 * time.Millisecond)
	
	// Should transition to half-open and allow limited requests
	if !cb.Allow("test") {
		t.Error("Expected circuit breaker to allow requests when half-open")
	}
	
	// Record success to close circuit
	cb.RecordSuccess("test")
	if cb.State() != CircuitBreakerHalfOpen {
		t.Errorf("Expected state half-open after 1 success, got %s", cb.State())
	}
	
	cb.RecordSuccess("test")
	if cb.State() != CircuitBreakerClosed {
		t.Errorf("Expected state closed after 2 successes, got %s", cb.State())
	}
}

func TestGetGlobalOptimizedHTTPClient(t *testing.T) {
	logger := &MockLogger{}
	metrics := &MockMetrics{}
	
	// First call should create client
	client1 := GetGlobalOptimizedHTTPClient(logger, metrics)
	if client1 == nil {
		t.Fatal("Expected global client to be created")
	}
	
	// Second call should return same client
	client2 := GetGlobalOptimizedHTTPClient(logger, metrics)
	if client1 != client2 {
		t.Error("Expected GetGlobalOptimizedHTTPClient to return same instance")
	}
}

// Helper function
func isContextError(err error) bool {
	if err == nil {
		return false
	}
	
	errStr := err.Error()
	return errStr == "context deadline exceeded" || 
	       errStr == "context canceled" ||
	       errStr == "net/http: request canceled" ||
	       errStr == "net/http: request canceled while waiting for connection"
}