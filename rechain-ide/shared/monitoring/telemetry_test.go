package monitoring

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"rechain-ide/shared/logging"
)

func TestTelemetryCollector(t *testing.T) {
	// Create a test logger
	logger := logging.NewConsoleLogger()

	// Create telemetry config
	config := TelemetryConfig{
		Enabled:           true,
		ExportInterval:    100 * time.Millisecond,
		ServiceName:       "test-service",
		ServiceVersion:    "1.0.0",
		ServiceInstanceID: "test-instance",
		Environment:       "test",
		SamplingRate:      1.0,
	}

	// Create console exporter
	exporter := NewConsoleExporter(logger)

	// Create metrics
	metrics := NewMetrics("test", "telemetry")

	// Create telemetry collector
	collector, err := NewTelemetryCollector(config, logger, metrics, exporter)
	if err != nil {
		t.Fatalf("Failed to create telemetry collector: %v", err)
	}
	defer collector.Shutdown(context.Background())

	// Test span creation
	ctx, span := collector.StartSpan(context.Background(), "test-operation", map[string]interface{}{
		"test.key": "test.value",
	})

	if span == nil {
		t.Error("Expected span to be created")
	}

	// Test span ending
	collector.EndSpan(span, StatusCodeOK, "operation completed")

	if span.EndTime.IsZero() {
		t.Error("Expected span to have end time")
	}

	if span.Duration <= 0 {
		t.Error("Expected span to have positive duration")
	}

	// Test metric recording
	collector.RecordMetric(MetricData{
		Name:      "test.metric",
		Value:     42.0,
		Type:      MetricTypeGauge,
		Timestamp: time.Now(),
		Labels:    map[string]string{"label": "value"},
	})

	// Test log recording
	collector.RecordLog(LogData{
		Timestamp: time.Now(),
		Message:   "Test log message",
		Severity:  "INFO",
		Attributes: map[string]interface{}{
			"test.key": "test.value",
		},
	})

	// Test HTTP middleware
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	wrappedHandler := collector.HTTPMiddleware(handler)

	req := httptest.NewRequest("GET", "/test", nil)
	rr := httptest.NewRecorder()

	wrappedHandler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("Expected status OK, got %d", rr.Code)
	}

	// Wait for export
	time.Sleep(150 * time.Millisecond)
}

func TestSystemMetricsCollector(t *testing.T) {
	// Create a test logger
	logger := logging.NewConsoleLogger()

	// Create telemetry config
	config := TelemetryConfig{
		Enabled:        true,
		ExportInterval: time.Hour, // Long interval to prevent exports during test
		ServiceName:    "test-service",
	}

	// Create console exporter
	exporter := NewConsoleExporter(logger)

	// Create metrics
	metrics := NewMetrics("test", "system")

	// Create telemetry collector
	collector, err := NewTelemetryCollector(config, logger, metrics, exporter)
	if err != nil {
		t.Fatalf("Failed to create telemetry collector: %v", err)
	}
	defer collector.Shutdown(context.Background())

	// Create system metrics collector
	systemCollector := NewSystemMetricsCollector(collector)
	systemCollector.Start()

	// Wait a bit for metrics collection
	time.Sleep(100 * time.Millisecond)

	// Stop collector
	systemCollector.Stop()
}

func TestTelemetryDisabled(t *testing.T) {
	// Create a test logger
	logger := logging.NewConsoleLogger()

	// Create telemetry config with disabled telemetry
	config := TelemetryConfig{
		Enabled: false,
	}

	// Create telemetry collector
	collector, err := NewTelemetryCollector(config, logger, nil, nil)
	if err != nil {
		t.Fatalf("Failed to create telemetry collector: %v", err)
	}

	// Test that operations don't panic when disabled
	ctx, span := collector.StartSpan(context.Background(), "test-operation", nil)
	if span != nil {
		t.Error("Expected no span when telemetry is disabled")
	}

	collector.EndSpan(span, StatusCodeOK, "test")

	collector.RecordMetric(MetricData{
		Name:  "test.metric",
		Value: 42.0,
		Type:  MetricTypeGauge,
	})

	collector.RecordLog(LogData{
		Message:  "Test log",
		Severity: "INFO",
	})

	// Shutdown should not panic
	err = collector.Shutdown(context.Background())
	if err != nil {
		t.Errorf("Shutdown failed: %v", err)
	}
}

func TestConsoleExporter(t *testing.T) {
	// Create a test logger
	logger := logging.NewConsoleLogger()

	// Create console exporter
	exporter := NewConsoleExporter(logger)

	// Test exporting metrics
	metrics := []MetricData{
		{
			Name:      "test.metric",
			Value:     42.0,
			Type:      MetricTypeGauge,
			Timestamp: time.Now(),
		},
	}

	err := exporter.ExportMetrics(context.Background(), metrics)
	if err != nil {
		t.Errorf("Failed to export metrics: %v", err)
	}

	// Test exporting spans
	spans := []TelemetrySpan{
		{
			TraceID:   "test-trace-id",
			SpanID:    "test-span-id",
			Name:      "test-span",
			Service:   "test-service",
			StartTime: time.Now(),
			EndTime:   time.Now().Add(100 * time.Millisecond),
			Duration:  100 * time.Millisecond,
			Status: SpanStatus{
				Code: StatusCodeOK,
			},
		},
	}

	err = exporter.ExportSpans(context.Background(), spans)
	if err != nil {
		t.Errorf("Failed to export spans: %v", err)
	}

	// Test exporting logs
	logs := []LogData{
		{
			Timestamp: time.Now(),
			Message:   "Test log message",
			Severity:  "INFO",
		},
	}

	err = exporter.ExportLogs(context.Background(), logs)
	if err != nil {
		t.Errorf("Failed to export logs: %v", err)
	}

	// Test shutdown
	err = exporter.Shutdown(context.Background())
	if err != nil {
		t.Errorf("Shutdown failed: %v", err)
	}
}