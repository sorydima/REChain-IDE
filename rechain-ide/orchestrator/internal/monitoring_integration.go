package internal

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"rechain-ide/shared/logging"
	"rechain-ide/shared/monitoring"
)

// MonitoringIntegration provides integration with the monitoring system
type MonitoringIntegration struct {
	metrics     *monitoring.Metrics
	alertManager *monitoring.AlertManager
	dashboardManager *monitoring.DashboardManager
	logger      logging.Logger
}

// NewMonitoringIntegration creates a new monitoring integration
func NewMonitoringIntegration(metrics *monitoring.Metrics, alertManager *monitoring.AlertManager, dashboardManager *monitoring.DashboardManager, logger logging.Logger) *MonitoringIntegration {
	return &MonitoringIntegration{
		metrics:         metrics,
		alertManager:    alertManager,
		dashboardManager: dashboardManager,
		logger:          logger,
	}
}

// MetricsMiddleware returns middleware for collecting HTTP metrics
func (mi *MonitoringIntegration) MetricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()

		// Create response writer wrapper to capture status code and size
		rw := &responseWriterWrapper{
			ResponseWriter: w,
			statusCode:     http.StatusOK,
		}

		// Process request
		next.ServeHTTP(rw, r)

		// Calculate duration
		duration := time.Since(start).Seconds()

		// Sanitize path for metrics
		path := sanitizePathForMetrics(r.URL.Path)
		method := r.Method
		status := strconv.Itoa(rw.statusCode)

		// Record metrics
		mi.metrics.RecordHTTPRequest(method, path, status, "orchestrator", duration, float64(rw.size))

		mi.logger.Debug("HTTP request metrics recorded",
			logging.String("method", method),
			logging.String("path", path),
			logging.String("status", status),
			logging.Float64("duration_seconds", duration),
			logging.Int("size_bytes", rw.size),
		)
	})
}

// TaskMetricsRecorder records metrics for task processing
type TaskMetricsRecorder struct {
	metrics *monitoring.Metrics
	logger  logging.Logger
}

// NewTaskMetricsRecorder creates a new task metrics recorder
func NewTaskMetricsRecorder(metrics *monitoring.Metrics, logger logging.Logger) *TaskMetricsRecorder {
	return &TaskMetricsRecorder{
		metrics: metrics,
		logger:  logger,
	}
}

// RecordTaskStart records the start of a task
func (tmr *TaskMetricsRecorder) RecordTaskStart(taskType, priority string) {
	tmr.metrics.IncTasksProcessed(taskType, priority, "started")
	tmr.logger.Debug("Task start recorded",
		logging.String("task_type", taskType),
		logging.String("priority", priority),
	)
}

// RecordTaskCompletion records the completion of a task
func (tmr *TaskMetricsRecorder) RecordTaskCompletion(taskType, priority, status string, duration time.Duration) {
	tmr.metrics.IncTasksProcessed(taskType, priority, status)
	tmr.metrics.RecordTaskDuration(taskType, priority, duration)

	tmr.logger.Debug("Task completion recorded",
		logging.String("task_type", taskType),
		logging.String("priority", priority),
		logging.String("status", status),
		logging.Duration("duration", duration),
	)
}

// RecordModelUsage records AI model usage metrics
func (tmr *TaskMetricsRecorder) RecordModelUsage(modelID, provider string, tokensUsed int, costUSD float64, duration time.Duration) {
	tmr.metrics.IncAIRequests(modelID, provider, "success")
	tmr.metrics.RecordAIRequestDuration(modelID, provider, duration)
	tmr.metrics.RecordAITokensUsed(modelID, provider, tokensUsed)
	tmr.metrics.RecordAICostUSD(modelID, provider, costUSD)

	tmr.logger.Debug("Model usage recorded",
		logging.String("model_id", modelID),
		logging.String("provider", provider),
		logging.Int("tokens_used", tokensUsed),
		logging.Float64("cost_usd", costUSD),
		logging.Duration("duration", duration),
	)
}

// RecordModelError records AI model error metrics
func (tmr *TaskMetricsRecorder) RecordModelError(modelID, provider, errorType string) {
	tmr.metrics.IncAIRequests(modelID, provider, "error")
	tmr.metrics.IncErrors("ai_model", errorType)

	tmr.logger.Debug("Model error recorded",
		logging.String("model_id", modelID),
		logging.String("provider", provider),
		logging.String("error_type", errorType),
	)
}

// RecordCacheMetrics records cache metrics
func (tmr *TaskMetricsRecorder) RecordCacheMetrics(cacheType, operation string, hit bool) {
	if hit {
		tmr.metrics.RecordCacheHit(cacheType, operation)
	} else {
		tmr.metrics.RecordCacheMiss(cacheType, operation)
	}

	tmr.logger.Debug("Cache operation recorded",
		logging.String("cache_type", cacheType),
		logging.String("operation", operation),
		logging.Bool("hit", hit),
	)
}

// RecordQueueMetrics records queue metrics
func (tmr *TaskMetricsRecorder) RecordQueueMetrics(queueSize int, waitTime time.Duration) {
	tmr.metrics.SetTaskQueueSize(queueSize)
	tmr.metrics.SetTaskQueueDuration("default", "normal", waitTime)

	tmr.logger.Debug("Queue metrics recorded",
		logging.Int("queue_size", queueSize),
		logging.Duration("wait_time", waitTime),
	)
}

// SystemMetricsCollector collects system metrics
type SystemMetricsCollector struct {
	metrics *monitoring.Metrics
	logger  logging.Logger
}

// NewSystemMetricsCollector creates a new system metrics collector
func NewSystemMetricsCollector(metrics *monitoring.Metrics, logger logging.Logger) *SystemMetricsCollector {
	return &SystemMetricsCollector{
		metrics: metrics,
		logger:  logger,
	}
}

// CollectSystemMetrics collects current system metrics
func (smc *SystemMetricsCollector) CollectSystemMetrics() {
	// In a real implementation, this would collect actual system metrics
	// For now, we'll simulate with placeholder values
	
	// Simulate memory usage (500MB - 1GB)
	memoryBytes := 700 * 1024 * 1024 // 700MB
	
	// Simulate CPU usage (10% - 80%)
	cpuPercent := 45.0
	
	// Simulate goroutine count
	goroutines := 150

	smc.metrics.SetSystemMetrics(float64(memoryBytes), cpuPercent, goroutines)

	smc.logger.Debug("System metrics collected",
		logging.Float64("memory_bytes", float64(memoryBytes)),
		logging.Float64("cpu_percent", cpuPercent),
		logging.Int("goroutines", goroutines),
	)
}

// AlertingIntegration provides integration with the alerting system
type AlertingIntegration struct {
	alertManager *monitoring.AlertManager
	logger       logging.Logger
}

// NewAlertingIntegration creates a new alerting integration
func NewAlertingIntegration(alertManager *monitoring.AlertManager, logger logging.Logger) *AlertingIntegration {
	return &AlertingIntegration{
		alertManager: alertManager,
		logger:       logger,
	}
}

// CheckAndTriggerAlerts checks metrics and triggers alerts if needed
func (ai *AlertingIntegration) CheckAndTriggerAlerts() {
	// This would be called periodically to check alert rules
	// In a real implementation, this would run in a goroutine
	
	ai.logger.Debug("Alert checking triggered")
	
	// Get current alerts
	alerts := ai.alertManager.GetAlerts()
	if len(alerts) > 0 {
		ai.logger.Info("Active alerts",
			logging.Int("count", len(alerts)),
		)
		for _, alert := range alerts {
			ai.logger.Warn("Active alert",
				logging.String("alert_id", alert.ID),
				logging.String("name", alert.Name),
				logging.String("severity", string(alert.Severity)),
				logging.Float64("metric_value", alert.MetricValue),
				logging.Float64("threshold", alert.Threshold),
			)
		}
	}
}

// DashboardIntegration provides integration with the dashboard system
type DashboardIntegration struct {
	dashboardManager *monitoring.DashboardManager
	logger           logging.Logger
}

// NewDashboardIntegration creates a new dashboard integration
func NewDashboardIntegration(dashboardManager *monitoring.DashboardManager, logger logging.Logger) *DashboardIntegration {
	return &DashboardIntegration{
		dashboardManager: dashboardManager,
		logger:           logger,
	}
}

// GetDashboardHandler returns HTTP handler for dashboard API
func (di *DashboardIntegration) GetDashboardHandler() *monitoring.DashboardHandler {
	return monitoring.NewDashboardHandler(di.dashboardManager, di.logger)
}

// InitializeDefaultDashboards initializes default dashboards
func (di *DashboardIntegration) InitializeDefaultDashboards() error {
	dashboards := monitoring.DefaultDashboards()
	
	for _, dashboard := range dashboards {
		if err := di.dashboardManager.CreateDashboard(dashboard); err != nil {
			di.logger.Error("Failed to create dashboard",
				logging.String("dashboard_id", dashboard.ID),
				logging.ErrorField(err),
			)
			return err
		}
		
		di.logger.Info("Dashboard created",
			logging.String("dashboard_id", dashboard.ID),
			logging.String("dashboard_name", dashboard.Name),
		)
	}
	
	return nil
}

// responseWriterWrapper wraps http.ResponseWriter to capture status and size
type responseWriterWrapper struct {
	http.ResponseWriter
	statusCode int
	size       int
}

// WriteHeader captures the status code
func (rw *responseWriterWrapper) WriteHeader(statusCode int) {
	rw.statusCode = statusCode
	rw.ResponseWriter.WriteHeader(statusCode)
}

// Write captures the response size
func (rw *responseWriterWrapper) Write(b []byte) (int, error) {
	size, err := rw.ResponseWriter.Write(b)
	rw.size += size
	return size, err
}

// sanitizePathForMetrics sanitizes URL path for metrics collection
func sanitizePathForMetrics(path string) string {
	// Remove query parameters
	if idx := strings.Index(path, "?"); idx != -1 {
		path = path[:idx]
	}

	// Replace UUIDs and IDs with placeholders
	parts := strings.Split(path, "/")
	for i, part := range parts {
		// Check if part looks like an ID (UUID, numeric ID, etc.)
		if isIDLike(part) {
			parts[i] = ":id"
		}
	}

	return strings.Join(parts, "/")
}

// isIDLike checks if a string looks like an ID
func isIDLike(s string) bool {
	if len(s) == 0 {
		return false
	}

	// Check for UUID format
	if len(s) == 36 && strings.Contains(s, "-") {
		return true
	}

	// Check if it's all digits (numeric ID)
	allDigits := true
	for _, r := range s {
		if r < '0' || r > '9' {
			allDigits = false
			break
		}
	}
	if allDigits && len(s) > 3 {
		return true
	}

	// Check for common ID patterns
	if strings.HasPrefix(s, "task_") || strings.HasPrefix(s, "usr_") ||
		strings.HasPrefix(s, "model_") || strings.HasPrefix(s, "driver_") {
		return true
	}

	return false
}

// MonitoringConfig holds monitoring configuration
type MonitoringConfig struct {
	Enabled           bool
	MetricsPort       int
	MetricsPath       string
	AlertingEnabled   bool
	AlertCheckInterval time.Duration
	DashboardsEnabled bool
}

// DefaultMonitoringConfig returns default monitoring configuration
func DefaultMonitoringConfig() MonitoringConfig {
	return MonitoringConfig{
		Enabled:           true,
		MetricsPort:       9090,
		MetricsPath:       "/metrics",
		AlertingEnabled:   true,
		AlertCheckInterval: 30 * time.Second,
		DashboardsEnabled: true,
	}
}