package internal

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"rechain-ide/shared/logging"
	"rechain-ide/shared/monitoring"
)

// RollbackManager manages task rollback and recovery
type RollbackManager struct {
	mu          sync.RWMutex
	checkpoints map[string][]Checkpoint // taskID -> list of checkpoints
	logger      logging.Logger
	storage     RollbackStorage
}

// Checkpoint represents a system state checkpoint
type Checkpoint struct {
	ID          string                 `json:"id"`
	TaskID      string                 `json:"task_id"`
	Timestamp   time.Time              `json:"timestamp"`
	State       map[string]interface{} `json:"state"`
	Description string                 `json:"description"`
	Metadata    map[string]interface{} `json:"metadata"`
}

// RollbackStorage defines the interface for persistent rollback storage
type RollbackStorage interface {
	SaveCheckpoint(ctx context.Context, checkpoint Checkpoint) error
	LoadCheckpoints(ctx context.Context, taskID string) ([]Checkpoint, error)
	DeleteCheckpoints(ctx context.Context, taskID string) error
	CleanupOldCheckpoints(ctx context.Context, olderThan time.Duration) error
}

// MemoryRollbackStorage is an in-memory implementation of RollbackStorage
type MemoryRollbackStorage struct {
	mu          sync.RWMutex
	checkpoints map[string][]Checkpoint
}

// NewRollbackManager creates a new rollback manager
func NewRollbackManager(logger logging.Logger, storage RollbackStorage) *RollbackManager {
	if storage == nil {
		storage = &MemoryRollbackStorage{
			checkpoints: make(map[string][]Checkpoint),
		}
	}

	return &RollbackManager{
		checkpoints: make(map[string][]Checkpoint),
		logger:      logger,
		storage:     storage,
	}
}

// CreateCheckpoint creates a new checkpoint for a task
func (rm *RollbackManager) CreateCheckpoint(ctx context.Context, taskID, description string, state map[string]interface{}, metadata map[string]interface{}) (string, error) {
	checkpointID := fmt.Sprintf("%s-%d", taskID, time.Now().UnixNano())
	
	checkpoint := Checkpoint{
		ID:          checkpointID,
		TaskID:      taskID,
		Timestamp:   time.Now(),
		State:       state,
		Description: description,
		Metadata:    metadata,
	}

	// Save to storage
	if err := rm.storage.SaveCheckpoint(ctx, checkpoint); err != nil {
		return "", fmt.Errorf("failed to save checkpoint: %w", err)
	}

	// Update in-memory cache
	rm.mu.Lock()
	rm.checkpoints[taskID] = append(rm.checkpoints[taskID], checkpoint)
	rm.mu.Unlock()

	rm.logger.Debug("Checkpoint created",
		logging.String("task_id", taskID),
		logging.String("checkpoint_id", checkpointID),
		logging.String("description", description),
	)

	return checkpointID, nil
}

// RollbackToCheckpoint rolls back a task to a specific checkpoint
func (rm *RollbackManager) RollbackToCheckpoint(ctx context.Context, taskID, checkpointID string) (map[string]interface{}, error) {
	// Load checkpoints for the task
	checkpoints, err := rm.storage.LoadCheckpoints(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("failed to load checkpoints: %w", err)
	}

	// Find the target checkpoint
	var targetCheckpoint *Checkpoint
	var checkpointIndex int = -1

	for i, checkpoint := range checkpoints {
		if checkpoint.ID == checkpointID {
			targetCheckpoint = &checkpoint
			checkpointIndex = i
			break
		}
	}

	if targetCheckpoint == nil {
		return nil, fmt.Errorf("checkpoint %s not found for task %s", checkpointID, taskID)
	}

	rm.logger.Info("Rolling back task to checkpoint",
		logging.String("task_id", taskID),
		logging.String("checkpoint_id", checkpointID),
		logging.String("description", targetCheckpoint.Description),
		logging.Time("timestamp", targetCheckpoint.Timestamp),
	)

	// Remove checkpoints after the target checkpoint (if any)
	if checkpointIndex < len(checkpoints)-1 {
		checkpoints = checkpoints[:checkpointIndex+1]
		
		// Update storage (in a real implementation, we would have a method to truncate)
		// For simplicity, we'll delete all and re-save
		if err := rm.storage.DeleteCheckpoints(ctx, taskID); err != nil {
			rm.logger.Warn("Failed to delete old checkpoints during rollback",
				logging.String("task_id", taskID),
				logging.Error(err),
			)
		}

		// Re-save remaining checkpoints
		for _, checkpoint := range checkpoints {
			if err := rm.storage.SaveCheckpoint(ctx, checkpoint); err != nil {
				rm.logger.Warn("Failed to re-save checkpoint during rollback",
					logging.String("task_id", taskID),
					logging.String("checkpoint_id", checkpoint.ID),
					logging.Error(err),
				)
			}
		}
	}

	// Update in-memory cache
	rm.mu.Lock()
	rm.checkpoints[taskID] = checkpoints
	rm.mu.Unlock()

	return targetCheckpoint.State, nil
}

// GetLatestCheckpoint returns the latest checkpoint for a task
func (rm *RollbackManager) GetLatestCheckpoint(ctx context.Context, taskID string) (*Checkpoint, error) {
	checkpoints, err := rm.storage.LoadCheckpoints(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("failed to load checkpoints: %w", err)
	}

	if len(checkpoints) == 0 {
		return nil, fmt.Errorf("no checkpoints found for task %s", taskID)
	}

	return &checkpoints[len(checkpoints)-1], nil
}

// ListCheckpoints returns all checkpoints for a task
func (rm *RollbackManager) ListCheckpoints(ctx context.Context, taskID string) ([]Checkpoint, error) {
	return rm.storage.LoadCheckpoints(ctx, taskID)
}

// CleanupOldCheckpoints removes checkpoints older than the specified duration
func (rm *RollbackManager) CleanupOldCheckpoints(ctx context.Context, olderThan time.Duration) error {
	if err := rm.storage.CleanupOldCheckpoints(ctx, olderThan); err != nil {
		return fmt.Errorf("failed to cleanup old checkpoints: %w", err)
	}

	// Also cleanup in-memory cache
	rm.mu.Lock()
	defer rm.mu.Unlock()

	cutoffTime := time.Now().Add(-olderThan)
	for taskID, checkpoints := range rm.checkpoints {
		// Filter out old checkpoints
		var filtered []Checkpoint
		for _, checkpoint := range checkpoints {
			if checkpoint.Timestamp.After(cutoffTime) {
				filtered = append(filtered, checkpoint)
			}
		}
		rm.checkpoints[taskID] = filtered
		
		// Remove empty entries
		if len(filtered) == 0 {
			delete(rm.checkpoints, taskID)
		}
	}

	return nil
}

// SaveCheckpoint implements RollbackStorage for MemoryRollbackStorage
func (mrs *MemoryRollbackStorage) SaveCheckpoint(ctx context.Context, checkpoint Checkpoint) error {
	mrs.mu.Lock()
	defer mrs.mu.Unlock()

	mrs.checkpoints[checkpoint.TaskID] = append(mrs.checkpoints[checkpoint.TaskID], checkpoint)
	return nil
}

// LoadCheckpoints implements RollbackStorage for MemoryRollbackStorage
func (mrs *MemoryRollbackStorage) LoadCheckpoints(ctx context.Context, taskID string) ([]Checkpoint, error) {
	mrs.mu.RLock()
	defer mrs.mu.RUnlock()

	checkpoints, exists := mrs.checkpoints[taskID]
	if !exists {
		return []Checkpoint{}, nil
	}

	// Return a copy to prevent modification
	result := make([]Checkpoint, len(checkpoints))
	copy(result, checkpoints)
	return result, nil
}

// DeleteCheckpoints implements RollbackStorage for MemoryRollbackStorage
func (mrs *MemoryRollbackStorage) DeleteCheckpoints(ctx context.Context, taskID string) error {
	mrs.mu.Lock()
	defer mrs.mu.Unlock()

	delete(mrs.checkpoints, taskID)
	return nil
}

// CleanupOldCheckpoints implements RollbackStorage for MemoryRollbackStorage
func (mrs *MemoryRollbackStorage) CleanupOldCheckpoints(ctx context.Context, olderThan time.Duration) error {
	mrs.mu.Lock()
	defer mrs.mu.Unlock()

	cutoffTime := time.Now().Add(-olderThan)
	for taskID, checkpoints := range mrs.checkpoints {
		var filtered []Checkpoint
		for _, checkpoint := range checkpoints {
			if checkpoint.Timestamp.After(cutoffTime) {
				filtered = append(filtered, checkpoint)
			}
		}
		mrs.checkpoints[taskID] = filtered
		
		if len(filtered) == 0 {
			delete(mrs.checkpoints, taskID)
		}
	}

	return nil
}

// TaskRecoveryManager manages task recovery after failures
type TaskRecoveryManager struct {
	rollbackManager *RollbackManager
	logger          logging.Logger
}

// NewTaskRecoveryManager creates a new task recovery manager
func NewTaskRecoveryManager(rollbackManager *RollbackManager, logger logging.Logger) *TaskRecoveryManager {
	return &TaskRecoveryManager{
		rollbackManager: rollbackManager,
		logger:          logger,
	}
}

// RecoverTask attempts to recover a failed task
func (trm *TaskRecoveryManager) RecoverTask(ctx context.Context, taskID string, currentState map[string]interface{}) (map[string]interface{}, error) {
	// Try to get the latest checkpoint
	checkpoint, err := trm.rollbackManager.GetLatestCheckpoint(ctx, taskID)
	if err != nil {
		trm.logger.Warn("No checkpoint found for task, cannot recover",
			logging.String("task_id", taskID),
			logging.Error(err),
		)
		return nil, fmt.Errorf("cannot recover task %s: no checkpoint available", taskID)
	}

	trm.logger.Info("Attempting to recover task from checkpoint",
		logging.String("task_id", taskID),
		logging.String("checkpoint_id", checkpoint.ID),
		logging.String("checkpoint_description", checkpoint.Description),
	)

	// Merge current state with checkpoint state
	recoveredState := mergeStates(checkpoint.State, currentState)

	// Create a recovery checkpoint
	recoveryCheckpointID, err := trm.rollbackManager.CreateCheckpoint(ctx, taskID, 
		"Recovery checkpoint after failure",
		recoveredState,
		map[string]interface{}{
			"recovery":      true,
			"original_task": taskID,
			"timestamp":     time.Now(),
		},
	)
	if err != nil {
		trm.logger.Error("Failed to create recovery checkpoint",
			logging.String("task_id", taskID),
			logging.Error(err),
		)
		// Continue anyway with the recovered state
	}

	trm.logger.Info("Task recovery completed",
		logging.String("task_id", taskID),
		logging.String("recovery_checkpoint_id", recoveryCheckpointID),
	)

	return recoveredState, nil
}

// mergeStates merges two state maps, with checkpoint state taking precedence
func mergeStates(checkpointState, currentState map[string]interface{}) map[string]interface{} {
	result := make(map[string]interface{})

	// First, copy current state
	for key, value := range currentState {
		result[key] = value
	}

	// Then, override with checkpoint state (restore important values)
	for key, value := range checkpointState {
		result[key] = value
	}

	return result
}

// CreateTaskState creates a serializable task state
func CreateTaskState(taskID string, status string, progress float64, results interface{}, metadata map[string]interface{}) map[string]interface{} {
	state := map[string]interface{}{
		"task_id":  taskID,
		"status":   status,
		"progress": progress,
		"timestamp": time.Now().Format(time.RFC3339),
	}

	if results != nil {
		state["results"] = results
	}

	if metadata != nil {
		for key, value := range metadata {
			state[key] = value
		}
	}

	return state
}

// SerializeState serializes a state map to JSON
func SerializeState(state map[string]interface{}) ([]byte, error) {
	return json.Marshal(state)
}

// DeserializeState deserializes JSON to a state map
func DeserializeState(data []byte) (map[string]interface{}, error) {
	var state map[string]interface{}
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}
	return state, nil
}

// FileRollbackStorage is a file-based implementation of RollbackStorage
type FileRollbackStorage struct {
	baseDir string
	mu      sync.RWMutex
	logger  logging.Logger
}

// NewFileRollbackStorage creates a new file-based rollback storage
func NewFileRollbackStorage(baseDir string, logger logging.Logger) (*FileRollbackStorage, error) {
	// Create base directory if it doesn't exist
	if err := os.MkdirAll(baseDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create base directory: %w", err)
	}

	return &FileRollbackStorage{
		baseDir: baseDir,
		logger:  logger,
	}, nil
}

// getTaskDir returns the directory path for a task's checkpoints
func (frs *FileRollbackStorage) getTaskDir(taskID string) string {
	// Use first 2 characters of task ID as subdirectory to avoid too many files in one directory
	if len(taskID) >= 2 {
		return filepath.Join(frs.baseDir, taskID[0:2], taskID)
	}
	return filepath.Join(frs.baseDir, taskID)
}

// getCheckpointPath returns the file path for a checkpoint
func (frs *FileRollbackStorage) getCheckpointPath(taskID, checkpointID string) string {
	taskDir := frs.getTaskDir(taskID)
	return filepath.Join(taskDir, checkpointID+".json")
}

// SaveCheckpoint saves a checkpoint to disk
func (frs *FileRollbackStorage) SaveCheckpoint(ctx context.Context, checkpoint Checkpoint) error {
	frs.mu.Lock()
	defer frs.mu.Unlock()

	// Create task directory
	taskDir := frs.getTaskDir(checkpoint.TaskID)
	if err := os.MkdirAll(taskDir, 0755); err != nil {
		return fmt.Errorf("failed to create task directory: %w", err)
	}

	// Serialize checkpoint
	data, err := json.MarshalIndent(checkpoint, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal checkpoint: %w", err)
	}

	// Write to file
	filePath := frs.getCheckpointPath(checkpoint.TaskID, checkpoint.ID)
	if err := os.WriteFile(filePath, data, 0644); err != nil {
		return fmt.Errorf("failed to write checkpoint file: %w", err)
	}

	frs.logger.Debug("Checkpoint saved to file",
		logging.String("task_id", checkpoint.TaskID),
		logging.String("checkpoint_id", checkpoint.ID),
		logging.String("file_path", filePath),
	)

	return nil
}

// LoadCheckpoints loads all checkpoints for a task from disk
func (frs *FileRollbackStorage) LoadCheckpoints(ctx context.Context, taskID string) ([]Checkpoint, error) {
	frs.mu.RLock()
	defer frs.mu.RUnlock()

	taskDir := frs.getTaskDir(taskID)

	// Check if directory exists
	if _, err := os.Stat(taskDir); os.IsNotExist(err) {
		return []Checkpoint{}, nil
	}

	// Read all checkpoint files
	files, err := os.ReadDir(taskDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read task directory: %w", err)
	}

	var checkpoints []Checkpoint
	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}

		filePath := filepath.Join(taskDir, file.Name())
		data, err := os.ReadFile(filePath)
		if err != nil {
			frs.logger.Warn("Failed to read checkpoint file",
				logging.String("file_path", filePath),
				logging.Error(err),
			)
			continue
		}

		var checkpoint Checkpoint
		if err := json.Unmarshal(data, &checkpoint); err != nil {
			frs.logger.Warn("Failed to unmarshal checkpoint",
				logging.String("file_path", filePath),
				logging.Error(err),
			)
			continue
		}

		checkpoints = append(checkpoints, checkpoint)
	}

	// Sort checkpoints by timestamp
	sort.Slice(checkpoints, func(i, j int) bool {
		return checkpoints[i].Timestamp.Before(checkpoints[j].Timestamp)
	})

	return checkpoints, nil
}

// DeleteCheckpoints deletes all checkpoints for a task
func (frs *FileRollbackStorage) DeleteCheckpoints(ctx context.Context, taskID string) error {
	frs.mu.Lock()
	defer frs.mu.Unlock()

	taskDir := frs.getTaskDir(taskID)

	// Check if directory exists
	if _, err := os.Stat(taskDir); os.IsNotExist(err) {
		return nil
	}

	// Remove directory and all its contents
	if err := os.RemoveAll(taskDir); err != nil {
		return fmt.Errorf("failed to delete task directory: %w", err)
	}

	frs.logger.Debug("Checkpoints deleted",
		logging.String("task_id", taskID),
		logging.String("task_dir", taskDir),
	)

	return nil
}

// CleanupOldCheckpoints deletes checkpoints older than the specified duration
func (frs *FileRollbackStorage) CleanupOldCheckpoints(ctx context.Context, olderThan time.Duration) error {
	frs.mu.Lock()
	defer frs.mu.Unlock()

	cutoffTime := time.Now().Add(-olderThan)

	// Walk through all task directories
	entries, err := os.ReadDir(frs.baseDir)
	if err != nil {
		return fmt.Errorf("failed to read base directory: %w", err)
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		subDir := filepath.Join(frs.baseDir, entry.Name())
		subEntries, err := os.ReadDir(subDir)
		if err != nil {
			frs.logger.Warn("Failed to read subdirectory",
				logging.String("subdirectory", subDir),
				logging.Error(err),
			)
			continue
		}

		for _, subEntry := range subEntries {
			if !subEntry.IsDir() {
				continue
			}

			taskDir := filepath.Join(subDir, subEntry.Name())
			frs.cleanupTaskCheckpoints(taskDir, cutoffTime)
		}
	}

	return nil
}

// cleanupTaskCheckpoints cleans up old checkpoints for a specific task
func (frs *FileRollbackStorage) cleanupTaskCheckpoints(taskDir string, cutoffTime time.Time) {
	files, err := os.ReadDir(taskDir)
	if err != nil {
		frs.logger.Warn("Failed to read task directory",
			logging.String("task_dir", taskDir),
			logging.Error(err),
		)
		return
	}

	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}

		filePath := filepath.Join(taskDir, file.Name())
		data, err := os.ReadFile(filePath)
		if err != nil {
			continue
		}

		var checkpoint Checkpoint
		if err := json.Unmarshal(data, &checkpoint); err != nil {
			continue
		}

		if checkpoint.Timestamp.Before(cutoffTime) {
			if err := os.Remove(filePath); err != nil {
				frs.logger.Warn("Failed to delete old checkpoint file",
					logging.String("file_path", filePath),
					logging.Error(err),
				)
			} else {
				frs.logger.Debug("Deleted old checkpoint",
					logging.String("task_id", checkpoint.TaskID),
					logging.String("checkpoint_id", checkpoint.ID),
					logging.Time("timestamp", checkpoint.Timestamp),
				)
			}
		}
	}

	// Remove empty task directory
	if entries, _ := os.ReadDir(taskDir); len(entries) == 0 {
		os.Remove(taskDir)
	}
}

// RecoveryStrategy defines different recovery strategies
type RecoveryStrategy string

const (
	// RecoveryStrategyLatestCheckpoint recovers to the latest checkpoint
	RecoveryStrategyLatestCheckpoint RecoveryStrategy = "latest_checkpoint"
	
	// RecoveryStrategySpecificCheckpoint recovers to a specific checkpoint
	RecoveryStrategySpecificCheckpoint RecoveryStrategy = "specific_checkpoint"
	
	// RecoveryStrategyMergeStates merges checkpoint state with current state
	RecoveryStrategyMergeStates RecoveryStrategy = "merge_states"
	
	// RecoveryStrategyRetryFromStart retries the task from the beginning
	RecoveryStrategyRetryFromStart RecoveryStrategy = "retry_from_start"
)

// RecoveryPolicy defines a recovery policy
type RecoveryPolicy struct {
	Strategy          RecoveryStrategy `json:"strategy"`
	CheckpointID      string           `json:"checkpoint_id,omitempty"`
	MaxRetries        int              `json:"max_retries"`
	RetryDelay        time.Duration    `json:"retry_delay"`
	AutoRecover       bool             `json:"auto_recover"`
	NotificationLevel string           `json:"notification_level"` // "info", "warning", "error"
}

// DefaultRecoveryPolicy returns the default recovery policy
func DefaultRecoveryPolicy() RecoveryPolicy {
	return RecoveryPolicy{
		Strategy:          RecoveryStrategyLatestCheckpoint,
		MaxRetries:        3,
		RetryDelay:        5 * time.Second,
		AutoRecover:       true,
		NotificationLevel: "warning",
	}
}

// EnhancedTaskRecoveryManager provides enhanced recovery with policies
type EnhancedTaskRecoveryManager struct {
	rollbackManager *RollbackManager
	logger          logging.Logger
	policy          RecoveryPolicy
	metrics         *monitoring.Metrics
}

// NewEnhancedTaskRecoveryManager creates a new enhanced task recovery manager
func NewEnhancedTaskRecoveryManager(rollbackManager *RollbackManager, logger logging.Logger, policy RecoveryPolicy, metrics *monitoring.Metrics) *EnhancedTaskRecoveryManager {
	if metrics == nil {
		// Create a dummy metrics instance if none provided
		metrics = monitoring.NewMetrics("recovery", "manager")
	}

	return &EnhancedTaskRecoveryManager{
		rollbackManager: rollbackManager,
		logger:          logger,
		policy:          policy,
		metrics:         metrics,
	}
}

// RecoverTaskWithPolicy recovers a task using the configured policy
func (etrm *EnhancedTaskRecoveryManager) RecoverTaskWithPolicy(ctx context.Context, taskID string, currentState map[string]interface{}, errorDetails map[string]interface{}) (map[string]interface{}, error) {
	startTime := time.Now()
	
	etrm.logger.Info("Starting task recovery with policy",
		logging.String("task_id", taskID),
		logging.String("strategy", string(etrm.policy.Strategy)),
		logging.Bool("auto_recover", etrm.policy.AutoRecover),
	)

	// Record recovery attempt using error metric
	etrm.metrics.RecordError("recovery_attempt", "task_recovery", "info")

	var recoveredState map[string]interface{}
	var err error

	switch etrm.policy.Strategy {
	case RecoveryStrategyLatestCheckpoint:
		recoveredState, err = etrm.recoverToLatestCheckpoint(ctx, taskID, currentState)
	case RecoveryStrategySpecificCheckpoint:
		recoveredState, err = etrm.recoverToSpecificCheckpoint(ctx, taskID, currentState, etrm.policy.CheckpointID)
	case RecoveryStrategyMergeStates:
		recoveredState, err = etrm.recoverByMergingStates(ctx, taskID, currentState)
	case RecoveryStrategyRetryFromStart:
		recoveredState, err = etrm.recoverByRetryingFromStart(ctx, taskID, currentState)
	default:
		err = fmt.Errorf("unknown recovery strategy: %s", etrm.policy.Strategy)
	}

	// Record recovery result
	duration := time.Since(startTime)
	if err != nil {
		etrm.metrics.RecordError("recovery_failure", "task_recovery", "error")
		etrm.logger.Error("Task recovery failed",
			logging.String("task_id", taskID),
			logging.String("strategy", string(etrm.policy.Strategy)),
			logging.Error(err),
			logging.Duration("duration", duration),
		)
	} else {
		// Record successful recovery as a task completion
		etrm.metrics.RecordTask("recovery", "completed", string(etrm.policy.Strategy), duration)
		etrm.logger.Info("Task recovery completed successfully",
			logging.String("task_id", taskID),
			logging.String("strategy", string(etrm.policy.Strategy)),
			logging.Duration("duration", duration),
		)
	}

	return recoveredState, err
}

// recoverToLatestCheckpoint recovers to the latest checkpoint
func (etrm *EnhancedTaskRecoveryManager) recoverToLatestCheckpoint(ctx context.Context, taskID string, currentState map[string]interface{}) (map[string]interface{}, error) {
	checkpoint, err := etrm.rollbackManager.GetLatestCheckpoint(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("failed to get latest checkpoint: %w", err)
	}

	etrm.logger.Info("Recovering to latest checkpoint",
		logging.String("task_id", taskID),
		logging.String("checkpoint_id", checkpoint.ID),
		logging.String("description", checkpoint.Description),
	)

	return checkpoint.State, nil
}

// recoverToSpecificCheckpoint recovers to a specific checkpoint
func (etrm *EnhancedTaskRecoveryManager) recoverToSpecificCheckpoint(ctx context.Context, taskID string, currentState map[string]interface{}, checkpointID string) (map[string]interface{}, error) {
	if checkpointID == "" {
		return nil, fmt.Errorf("checkpoint ID is required for specific checkpoint recovery")
	}

	state, err := etrm.rollbackManager.RollbackToCheckpoint(ctx, taskID, checkpointID)
	if err != nil {
		return nil, fmt.Errorf("failed to rollback to checkpoint %s: %w", checkpointID, err)
	}

	etrm.logger.Info("Recovered to specific checkpoint",
		logging.String("task_id", taskID),
		logging.String("checkpoint_id", checkpointID),
	)

	return state, nil
}

// recoverByMergingStates merges checkpoint state with current state
func (etrm *EnhancedTaskRecoveryManager) recoverByMergingStates(ctx context.Context, taskID string, currentState map[string]interface{}) (map[string]interface{}, error) {
	// This is similar to the existing RecoverTask method
	recoveryManager := NewTaskRecoveryManager(etrm.rollbackManager, etrm.logger)
	return recoveryManager.RecoverTask(ctx, taskID, currentState)
}

// recoverByRetryingFromStart retries the task from the beginning
func (etrm *EnhancedTaskRecoveryManager) recoverByRetryingFromStart(ctx context.Context, taskID string, currentState map[string]interface{}) (map[string]interface{}, error) {
	// Get the first checkpoint
	checkpoints, err := etrm.rollbackManager.ListCheckpoints(ctx, taskID)
	if err != nil {
		return nil, fmt.Errorf("failed to list checkpoints: %w", err)
	}

	if len(checkpoints) == 0 {
		return nil, fmt.Errorf("no checkpoints available for retry from start")
	}

	firstCheckpoint := checkpoints[0]
	
	etrm.logger.Info("Retrying task from start using first checkpoint",
		logging.String("task_id", taskID),
		logging.String("checkpoint_id", firstCheckpoint.ID),
		logging.String("description", firstCheckpoint.Description),
	)

	return firstCheckpoint.State, nil
}

// ShouldAttemptRecovery determines if recovery should be attempted based on error type
func (etrm *EnhancedTaskRecoveryManager) ShouldAttemptRecovery(errorType string, retryCount int) bool {
	if !etrm.policy.AutoRecover {
		return false
	}

	if retryCount >= etrm.policy.MaxRetries {
		return false
	}

	// List of recoverable error types
	recoverableErrors := map[string]bool{
		"timeout":           true,
		"network_error":     true,
		"temporary_failure": true,
		"resource_exhausted": true,
		"deadline_exceeded": true,
	}

	return recoverableErrors[errorType]
}

// GetRetryDelay returns the delay before next retry attempt
func (etrm *EnhancedTaskRecoveryManager) GetRetryDelay(retryCount int) time.Duration {
	// Exponential backoff with jitter
	baseDelay := etrm.policy.RetryDelay
	exponentialDelay := time.Duration(math.Pow(2, float64(retryCount))) * baseDelay
	
	// Add jitter (±20%)
	jitter := (rand.Float64()*0.4 - 0.2) * float64(exponentialDelay)
	
	delay := exponentialDelay + time.Duration(jitter)
	
	// Cap at 5 minutes
	maxDelay := 5 * time.Minute
	if delay > maxDelay {
		delay = maxDelay
	}
	
	return delay
}