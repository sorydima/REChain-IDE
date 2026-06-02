package health

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHealthRegistry(t *testing.T) {
	registry := NewHealthRegistry()

	// Test empty registry
	results := registry.CheckAll()
	if results["status"] != StatusHealthy {
		t.Errorf("Expected status healthy for empty registry, got %v", results["status"])
	}

	// Test with healthy check
	registry.Register(NewBasicHealthCheck("test", func() (HealthStatus, map[string]interface{}) {
		return StatusHealthy, map[string]interface{}{"value": 42}
	}))

	results = registry.CheckAll()
	if results["status"] != StatusHealthy {
		t.Errorf("Expected status healthy, got %v", results["status"])
	}

	// Test with unhealthy check
	registry.Register(NewBasicHealthCheck("failing", func() (HealthStatus, map[string]interface{}) {
		return StatusUnhealthy, map[string]interface{}{"error": "connection failed"}
	}))

	results = registry.CheckAll()
	if results["status"] != StatusUnhealthy {
		t.Errorf("Expected status unhealthy, got %v", results["status"])
	}

	// Test with degraded check
	registry2 := NewHealthRegistry()
	registry2.Register(NewBasicHealthCheck("degraded", func() (HealthStatus, map[string]interface{}) {
		return StatusDegraded, map[string]interface{}{"warning": "high latency"}
	}))

	results = registry2.CheckAll()
	if results["status"] != StatusDegraded {
		t.Errorf("Expected status degraded, got %v", results["status"])
	}
}

func TestHealthHandler(t *testing.T) {
	registry := NewHealthRegistry()
	registry.Register(NewBasicHealthCheck("test", func() (HealthStatus, map[string]interface{}) {
		return StatusHealthy, map[string]interface{}{"ok": true}
	}))

	handler := registry.Handler()

	req := httptest.NewRequest("GET", "/health", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("Expected status code 200, got %d", rr.Code)
	}

	if rr.Header().Get("Content-Type") != "application/json" {
		t.Errorf("Expected Content-Type application/json, got %s", rr.Header().Get("Content-Type"))
	}
}

func TestSimpleHandler(t *testing.T) {
	handler := SimpleHandler()

	req := httptest.NewRequest("GET", "/health", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("Expected status code 200, got %d", rr.Code)
	}
}

func TestReadyHandler(t *testing.T) {
	// Test ready state
	ready := true
	handler := ReadyHandler(func() bool { return ready })

	req := httptest.NewRequest("GET", "/ready", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("Expected status code 200 when ready, got %d", rr.Code)
	}

	// Test not ready state
	ready = false
	req = httptest.NewRequest("GET", "/ready", nil)
	rr = httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusServiceUnavailable {
		t.Errorf("Expected status code 503 when not ready, got %d", rr.Code)
	}
}

func TestLiveHandler(t *testing.T) {
	handler := LiveHandler()

	req := httptest.NewRequest("GET", "/live", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Errorf("Expected status code 200, got %d", rr.Code)
	}
}

func TestHealthStatusOrdering(t *testing.T) {
	// Test that unhealthy takes precedence over degraded
	registry := NewHealthRegistry()
	registry.Register(NewBasicHealthCheck("degraded", func() (HealthStatus, map[string]interface{}) {
		return StatusDegraded, nil
	}))
	registry.Register(NewBasicHealthCheck("unhealthy", func() (HealthStatus, map[string]interface{}) {
		return StatusUnhealthy, nil
	}))

	results := registry.CheckAll()
	if results["status"] != StatusUnhealthy {
		t.Errorf("Expected status unhealthy (takes precedence), got %v", results["status"])
	}

	// Test that degraded takes precedence over healthy
	registry2 := NewHealthRegistry()
	registry2.Register(NewBasicHealthCheck("healthy", func() (HealthStatus, map[string]interface{}) {
		return StatusHealthy, nil
	}))
	registry2.Register(NewBasicHealthCheck("degraded", func() (HealthStatus, map[string]interface{}) {
		return StatusDegraded, nil
	}))

	results = registry2.CheckAll()
	if results["status"] != StatusDegraded {
		t.Errorf("Expected status degraded (takes precedence), got %v", results["status"])
	}
}

func TestUnregister(t *testing.T) {
	registry := NewHealthRegistry()
	
	check := NewBasicHealthCheck("test", func() (HealthStatus, map[string]interface{}) {
		return StatusUnhealthy, nil
	})
	
	registry.Register(check)
	results := registry.CheckAll()
	if results["total_checks"].(int) != 1 {
		t.Errorf("Expected 1 check, got %d", results["total_checks"])
	}
	
	registry.Unregister("test")
	results = registry.CheckAll()
	if results["total_checks"].(int) != 0 {
		t.Errorf("Expected 0 checks after unregister, got %d", results["total_checks"])
	}
}

func TestBasicHealthCheck(t *testing.T) {
	check := NewBasicHealthCheck("test", func() (HealthStatus, map[string]interface{}) {
		return StatusHealthy, map[string]interface{}{"custom": "data"}
	})
	
	if check.Name() != "test" {
		t.Errorf("Expected name 'test', got %s", check.Name())
	}
	
	if check.Check() != StatusHealthy {
		t.Errorf("Expected status healthy, got %v", check.Check())
	}
	
	details := check.Details()
	if details["custom"] != "data" {
		t.Errorf("Expected custom data, got %v", details)
	}
}

func TestCountChecksByStatus(t *testing.T) {
	checks := []map[string]interface{}{
		{"status": StatusHealthy, "name": "check1"},
		{"status": StatusHealthy, "name": "check2"},
		{"status": StatusDegraded, "name": "check3"},
		{"status": StatusUnhealthy, "name": "check4"},
	}
	
	healthy := countChecksByStatus(checks, StatusHealthy)
	if healthy != 2 {
		t.Errorf("Expected 2 healthy checks, got %d", healthy)
	}
	
	degraded := countChecksByStatus(checks, StatusDegraded)
	if degraded != 1 {
		t.Errorf("Expected 1 degraded check, got %d", degraded)
	}
	
	unhealthy := countChecksByStatus(checks, StatusUnhealthy)
	if unhealthy != 1 {
		t.Errorf("Expected 1 unhealthy check, got %d", unhealthy)
	}
}

func TestHandlerStatusCodes(t *testing.T) {
	// Test healthy status
	registry := NewHealthRegistry()
	registry.Register(NewBasicHealthCheck("healthy", func() (HealthStatus, map[string]interface{}) {
		return StatusHealthy, nil
	}))
	
	handler := registry.Handler()
	req := httptest.NewRequest("GET", "/health", nil)
	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	
	if rr.Code != http.StatusOK {
		t.Errorf("Expected status 200 for healthy, got %d", rr.Code)
	}
	
	// Test degraded status
	registry2 := NewHealthRegistry()
	registry2.Register(NewBasicHealthCheck("degraded", func() (HealthStatus, map[string]interface{}) {
		return StatusDegraded, nil
	}))
	
	handler2 := registry2.Handler()
	req2 := httptest.NewRequest("GET", "/health", nil)
	rr2 := httptest.NewRecorder()
	handler2.ServeHTTP(rr2, req2)
	
	if rr2.Code != http.StatusOK {
		t.Errorf("Expected status 200 for degraded, got %d", rr2.Code)
	}
	
	// Test unhealthy status
	registry3 := NewHealthRegistry()
	registry3.Register(NewBasicHealthCheck("unhealthy", func() (HealthStatus, map[string]interface{}) {
		return StatusUnhealthy, nil
	}))
	
	handler3 := registry3.Handler()
	req3 := httptest.NewRequest("GET", "/health", nil)
	rr3 := httptest.NewRecorder()
	handler3.ServeHTTP(rr3, req3)
	
	if rr3.Code != http.StatusServiceUnavailable {
		t.Errorf("Expected status 503 for unhealthy, got %d", rr3.Code)
	}
}

func TestTimestampInResults(t *testing.T) {
	registry := NewHealthRegistry()
	registry.Register(NewBasicHealthCheck("test", func() (HealthStatus, map[string]interface{}) {
		return StatusHealthy, nil
	}))
	
	results := registry.CheckAll()
	
	if _, ok := results["timestamp"].(string); !ok {
		t.Error("Expected timestamp in results")
	}
	
	// Try to parse the timestamp
	timestampStr := results["timestamp"].(string)
	_, err := time.Parse(time.RFC3339, timestampStr)
	if err != nil {
		t.Errorf("Failed to parse timestamp: %v", err)
	}
}