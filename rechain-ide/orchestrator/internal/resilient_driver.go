package internal

import (
	"context"
	"errors"
	"fmt"
	"time"

	"rechain-ide/shared/resilience"
)

// Driver interface for resilient wrapper
type Driver interface {
	ID() string
	Run(ctx context.Context, spec interface{}) (interface{}, error)
}

// ResilientDriverConfig holds configuration for resilient driver wrapper
type ResilientDriverConfig struct {
	// Retry configuration
	MaxAttempts     int           // Maximum number of retry attempts
	InitialDelay    time.Duration // Initial delay between retries
	MaxDelay        time.Duration // Maximum delay between retries
	BackoffFactor   float64       // Exponential backoff factor
	RetryableErrors []string      // Error messages to retry (if empty, retry all)

	// Circuit breaker configuration
	FailureThreshold  int           // Number of failures before opening circuit
	SuccessThreshold  int           // Number of successes before closing circuit
	CircuitTimeout    time.Duration // How long to stay open before half-open

	// Timeout configuration
	RequestTimeout time.Duration // Timeout for individual requests

	// Bulkhead configuration
	MaxConcurrentCalls int // Maximum concurrent calls
	MaxWaitDuration    time.Duration
}

// DefaultResilientDriverConfig returns the default resilient driver configuration
func DefaultResilientDriverConfig() ResilientDriverConfig {
	return ResilientDriverConfig{
		// Retry settings
		MaxAttempts:     3,
		InitialDelay:    100 * time.Millisecond,
		MaxDelay:        3 * time.Second,
		BackoffFactor:   2.0,
		RetryableErrors: []string{}, // Retry all errors by default

		// Circuit breaker settings
		FailureThreshold: 5,
		SuccessThreshold: 3,
		CircuitTimeout:   30 * time.Second,

		// Timeout settings
		RequestTimeout: 10 * time.Second,

		// Bulkhead settings
		MaxConcurrentCalls: 10,
		MaxWaitDuration:    5 * time.Second,
	}
}

// ResilientDriver wraps a driver with resilience patterns
type ResilientDriver struct {
	driver      Driver
	config      ResilientDriverConfig
	circuit     *resilience.CircuitBreaker
	bulkhead    *resilience.Bulkhead
	metrics     *DriverMetrics
	driverName  string
}

// DriverMetrics tracks metrics for resilient driver operations
type DriverMetrics struct {
	TotalCalls      int64
	SuccessfulCalls int64
	FailedCalls     int64
	Retries         int64
	CircuitBreaks   int64
	Timeouts        int64
	AverageLatency  float64
	latencySamples  []float64
}

// NewResilientDriver creates a new resilient driver wrapper
func NewResilientDriver(driver Driver, config ResilientDriverConfig, driverName string) *ResilientDriver {
	cbConfig := resilience.DefaultCircuitBreakerConfig(driverName)
	cbConfig.FailureThreshold = config.FailureThreshold
	cbConfig.SuccessThreshold = config.SuccessThreshold
	cbConfig.Timeout = config.CircuitTimeout

	bulkheadConfig := resilience.DefaultBulkheadConfig()
	bulkheadConfig.MaxConcurrentCalls = config.MaxConcurrentCalls
	bulkheadConfig.MaxWaitDuration = config.MaxWaitDuration

	return &ResilientDriver{
		driver:  driver,
		config:  config,
		circuit: resilience.NewCircuitBreaker(cbConfig),
		bulkhead: resilience.NewBulkhead(bulkheadConfig),
		metrics: &DriverMetrics{
			latencySamples: make([]float64, 0, 100),
		},
		driverName: driverName,
	}
}

// ID returns the driver ID
func (d *ResilientDriver) ID() string {
	return d.driver.ID()
}

// Run executes the driver with resilience patterns applied
func (d *ResilientDriver) Run(ctx context.Context, spec interface{}) (interface{}, error) {
	startTime := time.Now()
	d.metrics.TotalCalls++

	// Create resilient executor with all patterns
	executor := resilience.NewResilientExecutor(
		d.createRetryConfig(),
		d.circuit,
		resilience.TimeoutConfig{Timeout: d.config.RequestTimeout},
		d.bulkhead,
	)

	var result interface{}
	var err error

	// Execute with resilience patterns
	execResult, execErr := executor.ExecuteWithResult(ctx, func(ctx context.Context) (interface{}, error) {
		// Create context with timeout
		timeoutCtx, cancel := context.WithTimeout(ctx, d.config.RequestTimeout)
		defer cancel()

		// Execute the underlying driver
		return d.driver.Run(timeoutCtx, spec)
	})

	if execErr != nil {
		err = execErr
	} else {
		result = execResult
	}

	// Record metrics
	latency := time.Since(startTime).Seconds() * 1000 // Convert to milliseconds
	d.recordMetrics(err, latency)

	// Handle specific error types
	if err != nil {
		if errors.Is(err, resilience.ErrCircuitOpen) {
			d.metrics.CircuitBreaks++
			return nil, fmt.Errorf("circuit breaker open for driver %s: %w", d.driverName, err)
		}
		if errors.Is(err, resilience.ErrTimeout) {
			d.metrics.Timeouts++
			return nil, fmt.Errorf("timeout for driver %s: %w", d.driverName, err)
		}
		return nil, fmt.Errorf("driver %s failed: %w", d.driverName, err)
	}

	return result, nil
}

// createRetryConfig creates retry configuration from driver config
func (d *ResilientDriver) createRetryConfig() resilience.RetryConfig {
	retryableErrors := make([]error, 0, len(d.config.RetryableErrors))
	for _, errMsg := range d.config.RetryableErrors {
		retryableErrors = append(retryableErrors, errors.New(errMsg))
	}

	return resilience.RetryConfig{
		MaxAttempts:     d.config.MaxAttempts,
		InitialDelay:    d.config.InitialDelay,
		MaxDelay:        d.config.MaxDelay,
		BackoffFactor:   d.config.BackoffFactor,
		Jitter:          true, // Always use jitter to prevent thundering herd
		RetryableErrors: retryableErrors,
	}
}

// recordMetrics records operation metrics
func (d *ResilientDriver) recordMetrics(err error, latencyMs float64) {
	if err != nil {
		d.metrics.FailedCalls++
	} else {
		d.metrics.SuccessfulCalls++
	}

	// Update average latency with simple moving average
	d.metrics.latencySamples = append(d.metrics.latencySamples, latencyMs)
	if len(d.metrics.latencySamples) > 100 {
		d.metrics.latencySamples = d.metrics.latencySamples[1:]
	}

	sum := 0.0
	for _, sample := range d.metrics.latencySamples {
		sum += sample
	}
	d.metrics.AverageLatency = sum / float64(len(d.metrics.latencySamples))
}

// GetMetrics returns current driver metrics
func (d *ResilientDriver) GetMetrics() DriverMetrics {
	return *d.metrics
}

// GetCircuitState returns the current circuit breaker state
func (d *ResilientDriver) GetCircuitState() string {
	state := d.circuit.State()
	switch state {
	case resilience.StateClosed:
		return "closed"
	case resilience.StateHalfOpen:
		return "half-open"
	case resilience.StateOpen:
		return "open"
	default:
		return "unknown"
	}
}

// ResetCircuit resets the circuit breaker to closed state
func (d *ResilientDriver) ResetCircuit() {
	d.circuit.Reset()
}

// IsHealthy returns true if the driver is healthy (circuit closed or half-open)
func (d *ResilientDriver) IsHealthy() bool {
	state := d.circuit.State()
	return state == resilience.StateClosed || state == resilience.StateHalfOpen
}

// Helper functions for error checking

// IsRetryableError checks if an error is retryable based on config
func IsRetryableError(err error, retryableErrors []string) bool {
	if len(retryableErrors) == 0 {
		return true // Retry all errors if none specified
	}

	errMsg := err.Error()
	for _, retryable := range retryableErrors {
		if containsSubstring(errMsg, retryable) {
			return true
		}
	}
	return false
}

// containsSubstring checks if a string contains a substring
func containsSubstring(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && findSubstring(s, substr))
}

// findSubstring is a helper to find substring
func findSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
