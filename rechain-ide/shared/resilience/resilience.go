package resilience

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"
)

// ErrCircuitOpen is returned when the circuit breaker is open
var ErrCircuitOpen = errors.New("circuit breaker is open")

// ErrMaxRetriesExceeded is returned when maximum retries are exceeded
var ErrMaxRetriesExceeded = errors.New("maximum retries exceeded")

// ErrTimeout is returned when an operation times out
var ErrTimeout = errors.New("operation timed out")

// RetryConfig holds configuration for retry behavior
type RetryConfig struct {
	MaxAttempts   int
	InitialDelay  time.Duration
	MaxDelay      time.Duration
	BackoffFactor float64
	Jitter        bool
	RetryableErrors []error // Specific errors to retry (nil means all errors)
}

// DefaultRetryConfig returns the default retry configuration
func DefaultRetryConfig() RetryConfig {
	return RetryConfig{
		MaxAttempts:   3,
		InitialDelay:  100 * time.Millisecond,
		MaxDelay:      5 * time.Second,
		BackoffFactor: 2.0,
		Jitter:        true,
		RetryableErrors: nil, // Retry all errors
	}
}

// Retry executes a function with retry logic
func Retry(ctx context.Context, config RetryConfig, fn func() error) error {
	var lastErr error
	
	for attempt := 0; attempt < config.MaxAttempts; attempt++ {
		// Execute the function
		err := fn()
		if err == nil {
			return nil
		}
		
		lastErr = err
		
		// Check if error is retryable
		if !isRetryableError(err, config.RetryableErrors) {
			return err
		}
		
		// Check if we should stop retrying
		if attempt == config.MaxAttempts-1 {
			break
		}
		
		// Calculate delay with exponential backoff
		delay := calculateDelay(config, attempt)
		
		// Wait for delay or context cancellation
		select {
		case <-time.After(delay):
			continue
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	
	return fmt.Errorf("%w: %v", ErrMaxRetriesExceeded, lastErr)
}

// RetryWithResult executes a function that returns a result with retry logic
func RetryWithResult[T any](ctx context.Context, config RetryConfig, fn func() (T, error)) (T, error) {
	var zero T
	var lastErr error
	
	for attempt := 0; attempt < config.MaxAttempts; attempt++ {
		// Execute the function
		result, err := fn()
		if err == nil {
			return result, nil
		}
		
		lastErr = err
		
		// Check if error is retryable
		if !isRetryableError(err, config.RetryableErrors) {
			return zero, err
		}
		
		// Check if we should stop retrying
		if attempt == config.MaxAttempts-1 {
			break
		}
		
		// Calculate delay with exponential backoff
		delay := calculateDelay(config, attempt)
		
		// Wait for delay or context cancellation
		select {
		case <-time.After(delay):
			continue
		case <-ctx.Done():
			return zero, ctx.Err()
		}
	}
	
	return zero, fmt.Errorf("%w: %v", ErrMaxRetriesExceeded, lastErr)
}

// CircuitBreakerState represents the state of a circuit breaker
type CircuitBreakerState int

const (
	StateClosed CircuitBreakerState = iota
	StateHalfOpen
	StateOpen
)

// CircuitBreakerConfig holds configuration for circuit breaker
type CircuitBreakerConfig struct {
	Name              string
	FailureThreshold  int           // Number of failures before opening
	SuccessThreshold  int           // Number of successes before closing
	Timeout           time.Duration // How long to stay open before half-open
	WindowDuration    time.Duration // Time window for counting failures
	HalfOpenMaxCalls  int           // Max concurrent calls in half-open state
}

// DefaultCircuitBreakerConfig returns the default circuit breaker configuration
func DefaultCircuitBreakerConfig(name string) CircuitBreakerConfig {
	return CircuitBreakerConfig{
		Name:              name,
		FailureThreshold:  5,
		SuccessThreshold:  3,
		Timeout:           30 * time.Second,
		WindowDuration:    60 * time.Second,
		HalfOpenMaxCalls:  1,
	}
}

// CircuitBreaker implements the circuit breaker pattern
type CircuitBreaker struct {
	config CircuitBreakerConfig
	mu     sync.RWMutex
	
	state          CircuitBreakerState
	failureCount   int
	successCount   int
	lastFailure    time.Time
	lastStateChange time.Time
	halfOpenCalls  int
}

// NewCircuitBreaker creates a new circuit breaker
func NewCircuitBreaker(config CircuitBreakerConfig) *CircuitBreaker {
	return &CircuitBreaker{
		config:         config,
		state:          StateClosed,
		lastStateChange: time.Now(),
	}
}

// Execute runs a function through the circuit breaker
func (cb *CircuitBreaker) Execute(ctx context.Context, fn func() error) error {
	// Check if we can make the call
	if !cb.allowRequest() {
		return ErrCircuitOpen
	}
	
	// Execute the function
	err := fn()
	
	// Record the result
	cb.recordResult(err)
	
	return err
}

// ExecuteWithResult runs a function that returns a result through the circuit breaker
func (cb *CircuitBreaker) ExecuteWithResult(ctx context.Context, fn func() (interface{}, error)) (interface{}, error) {
	// Check if we can make the call
	if !cb.allowRequest() {
		return nil, ErrCircuitOpen
	}
	
	// Execute the function
	result, err := fn()
	
	// Record the result
	cb.recordResult(err)
	
	return result, err
}

// State returns the current state of the circuit breaker
func (cb *CircuitBreaker) State() CircuitBreakerState {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state
}

// Reset resets the circuit breaker to closed state
func (cb *CircuitBreaker) Reset() {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	
	cb.state = StateClosed
	cb.failureCount = 0
	cb.successCount = 0
	cb.halfOpenCalls = 0
	cb.lastStateChange = time.Now()
}

// allowRequest checks if a request is allowed based on current state
func (cb *CircuitBreaker) allowRequest() bool {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	
	now := time.Now()
	
	// Check if we need to transition from open to half-open
	if cb.state == StateOpen && now.Sub(cb.lastStateChange) >= cb.config.Timeout {
		cb.state = StateHalfOpen
		cb.lastStateChange = now
		cb.halfOpenCalls = 0
	}
	
	// Check if request is allowed
	switch cb.state {
	case StateClosed:
		return true
	case StateHalfOpen:
		if cb.halfOpenCalls < cb.config.HalfOpenMaxCalls {
			cb.halfOpenCalls++
			return true
		}
		return false
	case StateOpen:
		return false
	default:
		return true
	}
}

// recordResult records the result of an operation
func (cb *CircuitBreaker) recordResult(err error) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	
	now := time.Now()
	
	// Reset failure count if window has expired
	if cb.state == StateClosed && now.Sub(cb.lastFailure) > cb.config.WindowDuration {
		cb.failureCount = 0
	}
	
	if err != nil {
		cb.failureCount++
		cb.lastFailure = now
		cb.successCount = 0
		
		// Check if we need to open the circuit
		if cb.state == StateClosed && cb.failureCount >= cb.config.FailureThreshold {
			cb.state = StateOpen
			cb.lastStateChange = now
		} else if cb.state == StateHalfOpen {
			// Half-open call failed, go back to open
			cb.state = StateOpen
			cb.lastStateChange = now
			cb.halfOpenCalls = 0
		}
	} else {
		cb.successCount++
		cb.failureCount = 0
		
		// Check if we need to close the circuit
		if cb.state == StateHalfOpen && cb.successCount >= cb.config.SuccessThreshold {
			cb.state = StateClosed
			cb.lastStateChange = now
			cb.halfOpenCalls = 0
		}
	}
}

// TimeoutConfig holds configuration for timeout behavior
type TimeoutConfig struct {
	Timeout time.Duration
}

// DefaultTimeoutConfig returns the default timeout configuration
func DefaultTimeoutConfig() TimeoutConfig {
	return TimeoutConfig{
		Timeout: 30 * time.Second,
	}
}

// WithTimeout executes a function with a timeout
func WithTimeout(ctx context.Context, config TimeoutConfig, fn func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, config.Timeout)
	defer cancel()
	
	// Create a channel to receive the result
	resultChan := make(chan error, 1)
	
	// Execute the function in a goroutine
	go func() {
		resultChan <- fn(ctx)
	}()
	
	// Wait for result or timeout
	select {
	case err := <-resultChan:
		return err
	case <-ctx.Done():
		return ErrTimeout
	}
}

// WithTimeoutAndResult executes a function that returns a result with a timeout
func WithTimeoutAndResult[T any](ctx context.Context, config TimeoutConfig, fn func(context.Context) (T, error)) (T, error) {
	var zero T
	
	ctx, cancel := context.WithTimeout(ctx, config.Timeout)
	defer cancel()
	
	// Create a channel to receive the result
	resultChan := make(chan struct {
		result T
		err    error
	}, 1)
	
	// Execute the function in a goroutine
	go func() {
		result, err := fn(ctx)
		resultChan <- struct {
			result T
			err    error
		}{result, err}
	}()
	
	// Wait for result or timeout
	select {
	case res := <-resultChan:
		return res.result, res.err
	case <-ctx.Done():
		return zero, ErrTimeout
	}
}

// BulkheadConfig holds configuration for bulkhead pattern
type BulkheadConfig struct {
	MaxConcurrentCalls int
	MaxWaitDuration    time.Duration
}

// DefaultBulkheadConfig returns the default bulkhead configuration
func DefaultBulkheadConfig() BulkheadConfig {
	return BulkheadConfig{
		MaxConcurrentCalls: 10,
		MaxWaitDuration:    5 * time.Second,
	}
}

// Bulkhead implements the bulkhead pattern
type Bulkhead struct {
	config BulkheadConfig
	sem    chan struct{}
}

// NewBulkhead creates a new bulkhead
func NewBulkhead(config BulkheadConfig) *Bulkhead {
	return &Bulkhead{
		config: config,
		sem:    make(chan struct{}, config.MaxConcurrentCalls),
	}
}

// Execute runs a function through the bulkhead
func (b *Bulkhead) Execute(ctx context.Context, fn func() error) error {
	// Try to acquire semaphore with timeout
	select {
	case b.sem <- struct{}{}:
		// Acquired semaphore
		defer func() { <-b.sem }()
		return fn()
	case <-time.After(b.config.MaxWaitDuration):
		return errors.New("bulkhead timeout: max concurrent calls exceeded")
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ExecuteWithResult runs a function that returns a result through the bulkhead
func (b *Bulkhead) ExecuteWithResult(ctx context.Context, fn func() (interface{}, error)) (interface{}, error) {
	// Try to acquire semaphore with timeout
	select {
	case b.sem <- struct{}{}:
		// Acquired semaphore
		defer func() { <-b.sem }()
		return fn()
	case <-time.After(b.config.MaxWaitDuration):
		return nil, errors.New("bulkhead timeout: max concurrent calls exceeded")
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Helper functions

func calculateDelay(config RetryConfig, attempt int) time.Duration {
	// Calculate exponential backoff
	delay := float64(config.InitialDelay) * math.Pow(config.BackoffFactor, float64(attempt))
	
	// Apply maximum delay
	if delay > float64(config.MaxDelay) {
		delay = float64(config.MaxDelay)
	}
	
	// Apply jitter if enabled
	if config.Jitter {
		// Simple jitter: ±10%
		jitter := 0.1 * delay
		delay = delay - jitter + (2 * jitter * float64(time.Now().UnixNano()%1000) / 1000)
	}
	
	return time.Duration(delay)
}

func isRetryableError(err error, retryableErrors []error) bool {
	if len(retryableErrors) == 0 {
		// Retry all errors if no specific errors are specified
		return true
	}
	
	for _, retryableErr := range retryableErrors {
		if errors.Is(err, retryableErr) {
			return true
		}
	}
	
	return false
}

// Composite resilience patterns

// ResilientExecutor combines multiple resilience patterns
type ResilientExecutor struct {
	retryConfig      RetryConfig
	circuitBreaker   *CircuitBreaker
	timeoutConfig    TimeoutConfig
	bulkhead         *Bulkhead
}

// NewResilientExecutor creates a new resilient executor
func NewResilientExecutor(
	retryConfig RetryConfig,
	circuitBreaker *CircuitBreaker,
	timeoutConfig TimeoutConfig,
	bulkhead *Bulkhead,
) *ResilientExecutor {
	return &ResilientExecutor{
		retryConfig:    retryConfig,
		circuitBreaker: circuitBreaker,
		timeoutConfig:  timeoutConfig,
		bulkhead:       bulkhead,
	}
}

// Execute executes a function with all resilience patterns
func (e *ResilientExecutor) Execute(ctx context.Context, fn func(context.Context) error) error {
	// Use bulkhead if configured
	if e.bulkhead != nil {
		return e.bulkhead.Execute(ctx, func() error {
			// Use circuit breaker if configured
			if e.circuitBreaker != nil {
				return e.circuitBreaker.Execute(ctx, func() error {
					// Use timeout if configured
					if e.timeoutConfig.Timeout > 0 {
						return WithTimeout(ctx, e.timeoutConfig, fn)
					}
					// Use retry if configured
					if e.retryConfig.MaxAttempts > 1 {
						return Retry(ctx, e.retryConfig, func() error {
							return fn(ctx)
						})
					}
					return fn(ctx)
				})
			}
			
			// No circuit breaker
			if e.timeoutConfig.Timeout > 0 {
				return WithTimeout(ctx, e.timeoutConfig, fn)
			}
			if e.retryConfig.MaxAttempts > 1 {
				return Retry(ctx, e.retryConfig, func() error {
					return fn(ctx)
				})
			}
			return fn(ctx)
		})
	}
	
	// No bulkhead
	if e.circuitBreaker != nil {
		return e.circuitBreaker.Execute(ctx, func() error {
			if e.timeoutConfig.Timeout > 0 {
				return WithTimeout(ctx, e.timeoutConfig, fn)
			}
			if e.retryConfig.MaxAttempts > 1 {
				return Retry(ctx, e.retryConfig, func() error {
					return fn(ctx)
				})
			}
			return fn(ctx)
		})
	}
	
	// No circuit breaker or bulkhead
	if e.timeoutConfig.Timeout > 0 {
		return WithTimeout(ctx, e.timeoutConfig, fn)
	}
	if e.retryConfig.MaxAttempts > 1 {
		return Retry(ctx, e.retryConfig, func() error {
			return fn(ctx)
		})
	}
	return fn(ctx)
}

// ExecuteWithResult executes a function that returns a result with all resilience patterns
func (e *ResilientExecutor) ExecuteWithResult(ctx context.Context, fn func(context.Context) (interface{}, error)) (interface{}, error) {
	// Use bulkhead if configured
	if e.bulkhead != nil {
		return e.bulkhead.ExecuteWithResult(ctx, func() (interface{}, error) {
			// Use circuit breaker if configured
			if e.circuitBreaker != nil {
				return e.circuitBreaker.ExecuteWithResult(ctx, func() (interface{}, error) {
					// Use timeout if configured
					if e.timeoutConfig.Timeout > 0 {
						return WithTimeoutAndResult(ctx, e.timeoutConfig, fn)
					}
					// Use retry if configured
					if e.retryConfig.MaxAttempts > 1 {
						return RetryWithResult(ctx, e.retryConfig, func() (interface{}, error) {
							return fn(ctx)
						})
					}
					return fn(ctx)
				})
			}
			
			// No circuit breaker
			if e.timeoutConfig.Timeout > 0 {
				return WithTimeoutAndResult(ctx, e.timeoutConfig, fn)
			}
			if e.retryConfig.MaxAttempts > 1 {
				return RetryWithResult(ctx, e.retryConfig, func() (interface{}, error) {
					return fn(ctx)
				})
			}
			return fn(ctx)
		})
	}
	
	// No bulkhead
	if e.circuitBreaker != nil {
		return e.circuitBreaker.ExecuteWithResult(ctx, func() (interface{}, error) {
			if e.timeoutConfig.Timeout > 0 {
				return WithTimeoutAndResult(ctx, e.timeoutConfig, fn)
			}
			if e.retryConfig.MaxAttempts > 1 {
				return RetryWithResult(ctx, e.retryConfig, func() (interface{}, error) {
					return fn(ctx)
				})
			}
			return fn(ctx)
		})
	}
	
	// No circuit breaker or bulkhead
	if e.timeoutConfig.Timeout > 0 {
		return WithTimeoutAndResult(ctx, e.timeoutConfig, fn)
	}
	if e.retryConfig.MaxAttempts > 1 {
		return RetryWithResult(ctx, e.retryConfig, func() (interface{}, error) {
			return fn(ctx)
		})
	}
	return fn(ctx)
}