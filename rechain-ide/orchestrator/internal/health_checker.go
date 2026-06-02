package internal

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"time"

	"rechain-ide/shared/logging"
)

// HealthStatus represents the health status of a service
type HealthStatus string

const (
	HealthStatusHealthy   HealthStatus = "healthy"
	HealthStatusUnhealthy HealthStatus = "unhealthy"
	HealthStatusDegraded  HealthStatus = "degraded"
	HealthStatusUnknown   HealthStatus = "unknown"
)

// ServiceHealth holds health information for a service
type ServiceHealth struct {
	ServiceName string            `json:"service_name"`
	URL         string            `json:"url"`
	Status      HealthStatus      `json:"status"`
	LastCheck   time.Time         `json:"last_check"`
	LatencyMs   float64           `json:"latency_ms"`
	Details     map[string]string `json:"details,omitempty"`
	Error       string            `json:"error,omitempty"`
}

// HealthChecker manages health checking for services
type HealthChecker struct {
	mu             sync.RWMutex
	services       map[string]string // service name -> URL
	healthStatus   map[string]*ServiceHealth
	checkInterval  time.Duration
	timeout        time.Duration
	logger         logging.Logger
	stopChan       chan struct{}
	client         *http.Client
}

// NewHealthChecker creates a new health checker
func NewHealthChecker(checkInterval, timeout time.Duration, logger logging.Logger) *HealthChecker {
	return &HealthChecker{
		services:      make(map[string]string),
		healthStatus:  make(map[string]*ServiceHealth),
		checkInterval: checkInterval,
		timeout:       timeout,
		logger:        logger,
		stopChan:      make(chan struct{}),
		client: &http.Client{
			Timeout: timeout,
		},
	}
}

// RegisterService registers a service for health checking
func (hc *HealthChecker) RegisterService(name, url string) {
	hc.mu.Lock()
	defer hc.mu.Unlock()

	hc.services[name] = url

	// Initialize health status
	hc.healthStatus[name] = &ServiceHealth{
		ServiceName: name,
		URL:         url,
		Status:      HealthStatusUnknown,
		Details:     make(map[string]string),
	}

	hc.logger.Info("Service registered for health checking",
		logging.String("name", name),
		logging.String("url", url),
	)
}

// UnregisterService removes a service from health checking
func (hc *HealthChecker) UnregisterService(name string) {
	hc.mu.Lock()
	defer hc.mu.Unlock()

	delete(hc.services, name)
	delete(hc.healthStatus, name)

	hc.logger.Info("Service unregistered from health checking",
		logging.String("name", name),
	)
}

// Start begins periodic health checking
func (hc *HealthChecker) Start() {
	hc.logger.Info("Starting health checker",
		logging.Duration("interval", hc.checkInterval),
		logging.Duration("timeout", hc.timeout),
	)

	ticker := time.NewTicker(hc.checkInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			hc.performHealthChecks()
		case <-hc.stopChan:
			hc.logger.Info("Stopping health checker")
			return
		}
	}
}

// Stop stops the health checker
func (hc *HealthChecker) Stop() {
	close(hc.stopChan)
}

// performHealthChecks checks health of all registered services
func (hc *HealthChecker) performHealthChecks() {
	hc.mu.RLock()
	services := make(map[string]string)
	for k, v := range hc.services {
		services[k] = v
	}
	hc.mu.RUnlock()

	for name, url := range services {
		health := hc.checkServiceHealth(name, url)

		hc.mu.Lock()
		hc.healthStatus[name] = health
		hc.mu.Unlock()
	}
}

// checkServiceHealth performs a health check on a single service
func (hc *HealthChecker) checkServiceHealth(name, url string) *ServiceHealth {
	ctx, cancel := context.WithTimeout(context.Background(), hc.timeout)
	defer cancel()

	start := time.Now()

	// Try health endpoint first
	healthURL := url + "/health"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
	if err != nil {
		return hc.createUnhealthyHealth(name, url, err)
	}

	resp, err := hc.client.Do(req)
	if err != nil {
		return hc.createUnhealthyHealth(name, url, err)
	}
	defer resp.Body.Close()

	latency := time.Since(start).Seconds() * 1000 // Convert to milliseconds

	health := &ServiceHealth{
		ServiceName: name,
		URL:         url,
		LastCheck:   time.Now(),
		LatencyMs:   latency,
		Details:     make(map[string]string),
	}

	// Determine status based on response
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		health.Status = HealthStatusHealthy
		health.Details["status_code"] = fmt.Sprintf("%d", resp.StatusCode)
	} else if resp.StatusCode >= 300 && resp.StatusCode < 500 {
		health.Status = HealthStatusDegraded
		health.Details["status_code"] = fmt.Sprintf("%d", resp.StatusCode)
		health.Details["message"] = "Service responding with non-2xx status"
	} else {
		health.Status = HealthStatusUnhealthy
		health.Details["status_code"] = fmt.Sprintf("%d", resp.StatusCode)
		health.Details["message"] = "Service health check failed"
	}

	// Log status changes
	hc.logger.Debug("Health check completed",
		logging.String("name", name),
		logging.String("status", string(health.Status)),
		logging.Float64("latency_ms", latency),
	)

	return health
}

// createUnhealthyHealth creates an unhealthy health status
func (hc *HealthChecker) createUnhealthyHealth(name, url string, err error) *ServiceHealth {
	return &ServiceHealth{
		ServiceName: name,
		URL:         url,
		Status:      HealthStatusUnhealthy,
		LastCheck:   time.Now(),
		LatencyMs:   0,
		Error:       err.Error(),
		Details:     make(map[string]string),
	}
}

// GetHealth returns the health status of a service
func (hc *HealthChecker) GetHealth(name string) (*ServiceHealth, bool) {
	hc.mu.RLock()
	defer hc.mu.RUnlock()

	health, exists := hc.healthStatus[name]
	if !exists {
		return nil, false
	}

	// Return a copy
	healthCopy := *health
	return &healthCopy, true
}

// GetAllHealth returns health status of all services
func (hc *HealthChecker) GetAllHealth() map[string]*ServiceHealth {
	hc.mu.RLock()
	defer hc.mu.RUnlock()

	result := make(map[string]*ServiceHealth)
	for name, health := range hc.healthStatus {
		healthCopy := *health
		result[name] = &healthCopy
	}

	return result
}

// IsHealthy returns true if a service is healthy
func (hc *HealthChecker) IsHealthy(name string) bool {
	hc.mu.RLock()
	defer hc.mu.RUnlock()

	health, exists := hc.healthStatus[name]
	if !exists {
		return false
	}

	return health.Status == HealthStatusHealthy
}

// GetUnhealthyServices returns list of unhealthy services
func (hc *HealthChecker) GetUnhealthyServices() []string {
	hc.mu.RLock()
	defer hc.mu.RUnlock()

	unhealthy := make([]string, 0)
	for name, health := range hc.healthStatus {
		if health.Status != HealthStatusHealthy {
			unhealthy = append(unhealthy, name)
		}
	}

	return unhealthy
}

// GetHealthyServices returns list of healthy services
func (hc *HealthChecker) GetHealthyServices() []string {
	hc.mu.RLock()
	defer hc.mu.RUnlock()

	healthy := make([]string, 0)
	for name, health := range hc.healthStatus {
		if health.Status == HealthStatusHealthy {
			healthy = append(healthy, name)
		}
	}

	return healthy
}

// HealthSummary returns a summary of health status
type HealthSummary struct {
	Total       int `json:"total"`
	Healthy     int `json:"healthy"`
	Unhealthy   int `json:"unhealthy"`
	Degraded    int `json:"degraded"`
	Unknown     int `json:"unknown"`
	AvgLatency  float64 `json:"avg_latency_ms"`
}

// GetHealthSummary returns a summary of all service health
func (hc *HealthChecker) GetHealthSummary() HealthSummary {
	hc.mu.RLock()
	defer hc.mu.RUnlock()

	summary := HealthSummary{
		Total: len(hc.healthStatus),
	}

	var totalLatency float64
	for _, health := range hc.healthStatus {
		switch health.Status {
		case HealthStatusHealthy:
			summary.Healthy++
		case HealthStatusUnhealthy:
			summary.Unhealthy++
		case HealthStatusDegraded:
			summary.Degraded++
		default:
			summary.Unknown++
		}
		totalLatency += health.LatencyMs
	}

	if summary.Total > 0 {
		summary.AvgLatency = totalLatency / float64(summary.Total)
	}

	return summary
}

// ReadyCheck checks if the orchestrator is ready to serve traffic
func (hc *HealthChecker) ReadyCheck() bool {
	summary := hc.GetHealthSummary()
	
	// Consider ready if at least one downstream service is healthy
	return summary.Healthy > 0 || summary.Total == 0
}

// LivenessCheck checks if the orchestrator is alive
func (hc *HealthChecker) LivenessCheck() bool {
	// Simple check - always return true unless we're in a bad state
	summary := hc.GetHealthSummary()
	
	// Consider unhealthy if more than 90% of services are down
	if summary.Total > 0 {
		healthyRatio := float64(summary.Healthy) / float64(summary.Total)
		return healthyRatio > 0.1
	}
	
	return true
}

// HTTPHealthHandler returns HTTP health check endpoint
func (hc *HealthChecker) HTTPHealthHandler(w http.ResponseWriter, r *http.Request) {
	summary := hc.GetHealthSummary()
	allHealth := hc.GetAllHealth()

	response := map[string]interface{}{
		"status": "ok",
		"summary": map[string]interface{}{
			"total":       summary.Total,
			"healthy":     summary.Healthy,
			"unhealthy":   summary.Unhealthy,
			"degraded":    summary.Degraded,
			"unknown":     summary.Unknown,
			"avg_latency": summary.AvgLatency,
		},
		"services": make(map[string]interface{}),
	}

	// Determine overall status
	if summary.Unhealthy == summary.Total && summary.Total > 0 {
		response["status"] = "unhealthy"
	} else if summary.Degraded > 0 || summary.Unknown > 0 {
		response["status"] = "degraded"
	}

	for name, health := range allHealth {
		response["services"].(map[string]interface{})[name] = map[string]interface{}{
			"url":        health.URL,
			"status":     string(health.Status),
			"last_check": health.LastCheck,
			"latency_ms": health.LatencyMs,
			"error":      health.Error,
		}
	}

	w.Header().Set("Content-Type", "application/json")
	
	// Set appropriate status code
	if response["status"] == "unhealthy" {
		w.WriteHeader(http.StatusServiceUnavailable)
	} else if response["status"] == "degraded" {
		w.WriteHeader(http.StatusPartialContent)
	} else {
		w.WriteHeader(http.StatusOK)
	}

	// Use json.Marshal instead of json.NewEncoder
	data := makeJSON(response)
	w.Write(data)
}

// HTTPReadinessHandler returns HTTP readiness check endpoint
func (hc *HealthChecker) HTTPReadinessHandler(w http.ResponseWriter, r *http.Request) {
	ready := hc.ReadyCheck()
	
	w.Header().Set("Content-Type", "application/json")
	
	if ready {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ready"}`))
	} else {
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte(`{"status":"not ready"}`))
	}
}

// HTTPLivenessHandler returns HTTP liveness check endpoint
func (hc *HealthChecker) HTTPLivenessHandler(w http.ResponseWriter, r *http.Request) {
	alive := hc.LivenessCheck()
	
	w.Header().Set("Content-Type", "application/json")
	
	if alive {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"alive"}`))
	} else {
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte(`{"status":"dead"}`))
	}
}
