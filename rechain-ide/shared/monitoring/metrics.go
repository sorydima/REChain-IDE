package monitoring

import (
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics collects application metrics
type Metrics struct {
	// HTTP metrics
	httpRequestsTotal    *prometheus.CounterVec
	httpRequestDuration  *prometheus.HistogramVec
	httpRequestSize      *prometheus.HistogramVec
	httpResponseSize     *prometheus.HistogramVec
	
	// Business metrics
	tasksProcessedTotal  *prometheus.CounterVec
	taskDuration         *prometheus.HistogramVec
	taskQueueSize        prometheus.Gauge
	taskQueueDuration    *prometheus.HistogramVec
	
	// Error metrics
	errorsTotal          *prometheus.CounterVec
	retriesTotal         *prometheus.CounterVec
	
	// System metrics
	memoryUsage          prometheus.Gauge
	cpuUsage             prometheus.Gauge
	goroutinesCount      prometheus.Gauge
	
	// Database metrics
	dbQueriesTotal       *prometheus.CounterVec
	dbQueryDuration      *prometheus.HistogramVec
	dbConnections        prometheus.Gauge
	
	// Cache metrics
	cacheHitsTotal       *prometheus.CounterVec
	cacheMissesTotal     *prometheus.CounterVec
	cacheSize            prometheus.Gauge
	
	// AI/ML metrics
	aiRequestsTotal      *prometheus.CounterVec
	aiRequestDuration    *prometheus.HistogramVec
	aiTokensUsed         *prometheus.CounterVec
	aiCostUSD            *prometheus.CounterVec
}

// NewMetrics creates a new metrics collector
func NewMetrics(namespace, subsystem string) *Metrics {
	constLabels := prometheus.Labels{
		"service": "rechain-ide",
		"version": "1.0.0",
	}
	
	factory := promauto.With(prometheus.Registerer(prometheus.DefaultRegisterer))
	
	return &Metrics{
		// HTTP metrics
		httpRequestsTotal: factory.NewCounterVec(
			prometheus.CounterOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "http_requests_total",
				Help:        "Total number of HTTP requests",
				ConstLabels: constLabels,
			},
			[]string{"method", "path", "status", "handler"},
		),
		
		httpRequestDuration: factory.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "http_request_duration_seconds",
				Help:        "HTTP request duration in seconds",
				Buckets:     prometheus.DefBuckets,
				ConstLabels: constLabels,
			},
			[]string{"method", "path", "status", "handler"},
		),
		
		httpRequestSize: factory.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "http_request_size_bytes",
				Help:        "HTTP request size in bytes",
				Buckets:     prometheus.ExponentialBuckets(100, 10, 8),
				ConstLabels: constLabels,
			},
			[]string{"method", "path", "handler"},
		),
		
		httpResponseSize: factory.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "http_response_size_bytes",
				Help:        "HTTP response size in bytes",
				Buckets:     prometheus.ExponentialBuckets(100, 10, 8),
				ConstLabels: constLabels,
			},
			[]string{"method", "path", "status", "handler"},
		),
		
		// Business metrics
		tasksProcessedTotal: factory.NewCounterVec(
			prometheus.CounterOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "tasks_processed_total",
				Help:        "Total number of tasks processed",
				ConstLabels: constLabels,
			},
			[]string{"type", "status", "model"},
		),
		
		taskDuration: factory.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "task_duration_seconds",
				Help:        "Task processing duration in seconds",
				Buckets:     prometheus.DefBuckets,
				ConstLabels: constLabels,
			},
			[]string{"type", "status", "model"},
		),
		
		taskQueueSize: factory.NewGauge(
			prometheus.GaugeOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "task_queue_size",
				Help:        "Current size of task queue",
				ConstLabels: constLabels,
			},
		),
		
		taskQueueDuration: factory.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "task_queue_duration_seconds",
				Help:        "Time tasks spend in queue",
				Buckets:     prometheus.DefBuckets,
				ConstLabels: constLabels,
			},
			[]string{"type", "priority"},
		),
		
		// Error metrics
		errorsTotal: factory.NewCounterVec(
			prometheus.CounterOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "errors_total",
				Help:        "Total number of errors",
				ConstLabels: constLabels,
			},
			[]string{"type", "component", "severity"},
		),
		
		retriesTotal: factory.NewCounterVec(
			prometheus.CounterOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "retries_total",
				Help:        "Total number of retries",
				ConstLabels: constLabels,
			},
			[]string{"component", "operation"},
		),
		
		// System metrics
		memoryUsage: factory.NewGauge(
			prometheus.GaugeOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "memory_usage_bytes",
				Help:        "Current memory usage in bytes",
				ConstLabels: constLabels,
			},
		),
		
		cpuUsage: factory.NewGauge(
			prometheus.GaugeOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "cpu_usage_percent",
				Help:        "Current CPU usage percentage",
				ConstLabels: constLabels,
			},
		),
		
		goroutinesCount: factory.NewGauge(
			prometheus.GaugeOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "goroutines_count",
				Help:        "Current number of goroutines",
				ConstLabels: constLabels,
			},
		),
		
		// Database metrics
		dbQueriesTotal: factory.NewCounterVec(
			prometheus.CounterOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "db_queries_total",
				Help:        "Total number of database queries",
				ConstLabels: constLabels,
			},
			[]string{"operation", "table", "status"},
		),
		
		dbQueryDuration: factory.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "db_query_duration_seconds",
				Help:        "Database query duration in seconds",
				Buckets:     prometheus.DefBuckets,
				ConstLabels: constLabels,
			},
			[]string{"operation", "table"},
		),
		
		dbConnections: factory.NewGauge(
			prometheus.GaugeOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "db_connections",
				Help:        "Current number of database connections",
				ConstLabels: constLabels,
			},
		),
		
		// Cache metrics
		cacheHitsTotal: factory.NewCounterVec(
			prometheus.CounterOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "cache_hits_total",
				Help:        "Total number of cache hits",
				ConstLabels: constLabels,
			},
			[]string{"cache", "key_pattern"},
		),
		
		cacheMissesTotal: factory.NewCounterVec(
			prometheus.CounterOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "cache_misses_total",
				Help:        "Total number of cache misses",
				ConstLabels: constLabels,
			},
			[]string{"cache", "key_pattern"},
		),
		
		cacheSize: factory.NewGauge(
			prometheus.GaugeOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "cache_size",
				Help:        "Current cache size",
				ConstLabels: constLabels,
			},
		),
		
		// AI/ML metrics
		aiRequestsTotal: factory.NewCounterVec(
			prometheus.CounterOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "ai_requests_total",
				Help:        "Total number of AI requests",
				ConstLabels: constLabels,
			},
			[]string{"model", "provider", "status"},
		),
		
		aiRequestDuration: factory.NewHistogramVec(
			prometheus.HistogramOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "ai_request_duration_seconds",
				Help:        "AI request duration in seconds",
				Buckets:     prometheus.DefBuckets,
				ConstLabels: constLabels,
			},
			[]string{"model", "provider"},
		),
		
		aiTokensUsed: factory.NewCounterVec(
			prometheus.CounterOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "ai_tokens_used",
				Help:        "Total number of AI tokens used",
				ConstLabels: constLabels,
			},
			[]string{"model", "provider", "token_type"},
		),
		
		aiCostUSD: factory.NewCounterVec(
			prometheus.CounterOpts{
				Namespace:   namespace,
				Subsystem:   subsystem,
				Name:        "ai_cost_usd",
				Help:        "Total AI cost in USD",
				ConstLabels: constLabels,
			},
			[]string{"model", "provider"},
		),
	}
}

// HTTPMiddleware returns middleware for HTTP metrics
func (m *Metrics) HTTPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		
		// Create response writer wrapper to capture status code and size
		rw := &responseWriter{ResponseWriter: w, statusCode: http.StatusOK}
		
		// Process request
		next.ServeHTTP(rw, r)
		
		// Calculate duration
		duration := time.Since(start).Seconds()
		
		// Get request size
		requestSize := float64(r.ContentLength)
		if requestSize < 0 {
			requestSize = 0
		}
		
		// Get response size
		responseSize := float64(rw.size)
		
		// Record metrics
		status := strconv.Itoa(rw.statusCode)
		path := sanitizePath(r.URL.Path)
		
		m.httpRequestsTotal.WithLabelValues(r.Method, path, status, r.URL.Path).Inc()
		m.httpRequestDuration.WithLabelValues(r.Method, path, status, r.URL.Path).Observe(duration)
		m.httpRequestSize.WithLabelValues(r.Method, path, r.URL.Path).Observe(requestSize)
		m.httpResponseSize.WithLabelValues(r.Method, path, status, r.URL.Path).Observe(responseSize)
	})
}

// RecordTask records task processing metrics
func (m *Metrics) RecordTask(taskType, status, model string, duration time.Duration) {
	m.tasksProcessedTotal.WithLabelValues(taskType, status, model).Inc()
	m.taskDuration.WithLabelValues(taskType, status, model).Observe(duration.Seconds())
}

// RecordError records error metrics
func (m *Metrics) RecordError(errorType, component, severity string) {
	m.errorsTotal.WithLabelValues(errorType, component, severity).Inc()
}

// RecordRetry records retry metrics
func (m *Metrics) RecordRetry(component, operation string) {
	m.retriesTotal.WithLabelValues(component, operation).Inc()
}

// RecordAIRequest records AI request metrics
func (m *Metrics) RecordAIRequest(model, provider, status string, duration time.Duration, tokens int, cost float64) {
	m.aiRequestsTotal.WithLabelValues(model, provider, status).Inc()
	m.aiRequestDuration.WithLabelValues(model, provider).Observe(duration.Seconds())
	
	if tokens > 0 {
		m.aiTokensUsed.WithLabelValues(model, provider, "total").Add(float64(tokens))
	}
	
	if cost > 0 {
		m.aiCostUSD.WithLabelValues(model, provider).Add(cost)
	}
}

// RecordDBQuery records database query metrics
func (m *Metrics) RecordDBQuery(operation, table, status string, duration time.Duration) {
	m.dbQueriesTotal.WithLabelValues(operation, table, status).Inc()
	m.dbQueryDuration.WithLabelValues(operation, table).Observe(duration.Seconds())
}

// RecordCacheHit records cache hit metrics
func (m *Metrics) RecordCacheHit(cache, keyPattern string) {
	m.cacheHitsTotal.WithLabelValues(cache, keyPattern).Inc()
}

// RecordCacheMiss records cache miss metrics
func (m *Metrics) RecordCacheMiss(cache, keyPattern string) {
	m.cacheMissesTotal.WithLabelValues(cache, keyPattern).Inc()
}

// SetTaskQueueSize sets the current task queue size
func (m *Metrics) SetTaskQueueSize(size int) {
	m.taskQueueSize.Set(float64(size))
}

// SetTaskQueueDuration records task queue duration
func (m *Metrics) SetTaskQueueDuration(taskType, priority string, duration time.Duration) {
	m.taskQueueDuration.WithLabelValues(taskType, priority).Observe(duration.Seconds())
}

// SetSystemMetrics sets system metrics
func (m *Metrics) SetSystemMetrics(memoryBytes, cpuPercent float64, goroutines int) {
	m.memoryUsage.Set(memoryBytes)
	m.cpuUsage.Set(cpuPercent)
	m.goroutinesCount.Set(float64(goroutines))
}

// SetDBConnections sets database connections metric
func (m *Metrics) SetDBConnections(connections int) {
	m.dbConnections.Set(float64(connections))
}

// SetCacheSize sets cache size metric
func (m *Metrics) SetCacheSize(size int) {
	m.cacheSize.Set(float64(size))
}

// Handler returns the Prometheus metrics handler
func (m *Metrics) Handler() http.Handler {
	return promhttp.Handler()
}

// Helper types and functions

type responseWriter struct {
	http.ResponseWriter
	statusCode int
	size       int
}

func (rw *responseWriter) WriteHeader(statusCode int) {
	rw.statusCode = statusCode
	rw.ResponseWriter.WriteHeader(statusCode)
}

func (rw *responseWriter) Write(b []byte) (int, error) {
	size, err := rw.ResponseWriter.Write(b)
	rw.size += size
	return size, err
}

func sanitizePath(path string) string {
	// Replace path parameters with placeholders
	// This is a simple implementation - in production you might want more sophisticated logic
	parts := []string{}
	for _, part := range splitPath(path) {
		if len(part) > 0 {
			if part[0] == ':' || (len(part) > 0 && part[0] >= '0' && part[0] <= '9') {
				parts = append(parts, ":id")
			} else {
				parts = append(parts, part)
			}
		}
	}
	
	if len(parts) == 0 {
		return "/"
	}
	
	return "/" + joinPath(parts)
}

func splitPath(path string) []string {
	// Remove leading and trailing slashes
	if len(path) > 0 && path[0] == '/' {
		path = path[1:]
	}
	if len(path) > 0 && path[len(path)-1] == '/' {
		path = path[:len(path)-1]
	}
	
	if path == "" {
		return []string{}
	}
	
	return []string{path} // Simple implementation
}

func joinPath(parts []string) string {
	return stringJoin(parts, "/")
}

func stringJoin(elems []string, sep string) string {
	switch len(elems) {
	case 0:
		return ""
	case 1:
		return elems[0]
	}
	
	n := len(sep) * (len(elems) - 1)
	for i := 0; i < len(elems); i++ {
		n += len(elems[i])
	}
	
	var b []byte
	b = make([]byte, n)
	bp := copy(b, elems[0])
	for _, s := range elems[1:] {
		bp += copy(b[bp:], sep)
		bp += copy(b[bp:], s)
	}
	return string(b)
}

// Global metrics instance
var globalMetrics *Metrics

// InitGlobalMetrics initializes global metrics
func InitGlobalMetrics(namespace, subsystem string) {
	globalMetrics = NewMetrics(namespace, subsystem)
}

// GetGlobalMetrics returns the global metrics instance
func GetGlobalMetrics() *Metrics {
	if globalMetrics == nil {
		InitGlobalMetrics("rechain", "ide")
	}
	return globalMetrics
}

// HTTPMetricsMiddleware returns middleware using global metrics
func HTTPMetricsMiddleware(next http.Handler) http.Handler {
	return GetGlobalMetrics().HTTPMiddleware(next)
}

// MetricsHandler returns the global metrics handler
func MetricsHandler() http.Handler {
	return GetGlobalMetrics().Handler()
}