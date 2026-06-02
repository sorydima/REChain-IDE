package internal

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"rechain-ide/shared/logging"
)

// SandboxManager manages sandboxed execution environments
type SandboxManager struct {
	workDir    string
	logger     logging.Logger
	policy     *PolicyEngine
}

// NewSandboxManager creates a new sandbox manager
func NewSandboxManager(workDir string, logger logging.Logger) (*SandboxManager, error) {
	if workDir == "" {
		workDir = "/tmp/rechain-sandbox"
	}
	
	// Create work directory if it doesn't exist
	if err := os.MkdirAll(workDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create sandbox directory: %w", err)
	}
	
	policyEngine := NewPolicyEngine()
	
	return &SandboxManager{
		workDir: workDir,
		logger:  logger,
		policy:  policyEngine,
	}, nil
}

// ExecutionRequest represents a request to execute a command in sandbox
type ExecutionRequest struct {
	Command   string   `json:"command"`
	Args      []string `json:"args"`
	Input     string   `json:"input,omitempty"`
	Env       []string `json:"env,omitempty"`
	WorkDir   string   `json:"work_dir,omitempty"`
	User      string   `json:"user,omitempty"`
	TaskID    string   `json:"task_id,omitempty"`
	Resources ResourceLimits `json:"resources,omitempty"`
}

// ExecutionResult represents the result of sandboxed execution
type ExecutionResult struct {
	Output      string `json:"output"`
	ErrorOutput string `json:"error_output"`
	ExitCode    int    `json:"exit_code"`
	DurationMs  int64  `json:"duration_ms"`
	ResourceUsage struct {
		CPUTimeMs   int64 `json:"cpu_time_ms"`
		MemoryKB    int64 `json:"memory_kb"`
		DiskUsageKB int64 `json:"disk_usage_kb"`
	} `json:"resource_usage"`
}

// Execute executes a command in the sandbox with resource limits
func (s *SandboxManager) Execute(ctx context.Context, req ExecutionRequest) (ExecutionResult, error) {
	startTime := time.Now()
	
	// Create execution context for policy evaluation
	execCtx := ExecutionContext{
		Command: req.Command,
		Args:    req.Args,
		User:    req.User,
		TaskID:  req.TaskID,
	}
	execCtx.Resources.MaxCPU = int(req.Resources.CPUShares)
	execCtx.Resources.MaxMemory = int(req.Resources.MemoryMB)
	execCtx.Resources.MaxDisk = int(req.Resources.DiskMB)
	
	// Evaluate policy
	decision := s.policy.Evaluate(execCtx)
	if !decision.Allowed {
		return ExecutionResult{
			ExitCode:   -1,
			ErrorOutput: decision.Reason,
		}, fmt.Errorf("policy denied: %s", decision.Reason)
	}
	
	// Validate resource limits
	if err := ValidateResourceLimits(req.Resources); err != nil {
		return ExecutionResult{
			ExitCode:   -1,
			ErrorOutput: err.Error(),
		}, err
	}
	
	// Create sandbox directory for this execution
	sandboxDir, err := s.createSandboxDir(req.TaskID)
	if err != nil {
		return ExecutionResult{
			ExitCode:   -1,
			ErrorOutput: fmt.Sprintf("failed to create sandbox: %v", err),
		}, err
	}
	defer s.cleanupSandboxDir(sandboxDir)
	
	// Set work directory
	workDir := sandboxDir
	if req.WorkDir != "" {
		workDir = filepath.Join(sandboxDir, req.WorkDir)
		if err := os.MkdirAll(workDir, 0755); err != nil {
			return ExecutionResult{
				ExitCode:   -1,
				ErrorOutput: fmt.Sprintf("failed to create work directory: %v", err),
			}, err
		}
	}
	
	// Prepare command
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		// Windows command execution
		allArgs := append([]string{req.Command}, req.Args...)
		cmd = exec.CommandContext(ctx, "cmd", "/C", strings.Join(allArgs, " "))
	} else {
		// Unix command execution
		cmd = exec.CommandContext(ctx, req.Command, req.Args...)
	}
	
	// Set up execution environment
	cmd.Dir = workDir
	cmd.Env = append(os.Environ(), req.Env...)
	
	// Set resource limits based on platform
	s.setResourceLimits(cmd, req.Resources)
	
	// Set up input/output
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	
	if req.Input != "" {
		stdin, err := cmd.StdinPipe()
		if err != nil {
			return ExecutionResult{
				ExitCode:   -1,
				ErrorOutput: fmt.Sprintf("failed to get stdin pipe: %v", err),
			}, err
		}
		go func() {
			io.WriteString(stdin, req.Input)
			stdin.Close()
		}()
	}
	
	// Execute command
	err = cmd.Run()
	duration := time.Since(startTime)
	
	result := ExecutionResult{
		Output:      stdout.String(),
		ErrorOutput: stderr.String(),
		DurationMs:  duration.Milliseconds(),
	}
	
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			result.ExitCode = exitErr.ExitCode()
		} else {
			result.ExitCode = -1
			result.ErrorOutput = err.Error()
		}
	} else {
		result.ExitCode = 0
	}
	
	// Collect resource usage (simplified - real implementation would use cgroups)
	if cmd.ProcessState != nil {
		result.ResourceUsage.CPUTimeMs = int64(cmd.ProcessState.SystemTime().Milliseconds() + cmd.ProcessState.UserTime().Milliseconds())
	}
	
	s.logger.Info("sandbox execution completed",
		"command", req.Command,
		"args", req.Args,
		"exit_code", result.ExitCode,
		"duration_ms", result.DurationMs,
		"task_id", req.TaskID)
	
	return result, nil
}

// createSandboxDir creates a temporary directory for sandbox execution
func (s *SandboxManager) createSandboxDir(taskID string) (string, error) {
	dirName := fmt.Sprintf("sandbox-%s-%d", taskID, time.Now().UnixNano())
	sandboxDir := filepath.Join(s.workDir, dirName)
	
	if err := os.MkdirAll(sandboxDir, 0755); err != nil {
		return "", err
	}
	
	// Create basic directory structure
	dirs := []string{"input", "output", "tmp", "cache"}
	for _, dir := range dirs {
		if err := os.MkdirAll(filepath.Join(sandboxDir, dir), 0755); err != nil {
			return "", err
		}
	}
	
	return sandboxDir, nil
}

// cleanupSandboxDir cleans up sandbox directory
func (s *SandboxManager) cleanupSandboxDir(dir string) {
	if err := os.RemoveAll(dir); err != nil {
		s.logger.Warn("failed to cleanup sandbox directory", "dir", dir, "error", err)
	}
}

// setResourceLimits sets resource limits for the command based on platform
func (s *SandboxManager) setResourceLimits(cmd *exec.Cmd, limits ResourceLimits) {
	// On Unix-like systems, we can set resource limits
	if runtime.GOOS != "windows" {
		cmd.SysProcAttr = &syscall.SysProcAttr{
			Setpgid: true,
		}
		
		// Note: Real resource limiting would require cgroups on Linux
		// This is a simplified implementation
		// In production, you would use docker/container runtime or cgroups
	}
}

// DriverRegistry manages model drivers in the kernel
type DriverRegistry struct {
	mu      sync.RWMutex
	drivers map[string]Driver
	logger  logging.Logger
}

// Driver represents a model driver
type Driver struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Type        string            `json:"type"` // "local", "remote", "ai"
	Command     string            `json:"command"`
	Args        []string          `json:"args,omitempty"`
	Env         map[string]string `json:"env,omitempty"`
	Description string            `json:"description,omitempty"`
	Enabled     bool              `json:"enabled"`
	HealthCheck struct {
		Command string `json:"command,omitempty"`
		Timeout int    `json:"timeout,omitempty"`
	} `json:"health_check,omitempty"`
}

// NewDriverRegistry creates a new driver registry
func NewDriverRegistry(logger logging.Logger) *DriverRegistry {
	return &DriverRegistry{
		drivers: make(map[string]Driver),
		logger:  logger,
	}
}

// RegisterDriver registers a new driver
func (r *DriverRegistry) RegisterDriver(driver Driver) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if driver.ID == "" {
		return fmt.Errorf("driver ID is required")
	}
	
	if _, exists := r.drivers[driver.ID]; exists {
		return fmt.Errorf("driver with ID %s already exists", driver.ID)
	}
	
	r.drivers[driver.ID] = driver
	r.logger.Info("driver registered", "driver_id", driver.ID, "name", driver.Name)
	return nil
}

// UnregisterDriver removes a driver
func (r *DriverRegistry) UnregisterDriver(driverID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	
	if _, exists := r.drivers[driverID]; exists {
		delete(r.drivers, driverID)
		r.logger.Info("driver unregistered", "driver_id", driverID)
		return true
	}
	return false
}

// GetDriver returns a driver by ID
func (r *DriverRegistry) GetDriver(driverID string) (Driver, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	
	driver, exists := r.drivers[driverID]
	return driver, exists
}

// ListDrivers returns all registered drivers
func (r *DriverRegistry) ListDrivers() []Driver {
	r.mu.RLock()
	defer r.mu.RUnlock()
	
	drivers := make([]Driver, 0, len(r.drivers))
	for _, driver := range r.drivers {
		drivers = append(drivers, driver)
	}
	return drivers
}

// ExecuteDriver executes a driver with given input
func (r *DriverRegistry) ExecuteDriver(ctx context.Context, driverID string, input string, sandbox *SandboxManager) (ExecutionResult, error) {
	driver, exists := r.GetDriver(driverID)
	if !exists {
		return ExecutionResult{
			ExitCode:   -1,
			ErrorOutput: fmt.Sprintf("driver %s not found", driverID),
		}, fmt.Errorf("driver %s not found", driverID)
	}
	
	if !driver.Enabled {
		return ExecutionResult{
			ExitCode:   -1,
			ErrorOutput: fmt.Sprintf("driver %s is disabled", driverID),
		}, fmt.Errorf("driver %s is disabled", driverID)
	}
	
	// Convert env map to slice
	env := make([]string, 0, len(driver.Env))
	for k, v := range driver.Env {
		env = append(env, fmt.Sprintf("%s=%s", k, v))
	}
	
	req := ExecutionRequest{
		Command:   driver.Command,
		Args:      driver.Args,
		Input:     input,
		Env:       env,
		TaskID:    fmt.Sprintf("driver-%s", driverID),
		Resources: DefaultResourceLimits(),
	}
	
	return sandbox.Execute(ctx, req)
}

// HealthCheck performs health check on a driver
func (r *DriverRegistry) HealthCheck(ctx context.Context, driverID string, sandbox *SandboxManager) (bool, error) {
	driver, exists := r.GetDriver(driverID)
	if !exists {
		return false, fmt.Errorf("driver %s not found", driverID)
	}
	
	if driver.HealthCheck.Command == "" {
		// No health check defined, assume healthy
		return true, nil
	}
	
	req := ExecutionRequest{
		Command: driver.HealthCheck.Command,
		TaskID:  fmt.Sprintf("healthcheck-%s", driverID),
		Resources: ResourceLimits{
			TimeoutSec: driver.HealthCheck.Timeout,
		},
	}
	
	if req.Resources.TimeoutSec == 0 {
		req.Resources.TimeoutSec = 5
	}
	
	result, err := sandbox.Execute(ctx, req)
	if err != nil {
		return false, err
	}
	
	return result.ExitCode == 0, nil
}