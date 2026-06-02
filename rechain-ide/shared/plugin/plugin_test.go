package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

func (m *MockLogger) Debug(msg string, fields ...logging.Field) {
	// Not used in tests
}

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

func (m *MockLogger) SetLevel(level logging.LogLevel) {
	// Not used in tests
}

// TestPlugin is a mock plugin for testing
type TestPlugin struct {
	metadata PluginMetadata
	initialized bool
	shutdown bool
}

func (p *TestPlugin) Initialize(config map[string]interface{}) error {
	p.initialized = true
	return nil
}

func (p *TestPlugin) GetMetadata() PluginMetadata {
	return p.metadata
}

func (p *TestPlugin) GetCapabilities() map[string]interface{} {
	return map[string]interface{}{
		"test": true,
		"version": "1.0.0",
	}
}

func (p *TestPlugin) Shutdown() error {
	p.shutdown = true
	return nil
}

// TestDriverPlugin is a mock driver plugin for testing
type TestDriverPlugin struct {
	TestPlugin
}

func (p *TestDriverPlugin) Execute(ctx context.Context, task interface{}) (interface{}, error) {
	return map[string]interface{}{
		"result": "test result",
		"task": task,
	}, nil
}

func (p *TestDriverPlugin) GetCostEstimate(task interface{}) (float64, error) {
	return 0.5, nil
}

func (p *TestDriverPlugin) GetLatencyEstimate(task interface{}) (time.Duration, error) {
	return 100 * time.Millisecond, nil
}

func TestNewPluginManager(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultConfig()
	config.PluginsDir = "./test_plugins"
	
	pm := NewPluginManager(config, logger)
	
	if pm == nil {
		t.Fatal("Expected PluginManager to be created")
	}
	
	// Clean up test directory
	defer os.RemoveAll("./test_plugins")
	
	// Check if plugins directory was created
	if _, err := os.Stat("./test_plugins"); os.IsNotExist(err) {
		t.Error("Expected plugins directory to be created")
	}
}

func TestPluginManager_LoadPlugin_InvalidPath(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultConfig()
	config.PluginsDir = "./test_plugins"
	
	pm := NewPluginManager(config, logger)
	defer os.RemoveAll("./test_plugins")
	
	ctx := context.Background()
	
	// Try to load non-existent plugin
	_, err := pm.LoadPlugin(ctx, "./nonexistent.so")
	if err == nil {
		t.Error("Expected error when loading non-existent plugin")
	}
}

func TestPluginManager_LoadAllPlugins_EmptyDirectory(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultConfig()
	config.PluginsDir = "./test_plugins"
	
	pm := NewPluginManager(config, logger)
	defer os.RemoveAll("./test_plugins")
	
	ctx := context.Background()
	
	// Create empty plugins directory
	os.MkdirAll("./test_plugins", 0755)
	
	plugins, err := pm.LoadAllPlugins(ctx)
	if err != nil {
		t.Errorf("Unexpected error loading plugins from empty directory: %v", err)
	}
	
	if len(plugins) != 0 {
		t.Errorf("Expected 0 plugins, got %d", len(plugins))
	}
}

func TestPluginMetadata_Validation(t *testing.T) {
	tests := []struct {
		name     string
		metadata PluginMetadata
		wantErr  bool
	}{
		{
			name: "Valid metadata",
			metadata: PluginMetadata{
				ID:          "test-plugin",
				Name:        "Test Plugin",
				Version:     "1.0.0",
				Description: "A test plugin",
				Author:      "Test Author",
				License:     "MIT",
				Type:        PluginTypeDriver,
				Interfaces:  []string{"DriverPlugin"},
				EntryPoint:  "Plugin",
			},
			wantErr: false,
		},
		{
			name: "Missing ID",
			metadata: PluginMetadata{
				Name:        "Test Plugin",
				Version:     "1.0.0",
				Type:        PluginTypeDriver,
				EntryPoint:  "Plugin",
			},
			wantErr: true,
		},
		{
			name: "Missing Name",
			metadata: PluginMetadata{
				ID:         "test-plugin",
				Version:    "1.0.0",
				Type:       PluginTypeDriver,
				EntryPoint: "Plugin",
			},
			wantErr: true,
		},
		{
			name: "Missing Type",
			metadata: PluginMetadata{
				ID:         "test-plugin",
				Name:       "Test Plugin",
				Version:    "1.0.0",
				EntryPoint: "Plugin",
			},
			wantErr: true,
		},
		{
			name: "Invalid Type",
			metadata: PluginMetadata{
				ID:         "test-plugin",
				Name:       "Test Plugin",
				Version:    "1.0.0",
				Type:       PluginType("invalid"),
				EntryPoint: "Plugin",
			},
			wantErr: true,
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validatePluginMetadata(tt.metadata)
			if tt.wantErr && err == nil {
				t.Error("Expected validation error, got nil")
			}
			if !tt.wantErr && err != nil {
				t.Errorf("Unexpected validation error: %v", err)
			}
		})
	}
}

func TestPluginManager_GetPlugin(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultConfig()
	config.PluginsDir = "./test_plugins"
	
	pm := NewPluginManager(config, logger)
	defer os.RemoveAll("./test_plugins")
	
	// Create a mock plugin instance
	metadata := PluginMetadata{
		ID:          "test-plugin",
		Name:        "Test Plugin",
		Version:     "1.0.0",
		Type:        PluginTypeDriver,
		EntryPoint:  "Plugin",
		LoadedAt:    time.Now(),
		Enabled:     true,
	}
	
	instance := &PluginInstance{
		Metadata: metadata,
		Path:     "./test_plugins/test.so",
		Loaded:   true,
	}
	
	pm.plugins["test-plugin"] = instance
	
	// Test GetPlugin
	plugin, exists := pm.GetPlugin("test-plugin")
	if !exists {
		t.Fatal("Expected to get plugin")
	}
	
	if plugin.Metadata.ID != "test-plugin" {
		t.Errorf("Expected plugin ID 'test-plugin', got '%s'", plugin.Metadata.ID)
	}
	
	// Test GetPlugin with non-existent ID
	plugin, exists = pm.GetPlugin("nonexistent")
	if exists {
		t.Error("Expected false for non-existent plugin")
	}
}

func TestPluginManager_UnloadPlugin(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultConfig()
	config.PluginsDir = "./test_plugins"
	
	pm := NewPluginManager(config, logger)
	defer os.RemoveAll("./test_plugins")
	
	// Create a mock plugin instance
	metadata := PluginMetadata{
		ID:          "test-plugin",
		Name:        "Test Plugin",
		Version:     "1.0.0",
		Type:        PluginTypeDriver,
		EntryPoint:  "Plugin",
		LoadedAt:    time.Now(),
		Enabled:     true,
	}
	
	instance := &PluginInstance{
		Metadata: metadata,
		Path:     "./test_plugins/test.so",
		Loaded:   true,
	}
	
	pm.plugins["test-plugin"] = instance
	
	// Test UnloadPlugin
	err := pm.UnloadPlugin("test-plugin")
	if err != nil {
		t.Errorf("Unexpected error unloading plugin: %v", err)
	}
	
	// Verify plugin was removed
	_, exists := pm.GetPlugin("test-plugin")
	if exists {
		t.Error("Expected plugin to be unloaded")
	}
	
	// Test UnloadPlugin with non-existent ID
	err = pm.UnloadPlugin("nonexistent")
	if err == nil {
		t.Error("Expected error when unloading non-existent plugin")
	}
}

func TestPluginManager_ListPlugins(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultConfig()
	config.PluginsDir = "./test_plugins"
	
	pm := NewPluginManager(config, logger)
	defer os.RemoveAll("./test_plugins")
	
	// Create mock plugin instances
	plugins := []*PluginInstance{
		{
			Metadata: PluginMetadata{
				ID:          "plugin-1",
				Name:        "Plugin 1",
				Version:     "1.0.0",
				Type:        PluginTypeDriver,
				EntryPoint:  "Plugin",
				LoadedAt:    time.Now(),
				Enabled:     true,
			},
			Path:   "./test_plugins/plugin1.so",
			Loaded: true,
		},
		{
			Metadata: PluginMetadata{
				ID:          "plugin-2",
				Name:        "Plugin 2",
				Version:     "2.0.0",
				Type:        PluginTypeAlgorithm,
				EntryPoint:  "Plugin",
				LoadedAt:    time.Now(),
				Enabled:     true,
			},
			Path:   "./test_plugins/plugin2.so",
			Loaded: true,
		},
		{
			Metadata: PluginMetadata{
				ID:          "plugin-3",
				Name:        "Plugin 3",
				Version:     "0.5.0",
				Type:        PluginTypeVisualization,
				EntryPoint:  "Plugin",
				LoadedAt:    time.Now(),
				Enabled:     false, // Disabled plugin
			},
			Path:   "./test_plugins/plugin3.so",
			Loaded: true,
		},
	}
	
	for _, plugin := range plugins {
		pm.plugins[plugin.Metadata.ID] = plugin
	}
	
	// Test GetPluginsByType for all plugins (we'll check each type)
	// Since there's no ListPlugins method, we'll test GetPluginsByType instead
	driverPlugins := pm.GetPluginsByType(PluginTypeDriver)
	if len(driverPlugins) != 1 {
		t.Errorf("Expected 1 driver plugin, got %d", len(driverPlugins))
	}
	
	algorithmPlugins := pm.GetPluginsByType(PluginTypeAlgorithm)
	if len(algorithmPlugins) != 1 {
		t.Errorf("Expected 1 algorithm plugin, got %d", len(algorithmPlugins))
	}
	
	visualizationPlugins := pm.GetPluginsByType(PluginTypeVisualization)
	if len(visualizationPlugins) != 1 {
		t.Errorf("Expected 1 visualization plugin, got %d", len(visualizationPlugins))
	}
	
	// Verify plugin IDs by checking each plugin
	foundIDs := make(map[string]bool)
	for _, plugin := range pm.plugins {
		foundIDs[plugin.Metadata.ID] = true
	}
	
	for _, expectedID := range []string{"plugin-1", "plugin-2", "plugin-3"} {
		if !foundIDs[expectedID] {
			t.Errorf("Expected to find plugin with ID '%s'", expectedID)
		}
	}
}

func TestPluginManager_EnableDisablePlugin(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultConfig()
	config.PluginsDir = "./test_plugins"
	
	pm := NewPluginManager(config, logger)
	defer os.RemoveAll("./test_plugins")
	
	// Create a mock plugin instance
	metadata := PluginMetadata{
		ID:          "test-plugin",
		Name:        "Test Plugin",
		Version:     "1.0.0",
		Type:        PluginTypeDriver,
		EntryPoint:  "Plugin",
		LoadedAt:    time.Now(),
		Enabled:     true,
	}
	
	instance := &PluginInstance{
		Metadata: metadata,
		Path:     "./test_plugins/test.so",
		Loaded:   true,
	}
	
	pm.plugins["test-plugin"] = instance
	
	// Test DisablePlugin
	err := pm.DisablePlugin("test-plugin")
	if err != nil {
		t.Errorf("Unexpected error disabling plugin: %v", err)
	}
	
	// Verify plugin is disabled
	plugin, exists := pm.GetPlugin("test-plugin")
	if !exists {
		t.Fatal("Expected to get plugin")
	}
	
	if plugin.Metadata.Enabled {
		t.Error("Expected plugin to be disabled")
	}
	
	// Test EnablePlugin
	err = pm.EnablePlugin("test-plugin")
	if err != nil {
		t.Errorf("Unexpected error enabling plugin: %v", err)
	}
	
	// Verify plugin is enabled
	plugin, exists = pm.GetPlugin("test-plugin")
	if !exists {
		t.Fatal("Expected to get plugin")
	}
	
	if !plugin.Metadata.Enabled {
		t.Error("Expected plugin to be enabled")
	}
	
	// Test with non-existent plugin
	err = pm.EnablePlugin("nonexistent")
	if err == nil {
		t.Error("Expected error when enabling non-existent plugin")
	}
	
	err = pm.DisablePlugin("nonexistent")
	if err == nil {
		t.Error("Expected error when disabling non-existent plugin")
	}
}

func TestPluginManager_GetPluginsByType(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultConfig()
	config.PluginsDir = "./test_plugins"
	
	pm := NewPluginManager(config, logger)
	defer os.RemoveAll("./test_plugins")
	
	// Create mock plugin instances of different types
	plugins := []*PluginInstance{
		{
			Metadata: PluginMetadata{
				ID:          "driver-1",
				Name:        "Driver Plugin 1",
				Version:     "1.0.0",
				Type:        PluginTypeDriver,
				EntryPoint:  "Plugin",
				LoadedAt:    time.Now(),
				Enabled:     true,
			},
			Path:   "./test_plugins/driver1.so",
			Loaded: true,
		},
		{
			Metadata: PluginMetadata{
				ID:          "driver-2",
				Name:        "Driver Plugin 2",
				Version:     "2.0.0",
				Type:        PluginTypeDriver,
				EntryPoint:  "Plugin",
				LoadedAt:    time.Now(),
				Enabled:     true,
			},
			Path:   "./test_plugins/driver2.so",
			Loaded: true,
		},
		{
			Metadata: PluginMetadata{
				ID:          "algorithm-1",
				Name:        "Algorithm Plugin",
				Version:     "1.5.0",
				Type:        PluginTypeAlgorithm,
				EntryPoint:  "Plugin",
				LoadedAt:    time.Now(),
				Enabled:     true,
			},
			Path:   "./test_plugins/algo1.so",
			Loaded: true,
		},
		{
			Metadata: PluginMetadata{
				ID:          "visualization-1",
				Name:        "Visualization Plugin",
				Version:     "0.9.0",
				Type:        PluginTypeVisualization,
				EntryPoint:  "Plugin",
				LoadedAt:    time.Now(),
				Enabled:     false, // Disabled
			},
			Path:   "./test_plugins/viz1.so",
			Loaded: true,
		},
	}
	
	for _, plugin := range plugins {
		pm.plugins[plugin.Metadata.ID] = plugin
	}
	
	// Test GetPluginsByType for Driver plugins
	driverPlugins := pm.GetPluginsByType(PluginTypeDriver)
	if len(driverPlugins) != 2 {
		t.Errorf("Expected 2 driver plugins, got %d", len(driverPlugins))
	}
	
	// Test GetPluginsByType for Algorithm plugins
	algoPlugins := pm.GetPluginsByType(PluginTypeAlgorithm)
	if len(algoPlugins) != 1 {
		t.Errorf("Expected 1 algorithm plugin, got %d", len(algoPlugins))
	}
	
	// Test GetPluginsByType for Visualization plugins
	// Note: GetPluginsByType only returns loaded plugins, and all our test plugins have Loaded=true
	vizPlugins := pm.GetPluginsByType(PluginTypeVisualization)
	if len(vizPlugins) != 1 {
		t.Errorf("Expected 1 visualization plugin, got %d", len(vizPlugins))
	}
	
	// Test GetPluginsByType for non-existent type
	nonexistentPlugins := pm.GetPluginsByType(PluginType("nonexistent"))
	if len(nonexistentPlugins) != 0 {
		t.Errorf("Expected 0 plugins for non-existent type, got %d", len(nonexistentPlugins))
	}
}

func TestPluginManager_EventHandlers(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultConfig()
	config.PluginsDir = "./test_plugins"
	
	pm := NewPluginManager(config, logger)
	defer os.RemoveAll("./test_plugins")
	
	// Create mock event handler
	events := []string{}
	handler := &mockEventHandler{
		onLoaded: func(plugin *PluginInstance) {
			events = append(events, "loaded:"+plugin.Metadata.ID)
		},
		onUnloaded: func(pluginID string) {
			events = append(events, "unloaded:"+pluginID)
		},
		onError: func(pluginID string, err error) {
			events = append(events, "error:"+pluginID)
		},
	}
	
	// Register event handler
	pm.RegisterEventHandler(handler)
	
	// Create a mock plugin instance
	metadata := PluginMetadata{
		ID:          "test-plugin",
		Name:        "Test Plugin",
		Version:     "1.0.0",
		Type:        PluginTypeDriver,
		EntryPoint:  "Plugin",
		LoadedAt:    time.Now(),
		Enabled:     true,
	}
	
	instance := &PluginInstance{
		Metadata: metadata,
		Path:     "./test_plugins/test.so",
		Loaded:   true,
	}
	
	// Simulate plugin loading
	pm.plugins["test-plugin"] = instance
	pm.notifyPluginLoaded(instance)
	
	// Simulate plugin error
	pm.notifyPluginError("test-plugin", errors.New("test error"))
	
	// Simulate plugin unloading
	pm.notifyPluginUnloaded("test-plugin")
	
	// Verify events were recorded
	expectedEvents := []string{
		"loaded:test-plugin",
		"error:test-plugin",
		"unloaded:test-plugin",
	}
	
	if len(events) != len(expectedEvents) {
		t.Errorf("Expected %d events, got %d", len(expectedEvents), len(events))
	}
	
	for i, expected := range expectedEvents {
		if i >= len(events) {
			break
		}
		if events[i] != expected {
			t.Errorf("Event %d: expected '%s', got '%s'", i, expected, events[i])
		}
	}
}

func TestPluginManager_CallMethod(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultConfig()
	config.PluginsDir = "./test_plugins"
	
	pm := NewPluginManager(config, logger)
	defer os.RemoveAll("./test_plugins")
	
	// Create a mock plugin with a test method
	testPlugin := &TestPlugin{
		metadata: PluginMetadata{
			ID:          "test-plugin",
			Name:        "Test Plugin",
			Version:     "1.0.0",
			Type:        PluginTypeDriver,
			EntryPoint:  "Plugin",
		},
	}
	
	instance := &PluginInstance{
		Metadata: testPlugin.metadata,
		Path:     "./test_plugins/test.so",
		Loaded:   true,
		Symbols: map[string]interface{}{
			"Plugin": testPlugin,
		},
	}
	
	pm.plugins["test-plugin"] = instance
	
	// Test CallMethod with valid method (no arguments)
	result, err := pm.CallMethod("test-plugin", "GetCapabilities")
	if err != nil {
		t.Errorf("Unexpected error calling method: %v", err)
	}
	
	capabilities, ok := result.(map[string]interface{})
	if !ok {
		t.Error("Expected capabilities to be map[string]interface{}")
	}
	
	if capabilities["test"] != true {
		t.Error("Expected test capability to be true")
	}
	
	// Test CallMethod with non-existent plugin
	_, err = pm.CallMethod("nonexistent", "GetCapabilities", nil)
	if err == nil {
		t.Error("Expected error when calling method on non-existent plugin")
	}
	
	// Test CallMethod with non-existent method
	_, err = pm.CallMethod("test-plugin", "NonExistentMethod", nil)
	if err == nil {
		t.Error("Expected error when calling non-existent method")
	}
}

func TestPluginRegistry(t *testing.T) {
	// Get global registry
	registry := GetGlobalRegistry()
	
	logger := &MockLogger{}
	config := DefaultConfig()
	config.PluginsDir = "./test_plugins"
	
	// Create and register plugin manager
	pm := NewPluginManager(config, logger)
	registry.RegisterManager("test-manager", pm)
	defer os.RemoveAll("./test_plugins")
	
	// Test GetManager
	retrievedPM, exists := registry.GetManager("test-manager")
	if !exists {
		t.Error("Expected to retrieve the plugin manager")
	}
	if retrievedPM != pm {
		t.Error("Expected to retrieve the same plugin manager")
	}
	
	// Test GetManager with non-existent ID
	_, exists = registry.GetManager("nonexistent")
	if exists {
		t.Error("Expected false for non-existent plugin manager")
	}
	
	// Test UnregisterManager
	registry.UnregisterManager("test-manager")
	_, exists = registry.GetManager("test-manager")
	if exists {
		t.Error("Expected false after unregistering plugin manager")
	}
}

func TestCreatePluginMetadataFile(t *testing.T) {
	// Create test directory
	testDir := "./test_plugin_metadata"
	os.MkdirAll(testDir, 0755)
	defer os.RemoveAll(testDir)
	
	// Create plugin metadata
	metadata := PluginMetadata{
		ID:          "test-plugin",
		Name:        "Test Plugin",
		Version:     "1.0.0",
		Description: "A test plugin for unit testing",
		Author:      "Test Author",
		License:     "MIT",
		Type:        PluginTypeDriver,
		Interfaces:  []string{"DriverPlugin"},
		ConfigSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"apiKey": map[string]interface{}{
					"type": "string",
				},
			},
		},
		Dependencies: []Dependency{
			{
				PluginID: "core-plugin",
				Version:  ">=1.0.0",
			},
		},
		EntryPoint: "Plugin",
	}
	
	// Write metadata to file
	metadataPath := filepath.Join(testDir, "plugin.json")
	err := writePluginMetadata(metadataPath, metadata)
	if err != nil {
		t.Fatalf("Failed to write plugin metadata: %v", err)
	}
	
	// Read and verify metadata
	fileData, err := os.ReadFile(metadataPath)
	if err != nil {
		t.Fatalf("Failed to read plugin metadata file: %v", err)
	}
	
	var loadedMetadata PluginMetadata
	err = json.Unmarshal(fileData, &loadedMetadata)
	if err != nil {
		t.Fatalf("Failed to unmarshal plugin metadata: %v", err)
	}
	
	if loadedMetadata.ID != metadata.ID {
		t.Errorf("Expected ID '%s', got '%s'", metadata.ID, loadedMetadata.ID)
	}
	
	if loadedMetadata.Name != metadata.Name {
		t.Errorf("Expected Name '%s', got '%s'", metadata.Name, loadedMetadata.Name)
	}
	
	if loadedMetadata.Type != metadata.Type {
		t.Errorf("Expected Type '%s', got '%s'", metadata.Type, loadedMetadata.Type)
	}
}

// Helper functions and types for testing

type mockEventHandler struct {
	onLoaded   func(plugin *PluginInstance)
	onUnloaded func(pluginID string)
	onError    func(pluginID string, err error)
}

func (m *mockEventHandler) OnPluginLoaded(plugin *PluginInstance) {
	if m.onLoaded != nil {
		m.onLoaded(plugin)
	}
}

func (m *mockEventHandler) OnPluginUnloaded(pluginID string) {
	if m.onUnloaded != nil {
		m.onUnloaded(pluginID)
	}
}

func (m *mockEventHandler) OnPluginError(pluginID string, err error) {
	if m.onError != nil {
		m.onError(pluginID, err)
	}
}

// Helper function to write plugin metadata (simulating actual implementation)
func writePluginMetadata(path string, metadata PluginMetadata) error {
	data, err := json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		return err
	}
	
	return os.WriteFile(path, data, 0644)
}

// Helper function to validate plugin metadata (simulating actual implementation)
func validatePluginMetadata(metadata PluginMetadata) error {
	if metadata.ID == "" {
		return errors.New("plugin ID is required")
	}
	
	if metadata.Name == "" {
		return errors.New("plugin name is required")
	}
	
	if metadata.Type == "" {
		return errors.New("plugin type is required")
	}
	
	// Validate plugin type
	validTypes := []PluginType{
		PluginTypeDriver,
		PluginTypeAlgorithm,
		PluginTypeVisualization,
		PluginTypeAuthProvider,
		PluginTypeStorage,
		PluginTypeMiddleware,
		PluginTypeTransformer,
	}
	
	valid := false
	for _, validType := range validTypes {
		if metadata.Type == validType {
			valid = true
			break
		}
	}
	
	if !valid {
		return fmt.Errorf("invalid plugin type: %s", metadata.Type)
	}
	
	return nil
}