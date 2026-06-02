package monitoring

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"rechain-ide/shared/logging"
)

// TelemetryConfig holds telemetry configuration
type TelemetryConfig struct {
	Enabled           bool          `json:"enabled"`
	ExportInterval    time.Duration `json:"export_interval"`
	MetricsEndpoint   string        `json:"metrics_endpoint"`
	TracesEndpoint    string        `json:"traces_endpoint"`
	LogsEndpoint      string        `json:"logs_endpoint"`
	ServiceName       string        `json:"service_name"`
	ServiceVersion    string        `json:"service_version"`
	ServiceInstanceID string        `json:"service_instance_id"`
	Environment       string        `json:"environment"`
	SamplingRate      float64       `json:"sampling_rate"`
}

// DefaultTelemetryConfig returns the default telemetry configuration
func DefaultTelemetryConfig() TelemetryConfig {
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "unknown"
	}

	return TelemetryConfig{
		Enabled:           true,
		ExportInterval:    30 * time.Second,
		MetricsEndpoint:   "",
		TracesEndpoint:    "",
		LogsEndpoint:      "",
		ServiceName:       "rechain-ide",
		ServiceVersion:    "1.0.0",
		ServiceInstanceID: hostname,
		Environment:       "development",
		SamplingRate:      1.0,
	}
}

// TelemetrySpan represents a distributed tracing span
type TelemetrySpan struct {
	TraceID      string                 `json:"trace_id"`
	SpanID       string                 `json:"span_id"`
	ParentSpanID string                 `json:"parent_span_id,omitempty"`
	Name         string                 `json:"name"`
	Service      string                 `json:"service"`
	StartTime    time.Time              `json:"start_time"`
	EndTime      time.Time              `json:"end_time,omitempty"`
	Duration     time.Duration          `json:"duration,omitempty"`
	Attributes   map[string]interface{} `json:"attributes,omitempty"`
	Events       []SpanEvent            `json:"events,omitempty"`
	Status       SpanStatus             `json:"status"`
}

// SpanEvent represents an event within a span
type SpanEvent struct {
	Name       string                 `json:"name"`
	Timestamp  time.Time              `json:"timestamp"`
	Attributes map[string]interface{} `json:"attributes,omitempty"`
}

// SpanStatus represents the status of a span
type SpanStatus struct {
	Code    StatusCode `json:"code"`
	Message string     `json:"message,omitempty"`
}

// StatusCode represents span status codes
type StatusCode int

const (
	StatusCodeUnset StatusCode = 0
	StatusCodeOK    StatusCode = 1
	StatusCodeError StatusCode = 2
)

// TelemetryExporter defines the interface for telemetry exporters
type TelemetryExporter interface {
	ExportMetrics(ctx context.Context, metrics []MetricData) error
	ExportSpans(ctx context.Context, spans []TelemetrySpan) error
	ExportLogs(ctx context.Context, logs []LogData) error
	Shutdown(ctx context.Context) error
}

// MetricData represents telemetry metric data
type MetricData struct {
	Name        string                 `json:"name"`
	Value       float64                `json:"value"`
	Timestamp   time.Time              `json:"timestamp"`
	Labels      map[string]string      `json:"labels,omitempty"`
	Type        MetricType             `json:"type"`
	Attributes  map[string]interface{} `json:"attributes,omitempty"`
	Description string                 `json:"description,omitempty"`
	Unit        string                 `json:"unit,omitempty"`
}

// MetricType represents the type of metric
type MetricType string

const (
	MetricTypeCounter   MetricType = "counter"
	MetricTypeGauge     MetricType = "gauge"
	MetricTypeHistogram MetricType = "histogram"
	MetricTypeSummary   MetricType = "summary"
)

// LogData represents telemetry log data
type LogData struct {
	Timestamp   time.Time              `json:"timestamp"`
	Message     string                 `json:"message"`
	Severity    string                 `json:"severity"`
	Attributes  map[string]interface{} `json:"attributes,omitempty"`
	Resource    map[string]interface{} `json:"resource,omitempty"`
	TraceID     string                 `json:"trace_id,omitempty"`
	SpanID      string                 `json:"span_id,omitempty"`
}

// TelemetryCollector collects and exports telemetry data
type TelemetryCollector struct {
	config    TelemetryConfig
	logger    logging.Logger
	exporter  TelemetryExporter
	metrics   *Metrics
	spans     []TelemetrySpan
	logs      []LogData
	mu        sync.RWMutex
	stopChan  chan struct{}
	wg        sync.WaitGroup
	registry  *prometheus.Registry
}

// NewTelemetryCollector creates a new telemetry collector
func NewTelemetryCollector(config TelemetryConfig, logger logging.Logger, metrics *Metrics, exporter TelemetryExporter) (*TelemetryCollector, error) {
	if !config.Enabled {
		return &TelemetryCollector{
			config: config,
			logger: logger,
		}, nil
	}

	collector := &TelemetryCollector{
		config:   config,
		logger:   logger,
		exporter: exporter,
		metrics:  metrics,
		spans:    make([]TelemetrySpan, 0),
		logs:     make([]LogData, 0),
		stopChan: make(chan struct{}),
		registry: prometheus.NewRegistry(),
	}

	// Start background export goroutine
	collector.wg.Add(1)
	go collector.exportLoop()

	logger.Info("Telemetry collector initialized",
		logging.String("service_name", config.ServiceName),
		logging.String("service_version", config.ServiceVersion),
		logging.String("environment", config.Environment),
	)

	return collector, nil
}

// StartSpan starts a new telemetry span
func (tc *TelemetryCollector) StartSpan(ctx context.Context, name string, attributes map[string]interface{}) (context.Context, *TelemetrySpan) {
	if !tc.config.Enabled || tc.config.SamplingRate <= 0 {
		return ctx, nil
	}

	// Generate trace and span IDs
	traceID := generateID()
	spanID := generateID()

	span := &TelemetrySpan{
		TraceID:    traceID,
		SpanID:     spanID,
		Name:       name,
		Service:    tc.config.ServiceName,
		StartTime:  time.Now(),
		Attributes: attributes,
		Status: SpanStatus{
			Code: StatusCodeUnset,
		},
	}

	// Add parent span ID from context if available
	if parentSpan := SpanFromContext(ctx); parentSpan != nil {
		span.ParentSpanID = parentSpan.SpanID
		span.TraceID = parentSpan.TraceID
	}

	// Store span
	tc.mu.Lock()
	tc.spans = append(tc.spans, *span)
	tc.mu.Unlock()

	// Create new context with span
	ctx = context.WithValue(ctx, spanContextKey{}, span)

	return ctx, span
}

// EndSpan ends a telemetry span
func (tc *TelemetryCollector) EndSpan(span *TelemetrySpan, status StatusCode, message string) {
	if span == nil {
		return
	}

	span.EndTime = time.Now()
	span.Duration = span.EndTime.Sub(span.StartTime)
	span.Status.Code = status
	span.Status.Message = message

	// Update span in storage
	tc.mu.Lock()
	for i, s := range tc.spans {
		if s.SpanID == span.SpanID {
			tc.spans[i] = *span
			break
		}
	}
	tc.mu.Unlock()
}

// RecordMetric records a custom metric
func (tc *TelemetryCollector) RecordMetric(metric MetricData) {
	if !tc.config.Enabled {
		return
	}

	metric.Timestamp = time.Now()

	// Also record to Prometheus if metrics instance is available
	if tc.metrics != nil {
		tc.recordToPrometheus(metric)
	}
}

// RecordLog records a structured log
func (tc *TelemetryCollector) RecordLog(log LogData) {
	if !tc.config.Enabled {
		return
	}

	log.Timestamp = time.Now()

	tc.mu.Lock()
	tc.logs = append(tc.logs, log)
	tc.mu.Unlock()
}

// ExportLoop runs the background export loop
func (tc *TelemetryCollector) exportLoop() {
	defer tc.wg.Done()

	if tc.exporter == nil {
		return
	}

	ticker := time.NewTicker(tc.config.ExportInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			tc.exportData()
		case <-tc.stopChan:
			// Final export before shutdown
			tc.exportData()
			return
		}
	}
}

// ExportData exports collected telemetry data
func (tc *TelemetryCollector) exportData() {
	if tc.exporter == nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Export spans
	tc.mu.Lock()
	spans := make([]TelemetrySpan, len(tc.spans))
	copy(spans, tc.spans)
	tc.spans = tc.spans[:0]

	logs := make([]LogData, len(tc.logs))
	copy(logs, tc.logs)
	tc.logs = tc.logs[:0]
	tc.mu.Unlock()

	// Export metrics from Prometheus
	metrics := tc.collectPrometheusMetrics()

	// Export data
	if len(spans) > 0 {
		if err := tc.exporter.ExportSpans(ctx, spans); err != nil {
			tc.logger.Error("Failed to export spans",
				logging.ErrorField(err),
				logging.Int("span_count", len(spans)),
			)
		}
	}

	if len(metrics) > 0 {
		if err := tc.exporter.ExportMetrics(ctx, metrics); err != nil {
			tc.logger.Error("Failed to export metrics",
				logging.ErrorField(err),
				logging.Int("metric_count", len(metrics)),
			)
		}
	}

	if len(logs) > 0 {
		if err := tc.exporter.ExportLogs(ctx, logs); err != nil {
			tc.logger.Error("Failed to export logs",
				logging.ErrorField(err),
				logging.Int("log_count", len(logs)),
			)
		}
	}
}

// CollectPrometheusMetrics collects metrics from Prometheus registry
func (tc *TelemetryCollector) collectPrometheusMetrics() []MetricData {
	if tc.metrics == nil {
		return nil
	}

	// This is a simplified implementation
	// In production, you would collect all metrics from the registry
	return []MetricData{}
}

// RecordToPrometheus records a metric to Prometheus
func (tc *TelemetryCollector) recordToPrometheus(metric MetricData) {
	// This is a simplified implementation
	// In production, you would create appropriate Prometheus metrics
}

// Shutdown shuts down the telemetry collector
func (tc *TelemetryCollector) Shutdown(ctx context.Context) error {
	if !tc.config.Enabled {
		return nil
	}

	close(tc.stopChan)
	tc.wg.Wait()

	if tc.exporter != nil {
		return tc.exporter.Shutdown(ctx)
	}

	return nil
}

// HTTPMiddleware returns HTTP middleware for telemetry
func (tc *TelemetryCollector) HTTPMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !tc.config.Enabled {
			next.ServeHTTP(w, r)
			return
		}

		// Start span for HTTP request
		ctx, span := tc.StartSpan(r.Context(), "http.request", map[string]interface{}{
			"http.method":     r.Method,
			"http.url":        r.URL.Path,
			"http.user_agent": r.UserAgent(),
			"http.host":       r.Host,
		})

		// Create response wrapper
		rw := &responseWrapper{
			ResponseWriter: w,
			statusCode:     200,
		}

		// Process request
		next.ServeHTTP(rw, r.WithContext(ctx))

		// End span
		status := StatusCodeOK
		if rw.statusCode >= 400 {
			status = StatusCodeError
		}

		tc.EndSpan(span, status, fmt.Sprintf("HTTP %d", rw.statusCode))

		// Record HTTP metric
		tc.RecordMetric(MetricData{
			Name:      "http.request",
			Value:     1,
			Type:      MetricTypeCounter,
			Labels:    map[string]string{"method": r.Method, "path": r.URL.Path, "status": fmt.Sprintf("%d", rw.statusCode)},
			Timestamp: time.Now(),
		})
	})
}

// ResponseWrapper wraps HTTP response writer
type responseWrapper struct {
	http.ResponseWriter
	statusCode int
}

func (rw *responseWrapper) WriteHeader(statusCode int) {
	rw.statusCode = statusCode
	rw.ResponseWriter.WriteHeader(statusCode)
}

// ConsoleExporter exports telemetry data to console (for debugging)
type ConsoleExporter struct {
	logger logging.Logger
}

// NewConsoleExporter creates a new console exporter
func NewConsoleExporter(logger logging.Logger) *ConsoleExporter {
	return &ConsoleExporter{
		logger: logger,
	}
}

// ExportMetrics exports metrics to console
func (ce *ConsoleExporter) ExportMetrics(ctx context.Context, metrics []MetricData) error {
	for _, metric := range metrics {
		data, _ := json.Marshal(metric)
		ce.logger.Debug("Telemetry metric",
			logging.String("metric", string(data)),
		)
	}
	return nil
}

// ExportSpans exports spans to console
func (ce *ConsoleExporter) ExportSpans(ctx context.Context, spans []TelemetrySpan) error {
	for _, span := range spans {
		data, _ := json.Marshal(span)
		ce.logger.Debug("Telemetry span",
			logging.String("span", string(data)),
		)
	}
	return nil
}

// ExportLogs exports logs to console
func (ce *ConsoleExporter) ExportLogs(ctx context.Context, logs []LogData) error {
	for _, log := range logs {
		data, _ := json.Marshal(log)
		ce.logger.Debug("Telemetry log",
			logging.String("log", string(data)),
		)
	}
	return nil
}

// Shutdown shuts down the console exporter
func (ce *ConsoleExporter) Shutdown(ctx context.Context) error {
	return nil
}

// Helper functions

type spanContextKey struct{}

// SpanFromContext retrieves a span from context
func SpanFromContext(ctx context.Context) *TelemetrySpan {
	if span, ok := ctx.Value(spanContextKey{}).(*TelemetrySpan); ok {
		return span
	}
	return nil
}

// GenerateID generates a random ID for traces and spans
func generateID() string {
	// Simplified implementation - use proper UUID in production
	return fmt.Sprintf("%x", time.Now().UnixNano())
}

// SystemMetricsCollector collects system metrics
type SystemMetricsCollector struct {
	telemetry *TelemetryCollector
	stopChan  chan struct{}
	wg        sync.WaitGroup
}

// NewSystemMetricsCollector creates a new system metrics collector
func NewSystemMetricsCollector(telemetry *TelemetryCollector) *SystemMetricsCollector {
	return &SystemMetricsCollector{
		telemetry: telemetry,
		stopChan:  make(chan struct{}),
	}
}

// Start starts collecting system metrics
func (smc *SystemMetricsCollector) Start() {
	smc.wg.Add(1)
	go smc.collectLoop()
}

// CollectLoop collects system metrics periodically
func (smc *SystemMetricsCollector) collectLoop() {
	defer smc.wg.Done()

	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			smc.collectMetrics()
		case <-smc.stopChan:
			return
		}
	}
}

// CollectMetrics collects current system metrics
func (smc *SystemMetricsCollector) collectMetrics() {
	// Collect memory stats
	var m runtime.MemStats
	runtime.ReadMemStats(&m)

	// Collect goroutine count
	goroutines := runtime.NumGoroutine()

	// Record metrics
	smc.telemetry.RecordMetric(MetricData{
		Name:      "system.memory.alloc",
		Value:     float64(m.Alloc),
		Type:      MetricTypeGauge,
		Unit:      "bytes",
		Timestamp: time.Now(),
	})

	smc.telemetry.RecordMetric(MetricData{
		Name:      "system.memory.total_alloc",
		Value:     float64(m.TotalAlloc),
		Type:      MetricTypeCounter,
		Unit:      "bytes",
		Timestamp: time.Now(),
	})

	smc.telemetry.RecordMetric(MetricData{
		Name:      "system.memory.sys",
		Value:     float64(m.Sys),
		Type:      MetricTypeGauge,
		Unit:      "bytes",
		Timestamp: time.Now(),
	})

	smc.telemetry.RecordMetric(MetricData{
		Name:      "system.goroutines",
		Value:     float64(goroutines),
		Type:      MetricTypeGauge,
		Timestamp: time.Now(),
	})
}

// Stop stops collecting system metrics
func (smc *SystemMetricsCollector) Stop() {
	close(smc.stopChan)
	smc.wg.Wait()
}