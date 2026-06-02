package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"rechain-ide/kernel/internal"
	"rechain-ide/shared/logging"
	"rechain-ide/shared/monitoring"
)

const schemaVersion = "0.2.0"

type ExecSpec struct {
	SchemaVersion string   `json:"schema_version"`
	ID            string   `json:"id"`
	Command       string   `json:"command"`
	Args          []string `json:"args"`
	Input         string   `json:"input,omitempty"`
	Env           []string `json:"env,omitempty"`
	WorkDir       string   `json:"work_dir,omitempty"`
	User          string   `json:"user,omitempty"`
	TimeoutMs     int      `json:"timeout_ms"`
	Resources     struct {
		CPUShares  int64 `json:"cpu_shares,omitempty"`
		MemoryMB   int64 `json:"memory_mb,omitempty"`
		DiskMB     int64 `json:"disk_mb,omitempty"`
	} `json:"resources,omitempty"`
}

type ExecResult struct {
	SchemaVersion string `json:"schema_version"`
	ID            string `json:"id"`
	Allowed       bool   `json:"allowed"`
	Output        string `json:"output"`
	Error         string `json:"error"`
	StartedAt     string `json:"started_at"`
	CompletedAt   string `json:"completed_at"`
	ExitCode      int    `json:"exit_code"`
	DurationMs    int64  `json:"duration_ms"`
	ResourceUsage struct {
		CPUTimeMs   int64 `json:"cpu_time_ms"`
		MemoryKB    int64 `json:"memory_kb"`
		DiskUsageKB int64 `json:"disk_usage_kb"`
	} `json:"resource_usage,omitempty"`
}

type DriverSpec struct {
	SchemaVersion string            `json:"schema_version"`
	ID            string            `json:"id"`
	Name          string            `json:"name"`
	Type          string            `json:"type"`
	Command       string            `json:"command"`
	Args          []string          `json:"args,omitempty"`
	Env           map[string]string `json:"env,omitempty"`
	Description   string            `json:"description,omitempty"`
	Enabled       bool              `json:"enabled"`
	HealthCheck   struct {
		Command string `json:"command,omitempty"`
		Timeout int    `json:"timeout,omitempty"`
	} `json:"health_check,omitempty"`
}

type DriverResponse struct {
	SchemaVersion string `json:"schema_version"`
	ID            string `json:"id"`
	Success       bool   `json:"success"`
	Message       string `json:"message"`
}

type PolicyRuleRequest struct {
	SchemaVersion string                `json:"schema_version"`
	Rule          internal.PolicyRule   `json:"rule"`
}

type PolicyRuleResponse struct {
	SchemaVersion string              `json:"schema_version"`
	Success       bool                `json:"success"`
	Message       string              `json:"message"`
	Rule          *internal.PolicyRule `json:"rule,omitempty"`
	Rules         []internal.PolicyRule `json:"rules,omitempty"`
}

type Metrics struct {
	mu            sync.Mutex
	runs          int
	allowed       int
	denied        int
	errors        int
	driverRuns    int
	policyChanges int
	runLatencyMs  []int64
}

func (m *Metrics) IncRuns()          { m.mu.Lock(); m.runs++; m.mu.Unlock() }
func (m *Metrics) IncAllowed()       { m.mu.Lock(); m.allowed++; m.mu.Unlock() }
func (m *Metrics) IncDenied()        { m.mu.Lock(); m.denied++; m.mu.Unlock() }
func (m *Metrics) IncErrors()        { m.mu.Lock(); m.errors++; m.mu.Unlock() }
func (m *Metrics) IncDriverRuns()    { m.mu.Lock(); m.driverRuns++; m.mu.Unlock() }
func (m *Metrics) IncPolicyChanges() { m.mu.Lock(); m.policyChanges++; m.mu.Unlock() }

func (m *Metrics) ObserveLatency(ms int64) {
	m.mu.Lock()
	m.runLatencyMs = append(m.runLatencyMs, ms)
	if len(m.runLatencyMs) > 100 {
		m.runLatencyMs = m.runLatencyMs[len(m.runLatencyMs)-100:]
	}
	m.mu.Unlock()
}

func (m *Metrics) Snapshot() map[string]int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return map[string]int{
		"runs":           m.runs,
		"allowed":        m.allowed,
		"denied":         m.denied,
		"errors":         m.errors,
		"driver_runs":    m.driverRuns,
		"policy_changes": m.policyChanges,
	}
}

func main() {
	mux := http.NewServeMux()
	metrics := &Metrics{}
	
	// Initialize logging
	logger := logging.NewLogger("kernel")
	
	// Initialize sandbox manager
	sandbox, err := internal.NewSandboxManager("", logger)
	if err != nil {
		log.Fatalf("Failed to initialize sandbox: %v", err)
	}
	
	// Initialize driver registry
	driverRegistry := internal.NewDriverRegistry(logger)
	
	// Initialize monitoring
	monitor, err := monitoring.NewMetrics("kernel")
	if err != nil {
		log.Printf("Warning: Failed to initialize monitoring: %v", err)
	}

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	mux.HandleFunc("/run", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		metrics.IncRuns()
		start := time.Now()
		
		var spec ExecSpec
		if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}

		if spec.SchemaVersion == "" {
			spec.SchemaVersion = schemaVersion
		}

		// Prepare execution request
		req := internal.ExecutionRequest{
			Command: spec.Command,
			Args:    spec.Args,
			Input:   spec.Input,
			Env:     spec.Env,
			WorkDir: spec.WorkDir,
			User:    spec.User,
			TaskID:  spec.ID,
			Resources: internal.ResourceLimits{
				CPUShares:  spec.Resources.CPUShares,
				MemoryMB:   spec.Resources.MemoryMB,
				DiskMB:     spec.Resources.DiskMB,
				TimeoutSec: spec.TimeoutMs / 1000,
			},
		}
		
		// Set default resource limits if not specified
		if req.Resources.CPUShares == 0 {
			req.Resources = internal.DefaultResourceLimits()
		}
		
		if req.Resources.TimeoutSec == 0 {
			if spec.TimeoutMs > 0 {
				req.Resources.TimeoutSec = spec.TimeoutMs / 1000
			} else {
				req.Resources.TimeoutSec = 30
			}
		}

		// Execute in sandbox
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(req.Resources.TimeoutSec)*time.Second)
		defer cancel()
		
		result, err := sandbox.Execute(ctx, req)
		
		now := time.Now().UTC().Format(time.RFC3339)
		execResult := ExecResult{
			SchemaVersion: schemaVersion,
			ID:            spec.ID,
			Allowed:       result.ExitCode != -1,
			Output:        result.Output,
			Error:         result.ErrorOutput,
			StartedAt:     now,
			CompletedAt:   now,
			ExitCode:      result.ExitCode,
			DurationMs:    result.DurationMs,
		}
		execResult.ResourceUsage.CPUTimeMs = result.ResourceUsage.CPUTimeMs
		execResult.ResourceUsage.MemoryKB = result.ResourceUsage.MemoryKB
		execResult.ResourceUsage.DiskUsageKB = result.ResourceUsage.DiskUsageKB

		if !execResult.Allowed {
			metrics.IncDenied()
		} else {
			metrics.IncAllowed()
			if result.ExitCode != 0 {
				metrics.IncErrors()
			}
		}
		
		metrics.ObserveLatency(time.Since(start).Milliseconds())
		
		// Record monitoring metrics
		if monitor != nil {
			monitor.ObserveHistogram("run_latency_seconds", time.Since(start).Seconds(), nil)
			monitor.IncCounter("run_requests_total", map[string]string{
				"allowed": strconv.FormatBool(execResult.Allowed),
				"success": strconv.FormatBool(execResult.ExitCode == 0),
			})
		}
		
		writeJSON(w, execResult)
	})

	mux.HandleFunc("/driver/register", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var spec DriverSpec
		if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}

		if spec.SchemaVersion == "" {
			spec.SchemaVersion = schemaVersion
		}

		driver := internal.Driver{
			ID:          spec.ID,
			Name:        spec.Name,
			Type:        spec.Type,
			Command:     spec.Command,
			Args:        spec.Args,
			Env:         spec.Env,
			Description: spec.Description,
			Enabled:     spec.Enabled,
		}
		driver.HealthCheck.Command = spec.HealthCheck.Command
		driver.HealthCheck.Timeout = spec.HealthCheck.Timeout

		err := driverRegistry.RegisterDriver(driver)
		response := DriverResponse{
			SchemaVersion: schemaVersion,
			ID:            spec.ID,
			Success:       err == nil,
			Message:       "",
		}
		
		if err != nil {
			response.Message = err.Error()
			w.WriteHeader(http.StatusBadRequest)
		}
		
		writeJSON(w, response)
	})

	mux.HandleFunc("/driver/execute", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		metrics.IncDriverRuns()
		start := time.Now()
		
		var req struct {
			SchemaVersion string `json:"schema_version"`
			DriverID      string `json:"driver_id"`
			Input         string `json:"input"`
			TimeoutMs     int    `json:"timeout_ms,omitempty"`
		}
		
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}

		if req.SchemaVersion == "" {
			req.SchemaVersion = schemaVersion
		}

		timeout := 30 * time.Second
		if req.TimeoutMs > 0 {
			timeout = time.Duration(req.TimeoutMs) * time.Millisecond
		}

		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		
		result, err := driverRegistry.ExecuteDriver(ctx, req.DriverID, req.Input, sandbox)
		
		execResult := ExecResult{
			SchemaVersion: schemaVersion,
			ID:            req.DriverID,
			Allowed:       result.ExitCode != -1,
			Output:        result.Output,
			Error:         result.ErrorOutput,
			StartedAt:     time.Now().UTC().Format(time.RFC3339),
			CompletedAt:   time.Now().UTC().Format(time.RFC3339),
			ExitCode:      result.ExitCode,
			DurationMs:    result.DurationMs,
		}
		
		metrics.ObserveLatency(time.Since(start).Milliseconds())
		
		if monitor != nil {
			monitor.ObserveHistogram("driver_execution_latency_seconds", time.Since(start).Seconds(), nil)
			monitor.IncCounter("driver_executions_total", map[string]string{
				"driver_id": req.DriverID,
				"success":   strconv.FormatBool(result.ExitCode == 0),
			})
		}
		
		writeJSON(w, execResult)
	})

	mux.HandleFunc("/driver/list", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		drivers := driverRegistry.ListDrivers()
		writeJSON(w, map[string]interface{}{
			"schema_version": schemaVersion,
			"drivers":        drivers,
			"count":          len(drivers),
		})
	})

	mux.HandleFunc("/policy/rules", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			// Get all rules
			rules := sandbox.policy.GetRules()
			response := PolicyRuleResponse{
				SchemaVersion: schemaVersion,
				Success:       true,
				Rules:         rules,
			}
			writeJSON(w, response)
			
		case http.MethodPost:
			// Add a new rule
			metrics.IncPolicyChanges()
			
			var req PolicyRuleRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				http.Error(w, "invalid json", http.StatusBadRequest)
				return
			}

			if req.SchemaVersion == "" {
				req.SchemaVersion = schemaVersion
			}

			sandbox.policy.AddRule(req.Rule)
			
			response := PolicyRuleResponse{
				SchemaVersion: schemaVersion,
				Success:       true,
				Message:       "Rule added successfully",
				Rule:          &req.Rule,
			}
			writeJSON(w, response)
			
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/policy/rules/{id}", func(w http.ResponseWriter, r *http.Request) {
		// Extract ID from path (simplified)
		path := r.URL.Path
		id := strings.TrimPrefix(path, "/policy/rules/")
		
		switch r.Method {
		case http.MethodDelete:
			metrics.IncPolicyChanges()
			
			success := sandbox.policy.RemoveRule(id)
			response := PolicyRuleResponse{
				SchemaVersion: schemaVersion,
				Success:       success,
				Message:       "",
			}
			
			if !success {
				response.Message = "Rule not found"
				w.WriteHeader(http.StatusNotFound)
			} else {
				response.Message = "Rule removed successfully"
			}
			
			writeJSON(w, response)
			
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})

	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		snap := metrics.Snapshot()
		lines := []string{
			"# HELP rechain_kernel_runs_total Total run requests",
			"# TYPE rechain_kernel_runs_total counter",
			"rechain_kernel_runs_total " + strconv.Itoa(snap["runs"]),
			"# HELP rechain_kernel_allowed_total Allowed runs",
			"# TYPE rechain_kernel_allowed_total counter",
			"rechain_kernel_allowed_total " + strconv.Itoa(snap["allowed"]),
			"# HELP rechain_kernel_denied_total Denied runs",
			"# TYPE rechain_kernel_denied_total counter",
			"rechain_kernel_denied_total " + strconv.Itoa(snap["denied"]),
			"# HELP rechain_kernel_errors_total Run errors",
			"# TYPE rechain_kernel_errors_total counter",
			"rechain_kernel_errors_total " + strconv.Itoa(snap["errors"]),
			"# HELP rechain_kernel_driver_runs_total Driver executions",
			"# TYPE rechain_kernel_driver_runs_total counter",
			"rechain_kernel_driver_runs_total " + strconv.Itoa(snap["driver_runs"]),
			"# HELP rechain_kernel_policy_changes_total Policy changes",
			"# TYPE rechain_kernel_policy_changes_total counter",
			"rechain_kernel_policy_changes_total " + strconv.Itoa(snap["policy_changes"]),
		}
		lines = append(lines, renderKernelLatencyHistogram(metrics)...)
		w.Write([]byte(strings.Join(lines, "\n")))
	})

	// Add monitoring endpoint if monitoring is enabled
	if monitor != nil {
		mux.Handle("/monitoring/metrics", monitor.Handler())
	}

	addr := ":8082"
	log.Printf("kernel v%s listening on %s", schemaVersion, addr)
	if err := http.ListenAndServe(addr, logging.WithRequestID(mux)); err != nil {
		log.Fatal(err)
	}
}

func renderKernelLatencyHistogram(m *Metrics) []string {
	buckets := []int{10, 50, 100, 250, 500, 1000, 2000, 5000}
	counts := make([]int, len(buckets)+1)
	total := 0

	m.mu.Lock()
	samples := append([]int64{}, m.runLatencyMs...)
	m.mu.Unlock()

	for _, v := range samples {
		total++
		placed := false
		for i, b := range buckets {
			if int(v) <= b {
				counts[i]++
				placed = true
				break
			}
		}
		if !placed {
			counts[len(counts)-1]++
		}
	}

	lines := []string{
		"# HELP rechain_kernel_run_latency_ms Run latency histogram",
		"# TYPE rechain_kernel_run_latency_ms histogram",
	}
	running := 0
	for i, b := range buckets {
		running += counts[i]
		lines = append(lines, "rechain_kernel_run_latency_ms_bucket{le=\""+strconv.Itoa(b)+"\"} "+strconv.Itoa(running))
	}
	running += counts[len(counts)-1]
	lines = append(lines, "rechain_kernel_run_latency_ms_bucket{le=\"+Inf\"} "+strconv.Itoa(running))
	lines = append(lines, "rechain_kernel_run_latency_ms_count "+strconv.Itoa(total))
	return lines
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

// Original helper functions kept for compatibility
func maxTimeoutMs() int {
	max := 30000
	if v := os.Getenv("KERNEL_MAX_TIMEOUT_MS"); v != "" {
		if i, err := strconv.Atoi(v); err == nil && i > 0 {
			max = i
		}
	}
	return max
}

func enforcePolicy(spec ExecSpec) struct {
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"`
} {
	// This is now handled by the policy engine in sandbox
	// Keeping for backward compatibility
	return struct {
		Allowed bool   `json:"allowed"`
		Reason  string `json:"reason"`
	}{
		Allowed: true,
		Reason:  "Legacy policy check",
	}
}

func runSandboxed(ctx context.Context, command string, args []string) (string, int, error) {
	// This is now handled by the sandbox manager
	// Keeping for backward compatibility
	return "Legacy execution - use /run endpoint", 0, errors.New("legacy execution not supported")
}
