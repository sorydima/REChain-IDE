package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"rechain-ide/shared/logging"
)

// RealTimeConfigManager provides real-time configuration management
type RealTimeConfigManager struct {
	config        *Config
	logger        logging.Logger
	watchers      map[string][]ConfigChangeHandler
	fileWatchers  map[string]*fileWatcher
	mu            sync.RWMutex
	ctx           context.Context
	cancel        context.CancelFunc
	notifyChan    chan ConfigChangeEvent
	validation    ConfigValidation
	versioning    ConfigVersioning
	distributed   bool
	clusterNodes  map[string]bool
}

// ConfigChangeEvent represents a configuration change event
type ConfigChangeEvent struct {
	Key      string      `json:"key"`
	OldValue interface{} `json:"old_value,omitempty"`
	NewValue interface{} `json:"new_value"`
	Source   string      `json:"source"`
	Timestamp time.Time  `json:"timestamp"`
	Version  int         `json:"version,omitempty"`
}

// ConfigChangeHandler handles configuration change events
type ConfigChangeHandler func(event ConfigChangeEvent) error

// ConfigValidation provides configuration validation
type ConfigValidation struct {
	schemas map[string]interface{}
	mu      sync.RWMutex
}

// ConfigVersioning provides configuration versioning
type ConfigVersioning struct {
	versions map[string][]ConfigVersion
	mu       sync.RWMutex
}

// ConfigVersion represents a configuration version
type ConfigVersion struct {
	Version   int                    `json:"version"`
	Data      map[string]interface{} `json:"data"`
	Timestamp time.Time              `json:"timestamp"`
	Author    string                 `json:"author,omitempty"`
	Comment   string                 `json:"comment,omitempty"`
}

// fileWatcher watches a file for changes
type fileWatcher struct {
	path     string
	lastMod  time.Time
	checksum string
	interval time.Duration
	stopChan chan struct{}
}

// NewRealTimeConfigManager creates a new real-time configuration manager
func NewRealTimeConfigManager(config *Config, logger logging.Logger) *RealTimeConfigManager {
	ctx, cancel := context.WithCancel(context.Background())
	
	manager := &RealTimeConfigManager{
		config:       config,
		logger:       logger,
		watchers:     make(map[string][]ConfigChangeHandler),
		fileWatchers: make(map[string]*fileWatcher),
		ctx:          ctx,
		cancel:       cancel,
		notifyChan:   make(chan ConfigChangeEvent, 100),
		validation: ConfigValidation{
			schemas: make(map[string]interface{}),
		},
		versioning: ConfigVersioning{
			versions: make(map[string][]ConfigVersion),
		},
		clusterNodes: make(map[string]bool),
	}
	
	// Start event processor
	go manager.eventProcessor()
	
	// Register default watcher for all changes
	config.Watch(func(key string, oldVal, newVal interface{}) {
		manager.notifyChan <- ConfigChangeEvent{
			Key:       key,
			OldValue:  oldVal,
			NewValue:  newVal,
			Source:    "internal",
			Timestamp: time.Now(),
		}
	})
	
	return manager
}

// WatchFile watches a configuration file for changes
func (rt *RealTimeConfigManager) WatchFile(filePath string, interval time.Duration) error {
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return fmt.Errorf("failed to get absolute path: %w", err)
	}
	
	rt.mu.Lock()
	defer rt.mu.Unlock()
	
	// Check if already watching
	if _, exists := rt.fileWatchers[absPath]; exists {
		return errors.New("file already being watched")
	}
	
	// Create file watcher
	watcher := &fileWatcher{
		path:     absPath,
		interval: interval,
		stopChan: make(chan struct{}),
	}
	
	// Get initial file info
	if err := watcher.updateFileInfo(); err != nil {
		return fmt.Errorf("failed to get file info: %w", err)
	}
	
	rt.fileWatchers[absPath] = watcher
	
	// Start watching
	go rt.watchFile(watcher)
	
	rt.logger.Info("Started watching configuration file",
		logging.String("path", absPath),
		logging.Duration("interval", interval),
	)
	
	return nil
}

// UnwatchFile stops watching a configuration file
func (rt *RealTimeConfigManager) UnwatchFile(filePath string) error {
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return fmt.Errorf("failed to get absolute path: %w", err)
	}
	
	rt.mu.Lock()
	defer rt.mu.Unlock()
	
	watcher, exists := rt.fileWatchers[absPath]
	if !exists {
		return errors.New("file not being watched")
	}
	
	// Stop watcher
	close(watcher.stopChan)
	delete(rt.fileWatchers, absPath)
	
	rt.logger.Info("Stopped watching configuration file",
		logging.String("path", absPath),
	)
	
	return nil
}

// RegisterChangeHandler registers a handler for configuration changes
func (rt *RealTimeConfigManager) RegisterChangeHandler(keyPattern string, handler ConfigChangeHandler) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	
	rt.watchers[keyPattern] = append(rt.watchers[keyPattern], handler)
	
	rt.logger.Debug("Registered configuration change handler",
		logging.String("pattern", keyPattern),
	)
}

// SetWithValidation sets a configuration value with validation
func (rt *RealTimeConfigManager) SetWithValidation(key string, value interface{}, source string) error {
	// Validate if schema exists
	if err := rt.validate(key, value); err != nil {
		return fmt.Errorf("validation failed: %w", err)
	}
	
	// Get old value (not used directly but Set will trigger callbacks with old value)
	_ = rt.config.Get(key)
	
	// Set new value
	rt.config.Set(key, value)
	
	// Create version if needed
	if rt.shouldVersion(key) {
		if err := rt.createVersion(key, value, source); err != nil {
			rt.logger.Warn("Failed to create configuration version",
				logging.String("key", key),
				logging.String("error", err.Error()),
			)
		}
	}
	
	// Notify via channel (already handled by the Watch callback registered in constructor)
	
	return nil
}

// GetWithDefault gets a configuration value with a default
func (rt *RealTimeConfigManager) GetWithDefault(key string, defaultValue interface{}) interface{} {
	val := rt.config.Get(key)
	if val == nil {
		return defaultValue
	}
	return val
}

// GetAll returns all configuration as a map
func (rt *RealTimeConfigManager) GetAll() map[string]interface{} {
	return rt.config.All()
}

// ReloadFromFile reloads configuration from a file
func (rt *RealTimeConfigManager) ReloadFromFile(filePath string) error {
	rt.config.SetConfigFile(filePath)
	if err := rt.config.Reload(); err != nil {
		return fmt.Errorf("failed to reload configuration: %w", err)
	}
	
	rt.logger.Info("Reloaded configuration from file",
		logging.String("path", filePath),
	)
	
	return nil
}

// AddValidationSchema adds a validation schema for a configuration key
func (rt *RealTimeConfigManager) AddValidationSchema(key string, schema interface{}) {
	rt.validation.mu.Lock()
	defer rt.validation.mu.Unlock()
	
	rt.validation.schemas[key] = schema
	
	rt.logger.Debug("Added validation schema",
		logging.String("key", key),
	)
}

// EnableDistributed enables distributed configuration management
func (rt *RealTimeConfigManager) EnableDistributed(nodes []string) {
	rt.mu.Lock()
	defer rt.mu.Unlock()
	
	rt.distributed = true
	for _, node := range nodes {
		rt.clusterNodes[node] = true
	}
	
	rt.logger.Info("Enabled distributed configuration management",
		logging.Int("node_count", len(nodes)),
	)
}

// GetVersionHistory returns version history for a configuration key
func (rt *RealTimeConfigManager) GetVersionHistory(key string) []ConfigVersion {
	rt.versioning.mu.RLock()
	defer rt.versioning.mu.RUnlock()
	
	return rt.versioning.versions[key]
}

// RollbackToVersion rolls back configuration to a specific version
func (rt *RealTimeConfigManager) RollbackToVersion(key string, version int) error {
	rt.versioning.mu.RLock()
	versions, exists := rt.versioning.versions[key]
	rt.versioning.mu.RUnlock()
	
	if !exists {
		return errors.New("no version history found for key")
	}
	
	// Find the version
	var targetVersion *ConfigVersion
	for i := len(versions) - 1; i >= 0; i-- {
		if versions[i].Version == version {
			targetVersion = &versions[i]
			break
		}
	}
	
	if targetVersion == nil {
		return fmt.Errorf("version %d not found", version)
	}
	
	// Apply the version
	for k, v := range targetVersion.Data {
		rt.config.Set(k, v)
	}
	
	rt.logger.Info("Rolled back configuration to version",
		logging.String("key", key),
		logging.Int("version", version),
	)
	
	return nil
}

// Shutdown shuts down the real-time configuration manager
func (rt *RealTimeConfigManager) Shutdown() {
	rt.cancel()
	
	// Stop all file watchers
	rt.mu.Lock()
	for path, watcher := range rt.fileWatchers {
		close(watcher.stopChan)
		delete(rt.fileWatchers, path)
	}
	rt.mu.Unlock()
	
	close(rt.notifyChan)
	
	rt.logger.Info("Real-time configuration manager shutdown")
}

// Private methods

func (rt *RealTimeConfigManager) eventProcessor() {
	for {
		select {
		case event, ok := <-rt.notifyChan:
			if !ok {
				return
			}
			rt.processEvent(event)
		case <-rt.ctx.Done():
			return
		}
	}
}

func (rt *RealTimeConfigManager) processEvent(event ConfigChangeEvent) {
	rt.mu.RLock()
	defer rt.mu.RUnlock()
	
	// Notify pattern-based watchers
	for pattern, handlers := range rt.watchers {
		if rt.matchesPattern(event.Key, pattern) {
			for _, handler := range handlers {
				if err := handler(event); err != nil {
					rt.logger.Error("Configuration change handler failed",
						logging.String("key", event.Key),
						logging.String("pattern", pattern),
						logging.String("error", err.Error()),
					)
				}
			}
		}
	}
	
	// Log the change
	rt.logger.Info("Configuration changed",
		logging.String("key", event.Key),
		logging.String("source", event.Source),
		logging.Any("old_value", event.OldValue),
		logging.Any("new_value", event.NewValue),
	)
}

func (rt *RealTimeConfigManager) watchFile(watcher *fileWatcher) {
	ticker := time.NewTicker(watcher.interval)
	defer ticker.Stop()
	
	for {
		select {
		case <-ticker.C:
			if changed, err := watcher.checkForChanges(); err != nil {
				rt.logger.Error("Failed to check file for changes",
					logging.String("path", watcher.path),
					logging.String("error", err.Error()),
				)
			} else if changed {
				rt.logger.Info("Configuration file changed, reloading",
					logging.String("path", watcher.path),
				)
				
				if err := rt.ReloadFromFile(watcher.path); err != nil {
					rt.logger.Error("Failed to reload configuration file",
						logging.String("path", watcher.path),
						logging.String("error", err.Error()),
					)
				}
			}
		case <-watcher.stopChan:
			return
		case <-rt.ctx.Done():
			return
		}
	}
}

func (rt *RealTimeConfigManager) validate(key string, value interface{}) error {
	rt.validation.mu.RLock()
	schema, exists := rt.validation.schemas[key]
	rt.validation.mu.RUnlock()
	
	if !exists {
		// No schema defined, validation passes
		return nil
	}
	
	// Simple validation based on schema type
	// In a real implementation, you would use JSON Schema or similar
	switch s := schema.(type) {
	case string:
		// Type validation
		expectedType := s
		actualType := fmt.Sprintf("%T", value)
		
		switch expectedType {
		case "string":
			if _, ok := value.(string); !ok {
				return fmt.Errorf("expected string, got %s", actualType)
			}
		case "int":
			if _, ok := value.(int); !ok {
				return fmt.Errorf("expected int, got %s", actualType)
			}
		case "bool":
			if _, ok := value.(bool); !ok {
				return fmt.Errorf("expected bool, got %s", actualType)
			}
		case "float64":
			if _, ok := value.(float64); !ok {
				return fmt.Errorf("expected float64, got %s", actualType)
			}
		}
	case map[string]interface{}:
		// Complex schema validation (simplified)
		// In a real implementation, you would validate against JSON Schema
		rt.logger.Debug("Complex schema validation not implemented",
			logging.String("key", key),
		)
	}
	
	return nil
}

func (rt *RealTimeConfigManager) shouldVersion(key string) bool {
	// Version important configuration keys
	importantKeys := []string{
		"server.",
		"database.",
		"cache.",
		"auth.",
		"security.",
		"logging.",
	}
	
	for _, importantKey := range importantKeys {
		if strings.HasPrefix(key, importantKey) {
			return true
		}
	}
	
	return false
}

func (rt *RealTimeConfigManager) createVersion(key string, value interface{}, source string) error {
	rt.versioning.mu.Lock()
	defer rt.versioning.mu.Unlock()
	
	versions := rt.versioning.versions[key]
	newVersion := len(versions) + 1
	
	// Get all configuration data for this key pattern
	configData := make(map[string]interface{})
	allConfig := rt.config.All()
	
	// Extract relevant configuration based on key pattern
	prefix := key
	if idx := strings.LastIndex(key, "."); idx != -1 {
		prefix = key[:idx+1]
	}
	
	for k, v := range allConfig {
		if strings.HasPrefix(k, prefix) {
			configData[k] = v
		}
	}
	
	version := ConfigVersion{
		Version:   newVersion,
		Data:      configData,
		Timestamp: time.Now(),
		Author:    source,
		Comment:   fmt.Sprintf("Change to %s", key),
	}
	
	rt.versioning.versions[key] = append(versions, version)
	
	rt.logger.Debug("Created configuration version",
		logging.String("key", key),
		logging.Int("version", newVersion),
	)
	
	return nil
}

func (rt *RealTimeConfigManager) matchesPattern(key, pattern string) bool {
	if pattern == "*" {
		return true
	}
	
	if strings.HasSuffix(pattern, "*") {
		prefix := strings.TrimSuffix(pattern, "*")
		return strings.HasPrefix(key, prefix)
	}
	
	return key == pattern
}

// fileWatcher methods

func (fw *fileWatcher) updateFileInfo() error {
	info, err := os.Stat(fw.path)
	if err != nil {
		return err
	}
	
	fw.lastMod = info.ModTime()
	
	// Calculate simple checksum (file size + mod time)
	data, err := os.ReadFile(fw.path)
	if err != nil {
		return err
	}
	
	// Simple checksum - in production, use proper hash
	fw.checksum = fmt.Sprintf("%d-%d", len(data), info.ModTime().UnixNano())
	
	return nil
}

func (fw *fileWatcher) checkForChanges() (bool, error) {
	info, err := os.Stat(fw.path)
	if err != nil {
		return false, err
	}
	
	// Check modification time
	if info.ModTime().After(fw.lastMod) {
		// Update file info
		if err := fw.updateFileInfo(); err != nil {
			return false, err
		}
		return true, nil
	}
	
	return false, nil
}

// Helper functions

// DefaultRealTimeConfig creates a default real-time configuration manager
func DefaultRealTimeConfig(logger logging.Logger) *RealTimeConfigManager {
	config := New()
	if err := config.Load(); err != nil {
		logger.Warn("Failed to load default configuration",
			logging.String("error", err.Error()),
		)
	}
	
	return NewRealTimeConfigManager(config, logger)
}

// MarshalEvent marshals a configuration change event to JSON
func (e ConfigChangeEvent) MarshalJSON() ([]byte, error) {
	type Alias ConfigChangeEvent
	return json.Marshal(&struct {
		Timestamp string `json:"timestamp"`
		*Alias
	}{
		Timestamp: e.Timestamp.Format(time.RFC3339),
		Alias:     (*Alias)(&e),
	})
}