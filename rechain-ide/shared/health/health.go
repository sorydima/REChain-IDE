package health

import (
	"encoding/json"
	"net/http"
	"sync"
	"time"
)

// HealthStatus represents the status of a health check
type HealthStatus string

const (
	StatusHealthy   HealthStatus = "healthy"
	StatusDegraded  HealthStatus = "degraded"
	StatusUnhealthy HealthStatus = "unhealthy"
	StatusUnknown   HealthStatus = "unknown"
)

// HealthCheck represents a single health check
type HealthCheck interface {
	Name() string
	Check() HealthStatus
	Details() map[string]interface{}
}

// HealthRegistry manages health checks
type HealthRegistry struct {
	mu     sync.RWMutex
	checks map[string]HealthCheck
}

// NewHealthRegistry creates a new health registry
func NewHealthRegistry() *HealthRegistry {
	return &HealthRegistry{
		checks: make(map[string]HealthCheck),
	}
}

// Register adds a health check to the registry
func (r *HealthRegistry) Register(check HealthCheck) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.checks[check.Name()] = check
}

// Unregister removes a health check from the registry
func (r *HealthRegistry) Unregister(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.checks, name)
}

// CheckAll performs all health checks and returns aggregated results
func (r *HealthRegistry) CheckAll() map[string]interface{} {
	r.mu.RLock()
	defer r.mu.RUnlock()

	results := make(map[string]interface{})
	overall := StatusHealthy
	checks := make([]map[string]interface{}, 0, len(r.checks))

	for name, check := range r.checks {
		status := check.Check()
		details := check.Details()

		checkResult := map[string]interface{}{
			"name":    name,
			"status":  status,
			"details": details,
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		}
		checks = append(checks, checkResult)

		// Update overall status
		switch status {
		case StatusUnhealthy:
			overall = StatusUnhealthy
		case StatusDegraded:
			if overall != StatusUnhealthy {
				overall = StatusDegraded
			}
		case StatusUnknown:
			if overall == StatusHealthy {
				overall = StatusDegraded
			}
		}
	}

	results["status"] = overall
	results["timestamp"] = time.Now().UTC().Format(time.RFC3339)
	results["checks"] = checks
	results["total_checks"] = len(checks)
	results["healthy_checks"] = countChecksByStatus(checks, StatusHealthy)
	results["degraded_checks"] = countChecksByStatus(checks, StatusDegraded)
	results["unhealthy_checks"] = countChecksByStatus(checks, StatusUnhealthy)

	return results
}

// Handler returns an HTTP handler for health checks
func (r *HealthRegistry) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		results := r.CheckAll()
		status := results["status"].(HealthStatus)

		var statusCode int
		switch status {
		case StatusHealthy:
			statusCode = http.StatusOK
		case StatusDegraded:
			statusCode = http.StatusOK // Still OK but with degraded status
		case StatusUnhealthy:
			statusCode = http.StatusServiceUnavailable
		default:
			statusCode = http.StatusOK
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(statusCode)
		json.NewEncoder(w).Encode(results)
	}
}

// SimpleHandler returns a basic health check handler
func SimpleHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":    "healthy",
			"timestamp": time.Now().UTC().Format(time.RFC3339),
			"service":   "rechain-ide",
		})
	}
}

// ReadyHandler returns a readiness probe handler
func ReadyHandler(isReady func() bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		
		if isReady() {
			w.WriteHeader(http.StatusOK)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"status":    "ready",
				"timestamp": time.Now().UTC().Format(time.RFC3339),
			})
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
			json.NewEncoder(w).Encode(map[string]interface{}{
				"status":    "not_ready",
				"timestamp": time.Now().UTC().Format(time.RFC3339),
				"message":   "Service is starting up",
			})
		}
	}
}

// LiveHandler returns a liveness probe handler
func LiveHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(map[string]interface{}{
			"status":    "alive",
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
	}
}

// countChecksByStatus counts checks with a specific status
func countChecksByStatus(checks []map[string]interface{}, status HealthStatus) int {
	count := 0
	for _, check := range checks {
		if check["status"] == status {
			count++
		}
	}
	return count
}

// BasicHealthCheck is a simple health check implementation
type BasicHealthCheck struct {
	name    string
	checkFn func() (HealthStatus, map[string]interface{})
}

// NewBasicHealthCheck creates a new basic health check
func NewBasicHealthCheck(name string, checkFn func() (HealthStatus, map[string]interface{})) *BasicHealthCheck {
	return &BasicHealthCheck{
		name:    name,
		checkFn: checkFn,
	}
}

// Name returns the health check name
func (b *BasicHealthCheck) Name() string {
	return b.name
}

// Check performs the health check
func (b *BasicHealthCheck) Check() HealthStatus {
	status, _ := b.checkFn()
	return status
}

// Details returns health check details
func (b *BasicHealthCheck) Details() map[string]interface{} {
	_, details := b.checkFn()
	if details == nil {
		details = make(map[string]interface{})
	}
	return details
}