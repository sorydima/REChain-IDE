package config

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"rechain-ide/shared/logging"
)

// MockLogger is a mock logger for testing
type MockLogger struct {
	infos  []string
	errors []string
	warns  []string
}

func (m *MockLogger) Debug(msg string, fields ...logging.Field) {}
func (m *MockLogger) Info(msg string, fields ...logging.Field) {
	m.infos = append(m.infos, msg)
}
func (m *MockLogger) Warn(msg string, fields ...logging.Field) {
	m.warns = append(m.warns, msg)
}
func (m *MockLogger) Error(msg string, fields ...logging.Field) {
	m.errors = append(m.errors, msg)
}
func (m *MockLogger) Fatal(msg string, fields ...logging.Field) {
	panic(msg)
}
func (m *MockLogger) Panic(msg string, fields ...logging.Field) {
	panic(msg)
}
func (m *MockLogger) With(fields ...logging.Field) logging.Logger {
	return m
}
func (m *MockLogger) SetLevel(level logging.LogLevel) {}

func TestNewRealTimeConfigManager(t *testing.T) {
	logger := &MockLogger{}
	config := New()
	
	rt := NewRealTimeConfigManager(config, logger)
	defer rt.Shutdown()
	
	if rt == nil {
		t.Fatal("Expected RealTimeConfigManager to be created")
	}
	
	if rt.config != config {
		t.Error("Expected config to be set")
	}
}

func TestRealTimeConfigManager_SetWithValidation(t *testing.T) {
	logger := &MockLogger{}
	config := New()
	
	rt := NewRealTimeConfigManager(config, logger)
	defer rt.Shutdown()
	
	// Test setting without validation schema
	err := rt.SetWithValidation("test.key", "test value", "test")
	if err != nil {
		t.Errorf("Unexpected error setting value: %v", err)
	}
	
	val := config.Get("test.key")
	if val != "test value" {
		t.Errorf("Expected value 'test value', got '%v'", val)
	}
	
	// Test setting with validation schema
	rt.AddValidationSchema("validated.key", "string")
	
	err = rt.SetWithValidation("validated.key", "valid string", "test")
	if err != nil {
		t.Errorf("Unexpected error setting validated value: %v", err)
	}
	
	// Test validation failure
	err = rt.SetWithValidation("validated.key", 123, "test")
	if err == nil {
		t.Error("Expected validation error for wrong type")
	}
}

func TestRealTimeConfigManager_GetWithDefault(t *testing.T) {
	logger := &MockLogger{}
	config := New()
	
	rt := NewRealTimeConfigManager(config, logger)
	defer rt.Shutdown()
	
	// Set a value
	config.Set("existing.key", "existing value")
	
	// Test getting existing value
	val := rt.GetWithDefault("existing.key", "default")
	if val != "existing value" {
		t.Errorf("Expected existing value, got '%v'", val)
	}
	
	// Test getting non-existent value with default
	val = rt.GetWithDefault("nonexistent.key", "default value")
	if val != "default value" {
		t.Errorf("Expected default value, got '%v'", val)
	}
}

func TestRealTimeConfigManager_RegisterChangeHandler(t *testing.T) {
	logger := &MockLogger{}
	config := New()
	
	rt := NewRealTimeConfigManager(config, logger)
	defer rt.Shutdown()
	
	// Create a channel to receive events
	eventChan := make(chan ConfigChangeEvent, 1)
	
	// Register handler
	rt.RegisterChangeHandler("test.*", func(event ConfigChangeEvent) error {
		eventChan <- event
		return nil
	})
	
	// Set a value that matches the pattern
	config.Set("test.key", "test value")
	
	// Wait for event
	select {
	case event := <-eventChan:
		if event.Key != "test.key" {
			t.Errorf("Expected key 'test.key', got '%s'", event.Key)
		}
		if event.NewValue != "test value" {
			t.Errorf("Expected value 'test value', got '%v'", event.NewValue)
		}
	case <-time.After(1 * time.Second):
		t.Error("Timeout waiting for configuration change event")
	}
}

func TestRealTimeConfigManager_WatchFile(t *testing.T) {
	logger := &MockLogger{}
	config := New()
	
	rt := NewRealTimeConfigManager(config, logger)
	defer rt.Shutdown()
	
	// Create a temporary config file
	tempDir := t.TempDir()
	configFile := filepath.Join(tempDir, "config.yaml")
	
	// Write initial config
	configData := `test:
  key: initial value
  another: value`
	
	if err := os.WriteFile(configFile, []byte(configData), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}
	
	// Watch the file
	err := rt.WatchFile(configFile, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("Failed to watch file: %v", err)
	}
	
	// Wait a bit for watcher to start
	time.Sleep(200 * time.Millisecond)
	
	// Unwatch the file
	err = rt.UnwatchFile(configFile)
	if err != nil {
		t.Errorf("Failed to unwatch file: %v", err)
	}
}

func TestRealTimeConfigManager_GetAll(t *testing.T) {
	logger := &MockLogger{}
	config := New()
	
	rt := NewRealTimeConfigManager(config, logger)
	defer rt.Shutdown()
	
	// Set some values
	config.Set("key1", "value1")
	config.Set("key2", 123)
	config.Set("nested.key", "nested value")
	
	// Get all configuration
	allConfig := rt.GetAll()
	
	if len(allConfig) != 3 {
		t.Errorf("Expected 3 configuration items, got %d", len(allConfig))
	}
	
	if allConfig["key1"] != "value1" {
		t.Errorf("Expected key1='value1', got '%v'", allConfig["key1"])
	}
	
	if allConfig["key2"] != 123 {
		t.Errorf("Expected key2=123, got '%v'", allConfig["key2"])
	}
	
	if allConfig["nested.key"] != "nested value" {
		t.Errorf("Expected nested.key='nested value', got '%v'", allConfig["nested.key"])
	}
}

func TestRealTimeConfigManager_Versioning(t *testing.T) {
	logger := &MockLogger{}
	config := New()
	
	rt := NewRealTimeConfigManager(config, logger)
	defer rt.Shutdown()
	
	// Set a value that should be versioned
	err := rt.SetWithValidation("server.port", 8080, "test")
	if err != nil {
		t.Fatalf("Failed to set value: %v", err)
	}
	
	// Check version history
	history := rt.GetVersionHistory("server.port")
	if len(history) == 0 {
		t.Error("Expected version history for server.port")
	}
	
	// Update the value
	err = rt.SetWithValidation("server.port", 9090, "test")
	if err != nil {
		t.Fatalf("Failed to update value: %v", err)
	}
	
	// Check updated history
	history = rt.GetVersionHistory("server.port")
	if len(history) != 2 {
		t.Errorf("Expected 2 versions, got %d", len(history))
	}
	
	// Check version numbers
	if history[0].Version != 1 {
		t.Errorf("Expected version 1, got %d", history[0].Version)
	}
	
	if history[1].Version != 2 {
		t.Errorf("Expected version 2, got %d", history[1].Version)
	}
	
	// Check version data
	if history[0].Data["server.port"] != 8080 {
		t.Errorf("Expected version 1 data to have port 8080, got %v", history[0].Data["server.port"])
	}
	
	if history[1].Data["server.port"] != 9090 {
		t.Errorf("Expected version 2 data to have port 9090, got %v", history[1].Data["server.port"])
	}
}

func TestRealTimeConfigManager_RollbackToVersion(t *testing.T) {
	logger := &MockLogger{}
	config := New()
	
	rt := NewRealTimeConfigManager(config, logger)
	defer rt.Shutdown()
	
	// Set initial value
	err := rt.SetWithValidation("database.host", "localhost", "test")
	if err != nil {
		t.Fatalf("Failed to set initial value: %v", err)
	}
	
	// Update value
	err = rt.SetWithValidation("database.host", "remote-host", "test")
	if err != nil {
		t.Fatalf("Failed to update value: %v", err)
	}
	
	// Rollback to version 1
	err = rt.RollbackToVersion("database.host", 1)
	if err != nil {
		t.Fatalf("Failed to rollback: %v", err)
	}
	
	// Check that value was rolled back
	val := config.Get("database.host")
	if val != "localhost" {
		t.Errorf("Expected 'localhost' after rollback, got '%v'", val)
	}
}

func TestRealTimeConfigManager_EnableDistributed(t *testing.T) {
	logger := &MockLogger{}
	config := New()
	
	rt := NewRealTimeConfigManager(config, logger)
	defer rt.Shutdown()
	
	// Enable distributed mode
	nodes := []string{"node1", "node2", "node3"}
	rt.EnableDistributed(nodes)
	
	// In a real test, we would test distributed synchronization
	// For now, we just verify the method doesn't panic
}

func TestRealTimeConfigManager_Shutdown(t *testing.T) {
	logger := &MockLogger{}
	config := New()
	
	rt := NewRealTimeConfigManager(config, logger)
	
	// Set up a file watcher to test shutdown
	tempDir := t.TempDir()
	configFile := filepath.Join(tempDir, "config.yaml")
	
	if err := os.WriteFile(configFile, []byte("test: value"), 0644); err != nil {
		t.Fatalf("Failed to write config file: %v", err)
	}
	
	err := rt.WatchFile(configFile, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("Failed to watch file: %v", err)
	}
	
	// Wait for watcher to start
	time.Sleep(200 * time.Millisecond)
	
	// Shutdown
	rt.Shutdown()
	
	// Try to set a value after shutdown (should not panic)
	config.Set("test.key", "value")
	
	// Small delay to ensure goroutines have stopped
	time.Sleep(100 * time.Millisecond)
}

func TestDefaultRealTimeConfig(t *testing.T) {
	logger := &MockLogger{}
	
	rt := DefaultRealTimeConfig(logger)
	defer rt.Shutdown()
	
	if rt == nil {
		t.Fatal("Expected DefaultRealTimeConfig to create manager")
	}
	
	// Verify it has a config instance
	if rt.config == nil {
		t.Error("Expected config to be initialized")
	}
}

func TestConfigChangeEvent_MarshalJSON(t *testing.T) {
	event := ConfigChangeEvent{
		Key:       "test.key",
		OldValue:  "old",
		NewValue:  "new",
		Source:    "test",
		Timestamp: time.Date(2023, 1, 1, 12, 0, 0, 0, time.UTC),
		Version:   1,
	}
	
	data, err := event.MarshalJSON()
	if err != nil {
		t.Fatalf("Failed to marshal event: %v", err)
	}
	
	// Verify JSON contains expected fields
	jsonStr := string(data)
	expectedFields := []string{
		`"key":"test.key"`,
		`"old_value":"old"`,
		`"new_value":"new"`,
		`"source":"test"`,
		`"timestamp":"2023-01-01T12:00:00Z"`,
		`"version":1`,
	}
	
	for _, field := range expectedFields {
		if !contains(jsonStr, field) {
			t.Errorf("JSON missing expected field: %s", field)
		}
	}
}

func TestRealTimeConfigManager_ContextCancellation(t *testing.T) {
	logger := &MockLogger{}
	config := New()
	
	ctx, cancel := context.WithCancel(context.Background())
	
	// Create manager with custom context
	rt := &RealTimeConfigManager{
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
	go rt.eventProcessor()
	
	// Cancel context
	cancel()
	
	// Wait a bit for goroutine to exit
	time.Sleep(100 * time.Millisecond)
	
	// Shutdown should not panic
	rt.Shutdown()
}

// Helper function
func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && (s[:len(substr)] == substr || contains(s[1:], substr)))
}