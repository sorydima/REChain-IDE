package internal

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"rechain-ide/shared/logging"
	"rechain-ide/shared/monitoring"
)

func TestMonitoringIntegration_MetricsMiddleware(t *testing.T) {
	// Create a test logger
	logger := logging.NewTestLogger(t)
	
	// Create metrics
	metrics := monitoring.NewMetrics("test", "orchestrator")
	alertManager := monitoring.NewAlertManager(metrics, logger)
	dashboardManager := monitoring.NewDashboardManager(metrics, logger)
	
	// Create monitoring integration
	mi := NewMonitoringIntegration(metrics, alertManager, dashboardManager, logger)
	
	// Create a test handler
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})
	
	// Wrap with metrics middleware
	wrappedHandler := mi.MetricsMiddleware(testHandler)
	
	// Create test request
	req := httptest.NewRequest("GET", "/test", nil)
	rr := httptest.NewRecorder()
	
	// Serve the request
	wrappedHandler.ServeHTTP(rr, req)
	
	// Check response
	if rr.Code != http.StatusOK {
		t.Errorf("Expected status OK, got %d", rr.Code)
	}
	
	if rr.Body.String() != "OK" {
		t.Errorf("Expected body 'OK', got %s", rr.Body.String())
	}
}

func TestTaskMetricsRecorder(t *testing.T) {
	// Create a test logger
	logger := logging.NewTestLogger(t)
	
	// Create metrics
	metrics := monitoring.NewMetrics("test", "orchestrator")
	
	// Create task metrics recorder
	tmr := NewTaskMetricsRecorder(metrics, logger)
	
	// Test recording task start
	tmr.RecordTaskStart("test_task", "high")
	
	// Test recording task completion
	tmr.RecordTaskCompletion("test_task", "high", "completed", 100*time.Millisecond)
	
	// Test recording AI request
	tmr.RecordAIRequest("test_model", "test_provider", 50*time.Millisecond, 100, 0.5)
	
	// Test recording cache hit/miss
	tmr.RecordCacheEvent("test_cache", "get", true)
	tmr.RecordCacheEvent("test_cache", "get", false)
}

func TestSystemMetricsCollector(t *testing.T) {
	// Create a test logger
	logger := logging.NewTestLogger(t)
	
	// Create metrics
	metrics := monitoring.NewMetrics("test", "orchestrator")
	
	// Create system metrics collector
	collector := NewSystemMetricsCollector(metrics, logger, 100*time.Millisecond)
	
	// Start collector
	go collector.Start()
	
	// Wait a bit for collection
	time.Sleep(150 * time.Millisecond)
	
	// Stop collector
	collector.Stop()
}

func TestAlertingIntegration(t *testing.T) {
	// Create a test logger
	logger := logging.NewTestLogger(t)
	
	// Create metrics
	metrics := monitoring.NewMetrics("test", "orchestrator")
	alertManager := monitoring.NewAlertManager(metrics, logger)
	
	// Create alerting integration
	ai := NewAlertingIntegration(alertManager, logger)
	
	// Test creating an alert
	alertID, err := ai.CreateAlert("test_alert", "Test alert", monitoring.SeverityWarning, 
		map[string]string{"service": "test"}, 
		map[string]string{"summary": "Test alert summary"})
	
	if err != nil {
		t.Errorf("Failed to create alert: %v", err)
	}
	
	if alertID == "" {
		t.Error("Expected non-empty alert ID")
	}
	
	// Test getting alerts
	alerts := ai.GetActiveAlerts()
	if len(alerts) != 1 {
		t.Errorf("Expected 1 alert, got %d", len(alerts))
	}
	
	// Test resolving alert
	err = ai.ResolveAlert(alertID, "Test resolution")
	if err != nil {
		t.Errorf("Failed to resolve alert: %v", err)
	}
}

func TestDashboardIntegration(t *testing.T) {
	// Create a test logger
	logger := logging.NewTestLogger(t)
	
	// Create metrics
	metrics := monitoring.NewMetrics("test", "orchestrator")
	dashboardManager := monitoring.NewDashboardManager(metrics, logger)
	
	// Create dashboard integration
	di := NewDashboardIntegration(dashboardManager, logger)
	
	// Test creating a dashboard
	dashboardID, err := di.CreateDashboard("test_dashboard", "Test Dashboard", "Test dashboard description")
	if err != nil {
		t.Errorf("Failed to create dashboard: %v", err)
	}
	
	if dashboardID == "" {
		t.Error("Expected non-empty dashboard ID")
	}
	
	// Test getting dashboard
	dashboard, err := di.GetDashboard(dashboardID)
	if err != nil {
		t.Errorf("Failed to get dashboard: %v", err)
	}
	
	if dashboard.Name != "test_dashboard" {
		t.Errorf("Expected dashboard name 'test_dashboard', got %s", dashboard.Name)
	}
	
	// Test listing dashboards
	dashboards := di.ListDashboards()
	if len(dashboards) != 1 {
		t.Errorf("Expected 1 dashboard, got %d", len(dashboards))
	}
}