package network

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"rechain-ide/shared/logging"
)

// MetricsInterface defines the metrics methods used by the HTTP client
type MetricsInterface interface {
	RecordError(errorType, component, severity string)
}

// OptimizedHTTPClient provides optimized HTTP client with connection pooling, compression, and circuit breaking
type OptimizedHTTPClient struct {
	client         *http.Client
	config         HTTPClientConfig
	logger         logging.Logger
	metrics        MetricsInterface
	circuitBreaker *CircuitBreaker
	requestPool    *sync.Pool
	compression    bool
}

// HTTPClientConfig holds configuration for the optimized HTTP client
type HTTPClientConfig struct {
	MaxIdleConns        int           `json:"max_idle_conns"`
	MaxIdleConnsPerHost int           `json:"max_idle_conns_per_host"`
	IdleConnTimeout     time.Duration `json:"idle_conn_timeout"`
	Timeout             time.Duration `json:"timeout"`
	TLSHandshakeTimeout time.Duration `json:"tls_handshake_timeout"`
	DisableCompression  bool          `json:"disable_compression"`
	DisableKeepAlives   bool          `json:"disable_keep_alives"`
	MaxRetries          int           `json:"max_retries"`
	RetryDelay          time.Duration `json:"retry_delay"`
	CircuitBreaker      CircuitBreakerConfig `json:"circuit_breaker"`
}

// CircuitBreakerConfig holds circuit breaker configuration
type CircuitBreakerConfig struct {
	FailureThreshold int           `json:"failure_threshold"`
	SuccessThreshold int           `json:"success_threshold"`
	Timeout          time.Duration `json:"timeout"`
	HalfOpenMaxRequests int        `json:"half_open_max_requests"`
}

// CircuitBreaker implements the circuit breaker pattern
type CircuitBreaker struct {
	failureThreshold int
	successThreshold int
	timeout          time.Duration
	halfOpenMaxRequests int
	
	failures        int
	successes       int
	state           CircuitBreakerState
	lastFailure     time.Time
	mu              sync.RWMutex
	halfOpenRequests int
}

// CircuitBreakerState represents the state of a circuit breaker
type CircuitBreakerState string

const (
	CircuitBreakerClosed   CircuitBreakerState = "closed"
	CircuitBreakerOpen     CircuitBreakerState = "open"
	CircuitBreakerHalfOpen CircuitBreakerState = "half_open"
)

// RequestOptions holds options for HTTP requests
type RequestOptions struct {
	Context      context.Context
	Headers      map[string]string
	Timeout      time.Duration
	Retry        bool
	Compress     bool
	CircuitBreakerKey string
}

// BatchRequest represents a batch of HTTP requests
type BatchRequest struct {
	Requests []BatchRequestItem
	Parallel bool
}

// BatchRequestItem represents a single request in a batch
type BatchRequestItem struct {
	Method  string
	URL     string
	Headers map[string]string
	Body    []byte
}

// BatchResponse represents responses from a batch request
type BatchResponse struct {
	Responses []BatchResponseItem
	Errors    []error
}

// BatchResponseItem represents a single response in a batch
type BatchResponseItem struct {
	Index    int
	Response *http.Response
	Error    error
	Duration time.Duration
}

// DefaultHTTPClientConfig returns default HTTP client configuration
func DefaultHTTPClientConfig() HTTPClientConfig {
	return HTTPClientConfig{
		MaxIdleConns:        100,
		MaxIdleConnsPerHost: 10,
		IdleConnTimeout:     90 * time.Second,
		Timeout:             30 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
		DisableCompression:  false,
		DisableKeepAlives:   false,
		MaxRetries:          3,
		RetryDelay:          100 * time.Millisecond,
		CircuitBreaker: CircuitBreakerConfig{
			FailureThreshold: 5,
			SuccessThreshold: 3,
			Timeout:          30 * time.Second,
			HalfOpenMaxRequests: 2,
		},
	}
}

// NewOptimizedHTTPClient creates a new optimized HTTP client
func NewOptimizedHTTPClient(config HTTPClientConfig, logger logging.Logger, metrics MetricsInterface) *OptimizedHTTPClient {
	// Create transport with connection pooling
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:        config.MaxIdleConns,
		MaxIdleConnsPerHost: config.MaxIdleConnsPerHost,
		IdleConnTimeout:     config.IdleConnTimeout,
		TLSHandshakeTimeout: config.TLSHandshakeTimeout,
		DisableCompression:  config.DisableCompression,
		DisableKeepAlives:   config.DisableKeepAlives,
		ForceAttemptHTTP2:   true, // Enable HTTP/2
	}
	
	// Create HTTP client
	client := &http.Client{
		Transport: transport,
		Timeout:   config.Timeout,
	}
	
	// Create circuit breaker
	circuitBreaker := NewCircuitBreaker(config.CircuitBreaker)
	
	// Create request pool
	requestPool := &sync.Pool{
		New: func() interface{} {
			return &http.Request{}
		},
	}
	
	return &OptimizedHTTPClient{
		client:         client,
		config:         config,
		logger:         logger,
		metrics:        metrics,
		circuitBreaker: circuitBreaker,
		requestPool:    requestPool,
		compression:    !config.DisableCompression,
	}
}

// NewCircuitBreaker creates a new circuit breaker
func NewCircuitBreaker(config CircuitBreakerConfig) *CircuitBreaker {
	return &CircuitBreaker{
		failureThreshold: config.FailureThreshold,
		successThreshold: config.SuccessThreshold,
		timeout:          config.Timeout,
		halfOpenMaxRequests: config.HalfOpenMaxRequests,
		state:           CircuitBreakerClosed,
	}
}

// Do performs an HTTP request with optimizations
func (c *OptimizedHTTPClient) Do(req *http.Request, opts ...RequestOptions) (*http.Response, error) {
	var opt RequestOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	
	// Set default context if not provided
	if opt.Context == nil {
		opt.Context = context.Background()
	}
	
	// Apply circuit breaker if key is provided
	if opt.CircuitBreakerKey != "" {
		if !c.circuitBreaker.Allow(opt.CircuitBreakerKey) {
			if c.metrics != nil {
				c.metrics.RecordError("http_client", "circuit_breaker", "open")
			}
			return nil, errors.New("circuit breaker is open")
		}
	}
	
	// Clone request with context
	req = req.WithContext(opt.Context)
	
	// Apply timeout if specified
	if opt.Timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel := context.WithTimeout(req.Context(), opt.Timeout)
		req = req.WithContext(ctx)
		defer cancel()
	}
	
	// Add headers
	for key, value := range opt.Headers {
		req.Header.Set(key, value)
	}
	
	// Add compression if enabled
	if c.compression && opt.Compress && req.Body != nil && req.Header.Get("Content-Encoding") == "" {
		compressedBody, err := compressRequestBody(req.Body)
		if err != nil {
			c.logger.Warn("Failed to compress request body",
				logging.String("error", err.Error()),
			)
		} else {
			req.Body = compressedBody
			req.Header.Set("Content-Encoding", "gzip")
			req.ContentLength = -1 // Let transport calculate
		}
	}
	
	// Record metrics
	startTime := time.Now()
	
	// Execute request with retries
	var resp *http.Response
	var err error
	
	for attempt := 0; attempt <= c.config.MaxRetries; attempt++ {
		if attempt > 0 {
			// Exponential backoff
			delay := c.config.RetryDelay * time.Duration(1<<uint(attempt-1))
			c.logger.Debug("Retrying HTTP request",
				logging.Int("attempt", attempt),
				logging.Duration("delay", delay),
				logging.String("url", req.URL.String()),
			)
			
			select {
			case <-time.After(delay):
			case <-req.Context().Done():
				return nil, req.Context().Err()
			}
		}
		
		resp, err = c.client.Do(req)
		
		// Update circuit breaker
		if opt.CircuitBreakerKey != "" {
			if err != nil || resp.StatusCode >= 500 {
				c.circuitBreaker.RecordFailure(opt.CircuitBreakerKey)
			} else {
				c.circuitBreaker.RecordSuccess(opt.CircuitBreakerKey)
			}
		}
		
		// Check if we should retry
		if err == nil && resp.StatusCode < 500 {
			break
		}
		
		// Don't retry on context cancellation
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			break
		}
		
		// Don't retry non-retryable errors
		if !isRetryableError(err) && (resp == nil || !isRetryableStatusCode(resp.StatusCode)) {
			break
		}
		
		// Log retry
		if attempt < c.config.MaxRetries {
			statusCode := 0
			if resp != nil {
				statusCode = resp.StatusCode
			}
			
			errorMsg := ""
			if err != nil {
				errorMsg = err.Error()
			} else if resp != nil {
				errorMsg = http.StatusText(statusCode)
			}
			
			c.logger.Warn("HTTP request failed, will retry",
				logging.Int("attempt", attempt),
				logging.Int("max_retries", c.config.MaxRetries),
				logging.Int("status_code", statusCode),
				logging.String("error", errorMsg),
				logging.String("url", req.URL.String()),
			)
		}
		
		// Close response body on retry
		if resp != nil {
			resp.Body.Close()
		}
	}
	
	// Record metrics
	duration := time.Since(startTime)
	c.recordMetrics(req, resp, err, duration)
	
	return resp, err
}

// Get performs a GET request
func (c *OptimizedHTTPClient) Get(url string, opts ...RequestOptions) (*http.Response, error) {
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	
	return c.Do(req, opts...)
}

// Post performs a POST request with JSON body
func (c *OptimizedHTTPClient) Post(url string, body interface{}, opts ...RequestOptions) (*http.Response, error) {
	var bodyReader io.Reader
	
	if body != nil {
		bodyBytes, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(bodyBytes)
	}
	
	req, err := http.NewRequest("POST", url, bodyReader)
	if err != nil {
		return nil, err
	}
	
	req.Header.Set("Content-Type", "application/json")
	
	return c.Do(req, opts...)
}

// ExecuteBatch executes a batch of HTTP requests
func (c *OptimizedHTTPClient) ExecuteBatch(batch BatchRequest) BatchResponse {
	result := BatchResponse{
		Responses: make([]BatchResponseItem, len(batch.Requests)),
		Errors:    make([]error, 0),
	}
	
	if batch.Parallel {
		// Execute requests in parallel
		var wg sync.WaitGroup
		var mu sync.Mutex
		
		for i, item := range batch.Requests {
			wg.Add(1)
			
			go func(index int, item BatchRequestItem) {
				defer wg.Done()
				
				startTime := time.Now()
				resp, err := c.executeSingleRequest(item)
				duration := time.Since(startTime)
				
				mu.Lock()
				result.Responses[index] = BatchResponseItem{
					Index:    index,
					Response: resp,
					Error:    err,
					Duration: duration,
				}
				if err != nil {
					result.Errors = append(result.Errors, err)
				}
				mu.Unlock()
			}(i, item)
		}
		
		wg.Wait()
	} else {
		// Execute requests sequentially
		for i, item := range batch.Requests {
			startTime := time.Now()
			resp, err := c.executeSingleRequest(item)
			duration := time.Since(startTime)
			
			result.Responses[i] = BatchResponseItem{
				Index:    i,
				Response: resp,
				Error:    err,
				Duration: duration,
			}
			
			if err != nil {
				result.Errors = append(result.Errors, err)
			}
		}
	}
	
	return result
}

// SetTLSConfig sets TLS configuration for the client
func (c *OptimizedHTTPClient) SetTLSConfig(tlsConfig *tls.Config) {
	if transport, ok := c.client.Transport.(*http.Transport); ok {
		transport.TLSClientConfig = tlsConfig
	}
}

// Close closes the HTTP client and releases resources
func (c *OptimizedHTTPClient) Close() {
	if transport, ok := c.client.Transport.(*http.Transport); ok {
		transport.CloseIdleConnections()
	}
}

// Private methods

func (c *OptimizedHTTPClient) executeSingleRequest(item BatchRequestItem) (*http.Response, error) {
	req, err := http.NewRequest(item.Method, item.URL, bytes.NewReader(item.Body))
	if err != nil {
		return nil, err
	}
	
	for key, value := range item.Headers {
		req.Header.Set(key, value)
	}
	
	return c.Do(req)
}

func (c *OptimizedHTTPClient) recordMetrics(req *http.Request, resp *http.Response, err error, duration time.Duration) {
	if c.metrics == nil {
		return
	}
	
	// Record request status
	status := "success"
	if err != nil {
		status = "error"
		// Record error metrics
		c.metrics.RecordError("http_client", req.Method, "request_failed")
	} else if resp != nil && resp.StatusCode >= 400 {
		status = "error"
		// Record HTTP error
		c.metrics.RecordError("http_client", req.Method, "http_error")
	}
	
	// Log request metrics for debugging
	c.logger.Debug("HTTP request completed",
		logging.String("method", req.Method),
		logging.String("host", req.URL.Host),
		logging.String("status", status),
		logging.Duration("duration", duration),
		logging.Int64("response_size", func() int64 {
			if resp != nil && resp.ContentLength > 0 {
				return resp.ContentLength
			}
			return 0
		}()),
	)
}

// Circuit breaker methods

func (cb *CircuitBreaker) Allow(key string) bool {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	
	switch cb.state {
	case CircuitBreakerClosed:
		return true
	case CircuitBreakerOpen:
		// Check if timeout has passed
		if time.Since(cb.lastFailure) > cb.timeout {
			cb.state = CircuitBreakerHalfOpen
			cb.halfOpenRequests = 0
			return true
		}
		return false
	case CircuitBreakerHalfOpen:
		if cb.halfOpenRequests < cb.halfOpenMaxRequests {
			cb.halfOpenRequests++
			return true
		}
		return false
	default:
		return true
	}
}

func (cb *CircuitBreaker) RecordFailure(key string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	
	switch cb.state {
	case CircuitBreakerClosed:
		cb.failures++
		if cb.failures >= cb.failureThreshold {
			cb.state = CircuitBreakerOpen
			cb.lastFailure = time.Now()
			cb.successes = 0
		}
	case CircuitBreakerHalfOpen:
		cb.state = CircuitBreakerOpen
		cb.lastFailure = time.Now()
		cb.halfOpenRequests = 0
		cb.successes = 0
	}
}

func (cb *CircuitBreaker) RecordSuccess(key string) {
	cb.mu.Lock()
	defer cb.mu.Unlock()
	
	switch cb.state {
	case CircuitBreakerClosed:
		cb.failures = 0
	case CircuitBreakerHalfOpen:
		cb.successes++
		if cb.successes >= cb.successThreshold {
			cb.state = CircuitBreakerClosed
			cb.failures = 0
			cb.successes = 0
			cb.halfOpenRequests = 0
		}
	}
}

func (cb *CircuitBreaker) State() CircuitBreakerState {
	cb.mu.RLock()
	defer cb.mu.RUnlock()
	return cb.state
}

// Helper functions

func compressRequestBody(body io.ReadCloser) (io.ReadCloser, error) {
	// Read original body
	bodyBytes, err := io.ReadAll(body)
	if err != nil {
		body.Close()
		return nil, err
	}
	body.Close()
	
	// Compress
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(bodyBytes); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	
	// Create new reader
	return io.NopCloser(&buf), nil
}

func isRetryableError(err error) bool {
	if err == nil {
		return false
	}
	
	// Check for network errors
	if _, ok := err.(net.Error); ok {
		return true
	}
	
	// Check for temporary errors
	if strings.Contains(err.Error(), "connection refused") ||
	   strings.Contains(err.Error(), "connection reset") ||
	   strings.Contains(err.Error(), "timeout") ||
	   strings.Contains(err.Error(), "temporary") {
		return true
	}
	
	return false
}

func isRetryableStatusCode(statusCode int) bool {
	// Retry on server errors and 429 (Too Many Requests)
	return statusCode == 429 || statusCode >= 500
}

// Global optimized HTTP client (singleton)
var (
	globalOptimizedClient *OptimizedHTTPClient
	globalClientOnce      sync.Once
	globalClientMu        sync.RWMutex
)

// GetGlobalOptimizedHTTPClient returns a global optimized HTTP client
func GetGlobalOptimizedHTTPClient(logger logging.Logger, metrics MetricsInterface) *OptimizedHTTPClient {
	globalClientOnce.Do(func() {
		config := DefaultHTTPClientConfig()
		globalOptimizedClient = NewOptimizedHTTPClient(config, logger, metrics)
	})
	
	globalClientMu.RLock()
	defer globalClientMu.RUnlock()
	return globalOptimizedClient
}

// SetGlobalOptimizedHTTPClient sets the global optimized HTTP client
func SetGlobalOptimizedHTTPClient(client *OptimizedHTTPClient) {
	globalClientMu.Lock()
	defer globalClientMu.Unlock()
	globalOptimizedClient = client
}