package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"plugin"
	"reflect"
	"strings"
	"sync"
	"time"

	"rechain-ide/shared/logging"
)

// PluginType represents the type of plugin
type PluginType string

const (
	// PluginTypeDriver represents an AI model driver plugin
	PluginTypeDriver PluginType = "driver"
	// PluginTypeAlgorithm represents a quantum algorithm plugin
	PluginTypeAlgorithm PluginType = "algorithm"
	// PluginTypeVisualization represents a visualization plugin
	PluginTypeVisualization PluginType = "visualization"
	// PluginTypeAuthProvider represents an authentication provider plugin
	PluginTypeAuthProvider PluginType = "auth_provider"
	// PluginTypeStorage represents a storage backend plugin
	PluginTypeStorage PluginType = "storage"
	// PluginTypeMiddleware represents an HTTP middleware plugin
	PluginTypeMiddleware PluginType = "middleware"
	// PluginTypeTransformer represents a data transformer plugin
	PluginTypeTransformer PluginType = "transformer"
)

// PluginMetadata contains metadata about a plugin
type PluginMetadata struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	Description string            `json:"description"`
	Author      string            `json:"author"`
	License     string            `json:"license"`
	Type        PluginType        `json:"type"`
	Interfaces  []string          `json:"interfaces"`
	ConfigSchema map[string]interface{} `json:"config_schema,omitempty"`
	Dependencies []Dependency     `json:"dependencies,omitempty"`
	EntryPoint  string            `json:"entry_point"`
	LoadedAt    time.Time         `json:"loaded_at,omitempty"`
	Enabled     bool              `json:"enabled"`
}

// Dependency represents a plugin dependency
type Dependency struct {
	PluginID string `json:"plugin_id"`
	Version  string `json:"version"`
	Optional bool   `json:"optional,omitempty"`
}

// PluginInstance represents a loaded plugin instance
type PluginInstance struct {
	Metadata PluginMetadata
	Path     string
	Symbols  map[string]interface{}
	Loaded   bool
	Error    error
}

// PluginManager manages plugin loading and lifecycle
type PluginManager struct {
	pluginsDir   string
	logger       logging.Logger
	plugins      map[string]*PluginInstance
	mu           sync.RWMutex
	eventHandlers []PluginEventHandler
}

// PluginEventHandler handles plugin events
type PluginEventHandler interface {
	OnPluginLoaded(plugin *PluginInstance)
	OnPluginUnloaded(pluginID string)
	OnPluginError(pluginID string, err error)
}

// PluginInterface defines common plugin interfaces
type PluginInterface interface {
	// Initialize initializes the plugin with configuration
	Initialize(config map[string]interface{}) error
	
	// GetMetadata returns plugin metadata
	GetMetadata() PluginMetadata
	
	// GetCapabilities returns plugin capabilities
	GetCapabilities() map[string]interface{}
	
	// Shutdown gracefully shuts down the plugin
	Shutdown() error
}

// DriverPlugin interface for AI model drivers
type DriverPlugin interface {
	PluginInterface
	
	// Execute executes a task with the driver
	Execute(ctx context.Context, task interface{}) (interface{}, error)
	
	// GetCostEstimate estimates cost for a task
	GetCostEstimate(task interface{}) (float64, error)
	
	// GetLatencyEstimate estimates latency for a task
	GetLatencyEstimate(task interface{}) (time.Duration, error)
}

// AlgorithmPlugin interface for quantum algorithms
type AlgorithmPlugin interface {
	PluginInterface
	
	// Execute executes the algorithm
	Execute(params map[string]interface{}) (map[string]interface{}, error)
	
	// ValidateParameters validates algorithm parameters
	ValidateParameters(params map[string]interface{}) error
}

// VisualizationPlugin interface for visualization modules
type VisualizationPlugin interface {
	PluginInterface
	
	// Render renders data to a visualization
	Render(data interface{}, options map[string]interface{}) ([]byte, error)
	
	// GetSupportedFormats returns supported output formats
	GetSupportedFormats() []string
}

// Config holds plugin manager configuration
type Config struct {
	PluginsDir        string        `json:"plugins_dir"`
	AutoLoad          bool          `json:"auto_load"`
	WatchForChanges   bool          `json:"watch_for_changes"`
	WatchInterval     time.Duration `json:"watch_interval"`
	MaxPluginSize     int64         `json:"max_plugin_size"`
	AllowedExtensions []string      `json:"allowed_extensions"`
}

// DefaultConfig returns default plugin manager configuration
func DefaultConfig() Config {
	return Config{
		PluginsDir:        "./plugins",
		AutoLoad:          true,
		WatchForChanges:   false,
		WatchInterval:     30 * time.Second,
		MaxPluginSize:     10 * 1024 * 1024, // 10MB
		AllowedExtensions: []string{".so", ".dll"},
	}
}

// NewPluginManager creates a new plugin manager
func NewPluginManager(config Config, logger logging.Logger) *PluginManager {
	if config.PluginsDir == "" {
		config.PluginsDir = "./plugins"
	}
	
	// Create plugins directory if it doesn't exist
	os.MkdirAll(config.PluginsDir, 0755)
	
	return &PluginManager{
		pluginsDir: config.PluginsDir,
		logger:     logger,
		plugins:    make(map[string]*PluginInstance),
	}
}

// LoadPlugin loads a plugin from a file
func (pm *PluginManager) LoadPlugin(ctx context.Context, pluginPath string) (*PluginInstance, error) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	
	// Check if plugin is already loaded
	for _, p := range pm.plugins {
		if p.Path == pluginPath {
			return p, nil
		}
	}
	
	// Validate plugin file
	if err := pm.validatePluginFile(pluginPath); err != nil {
		return nil, fmt.Errorf("plugin validation failed: %w", err)
	}
	
	// Load plugin metadata
	metadata, err := pm.loadPluginMetadata(pluginPath)
	if err != nil {
		return nil, fmt.Errorf("failed to load plugin metadata: %w", err)
	}
	
	// Check dependencies
	if err := pm.checkDependencies(metadata.Dependencies); err != nil {
		return nil, fmt.Errorf("dependency check failed: %w", err)
	}
	
	// Load Go plugin
	goPlugin, err := plugin.Open(pluginPath)
	if err != nil {
		return nil, fmt.Errorf("failed to open plugin: %w", err)
	}
	
	// Look for plugin symbol
	symbol, err := goPlugin.Lookup("Plugin")
	if err != nil {
		return nil, fmt.Errorf("plugin symbol not found: %w", err)
	}
	
	// Create plugin instance
	instance := &PluginInstance{
		Metadata: metadata,
		Path:     pluginPath,
		Symbols:  make(map[string]interface{}),
		Loaded:   true,
	}
	
	// Store the main plugin symbol
	instance.Symbols["Plugin"] = symbol
	
	// Try to load additional symbols based on plugin type
	pm.loadAdditionalSymbols(goPlugin, instance)
	
	// Initialize plugin if it implements PluginInterface
	if pluginInterface, ok := symbol.(PluginInterface); ok {
		if err := pluginInterface.Initialize(make(map[string]interface{})); err != nil {
			pm.logger.Error("Failed to initialize plugin",
				logging.String("plugin_id", metadata.ID),
				logging.String("error", err.Error()),
			)
			instance.Error = err
			instance.Loaded = false
		}
	}
	
	// Store plugin instance
	pm.plugins[metadata.ID] = instance
	
	// Update metadata
	instance.Metadata.LoadedAt = time.Now()
	instance.Metadata.Enabled = true
	
	pm.logger.Info("Plugin loaded successfully",
		logging.String("plugin_id", metadata.ID),
		logging.String("name", metadata.Name),
		logging.String("type", string(metadata.Type)),
	)
	
	// Notify event handlers
	pm.notifyPluginLoaded(instance)
	
	return instance, nil
}

// LoadAllPlugins loads all plugins from the plugins directory
func (pm *PluginManager) LoadAllPlugins(ctx context.Context) ([]*PluginInstance, error) {
	var loadedPlugins []*PluginInstance
	
	err := filepath.WalkDir(pm.pluginsDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		
		// Skip directories
		if d.IsDir() {
			return nil
		}
		
		// Check file extension
		ext := strings.ToLower(filepath.Ext(path))
		isPluginFile := false
		for _, allowedExt := range []string{".so", ".dll"} {
			if ext == allowedExt {
				isPluginFile = true
				break
			}
		}
		
		if !isPluginFile {
			return nil
		}
		
		// Try to load plugin
		instance, err := pm.LoadPlugin(ctx, path)
		if err != nil {
			pm.logger.Error("Failed to load plugin",
				logging.String("path", path),
				logging.String("error", err.Error()),
			)
			// Continue loading other plugins
			return nil
		}
		
		loadedPlugins = append(loadedPlugins, instance)
		return nil
	})
	
	if err != nil {
		return loadedPlugins, fmt.Errorf("error walking plugins directory: %w", err)
	}
	
	return loadedPlugins, nil
}

// UnloadPlugin unloads a plugin
func (pm *PluginManager) UnloadPlugin(pluginID string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	
	instance, exists := pm.plugins[pluginID]
	if !exists {
		return errors.New("plugin not found")
	}
	
	// Shutdown plugin if it implements PluginInterface
	if symbol, ok := instance.Symbols["Plugin"]; ok {
		if pluginInterface, ok := symbol.(PluginInterface); ok {
			if err := pluginInterface.Shutdown(); err != nil {
				pm.logger.Error("Failed to shutdown plugin",
					logging.String("plugin_id", pluginID),
					logging.String("error", err.Error()),
				)
			}
		}
	}
	
	// Remove plugin
	delete(pm.plugins, pluginID)
	
	pm.logger.Info("Plugin unloaded",
		logging.String("plugin_id", pluginID),
	)
	
	// Notify event handlers
	pm.notifyPluginUnloaded(pluginID)
	
	return nil
}

// GetPlugin returns a plugin by ID
func (pm *PluginManager) GetPlugin(pluginID string) (*PluginInstance, bool) {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	
	instance, exists := pm.plugins[pluginID]
	return instance, exists
}

// GetPluginsByType returns plugins of a specific type
func (pm *PluginManager) GetPluginsByType(pluginType PluginType) []*PluginInstance {
	pm.mu.RLock()
	defer pm.mu.RUnlock()
	
	var plugins []*PluginInstance
	for _, instance := range pm.plugins {
		if instance.Metadata.Type == pluginType && instance.Loaded {
			plugins = append(plugins, instance)
		}
	}
	
	return plugins
}

// GetPluginSymbol gets a symbol from a plugin
func (pm *PluginManager) GetPluginSymbol(pluginID, symbolName string) (interface{}, error) {
	instance, exists := pm.GetPlugin(pluginID)
	if !exists {
		return nil, errors.New("plugin not found")
	}
	
	if !instance.Loaded {
		return nil, errors.New("plugin not loaded")
	}
	
	symbol, exists := instance.Symbols[symbolName]
	if !exists {
		return nil, fmt.Errorf("symbol %s not found in plugin", symbolName)
	}
	
	return symbol, nil
}

// EnablePlugin enables a plugin
func (pm *PluginManager) EnablePlugin(pluginID string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	
	instance, exists := pm.plugins[pluginID]
	if !exists {
		return errors.New("plugin not found")
	}
	
	instance.Metadata.Enabled = true
	
	pm.logger.Info("Plugin enabled",
		logging.String("plugin_id", pluginID),
	)
	
	return nil
}

// DisablePlugin disables a plugin
func (pm *PluginManager) DisablePlugin(pluginID string) error {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	
	instance, exists := pm.plugins[pluginID]
	if !exists {
		return errors.New("plugin not found")
	}
	
	instance.Metadata.Enabled = false
	
	pm.logger.Info("Plugin disabled",
		logging.String("plugin_id", pluginID),
	)
	
	return nil
}

// CallMethod calls a method on a plugin
func (pm *PluginManager) CallMethod(pluginID, methodName string, args ...interface{}) (interface{}, error) {
	instance, exists := pm.GetPlugin(pluginID)
	if !exists {
		return nil, errors.New("plugin not found")
	}
	
	if !instance.Loaded {
		return nil, errors.New("plugin not loaded")
	}
	
	// Get the plugin symbol
	symbol, exists := instance.Symbols["Plugin"]
	if !exists {
		return nil, errors.New("plugin symbol not found")
	}
	
	// Use reflection to call the method
	val := reflect.ValueOf(symbol)
	method := val.MethodByName(methodName)
	if !method.IsValid() {
		return nil, fmt.Errorf("method %s not found", methodName)
	}
	
	// Convert args to reflect values
	in := make([]reflect.Value, len(args))
	for i, arg := range args {
		in[i] = reflect.ValueOf(arg)
	}
	
	// Call the method
	results := method.Call(in)
	
	// Handle results
	if len(results) == 0 {
		return nil, nil
	}
	
	// Return the first result
	return results[0].Interface(), nil
}

// RegisterEventHandler registers a plugin event handler
func (pm *PluginManager) RegisterEventHandler(handler PluginEventHandler) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	
	pm.eventHandlers = append(pm.eventHandlers, handler)
}

// Helper methods

func (pm *PluginManager) validatePluginFile(path string) error {
	// Check if file exists
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	
	// Check file size (basic validation)
	if info.Size() == 0 {
		return errors.New("plugin file is empty")
	}
	
	// Check file extension
	ext := strings.ToLower(filepath.Ext(path))
	validExtension := false
	for _, allowedExt := range []string{".so", ".dll"} {
		if ext == allowedExt {
			validExtension = true
			break
		}
	}
	
	if !validExtension {
		return fmt.Errorf("invalid plugin extension: %s", ext)
	}
	
	return nil
}

func (pm *PluginManager) loadPluginMetadata(pluginPath string) (PluginMetadata, error) {
	// Look for metadata file (plugin.json in same directory)
	dir := filepath.Dir(pluginPath)
	metadataPath := filepath.Join(dir, "plugin.json")
	
	var metadata PluginMetadata
	
	// Try to read metadata file
	if data, err := os.ReadFile(metadataPath); err == nil {
		if err := json.Unmarshal(data, &metadata); err != nil {
			return metadata, fmt.Errorf("failed to parse plugin metadata: %w", err)
		}
	} else {
		// Generate basic metadata from filename
		filename := filepath.Base(pluginPath)
		name := strings.TrimSuffix(filename, filepath.Ext(filename))
		
		metadata = PluginMetadata{
			ID:          fmt.Sprintf("plugin_%s", name),
			Name:        name,
			Version:     "1.0.0",
			Description: fmt.Sprintf("Plugin loaded from %s", filename),
			Author:      "Unknown",
			License:     "MIT",
			Type:        PluginTypeDriver, // Default type
			Interfaces:  []string{"PluginInterface"},
			EntryPoint:  filename,
			Enabled:     true,
		}
	}
	
	return metadata, nil
}

func (pm *PluginManager) checkDependencies(dependencies []Dependency) error {
	for _, dep := range dependencies {
		instance, exists := pm.plugins[dep.PluginID]
		if !exists && !dep.Optional {
			return fmt.Errorf("required dependency not found: %s", dep.PluginID)
		}
		
		if exists && !instance.Loaded && !dep.Optional {
			return fmt.Errorf("required dependency not loaded: %s", dep.PluginID)
		}
	}
	
	return nil
}

func (pm *PluginManager) loadAdditionalSymbols(goPlugin *plugin.Plugin, instance *PluginInstance) {
	// Try to load common symbols based on plugin type
	switch instance.Metadata.Type {
	case PluginTypeDriver:
		if symbol, err := goPlugin.Lookup("Driver"); err == nil {
			instance.Symbols["Driver"] = symbol
		}
	case PluginTypeAlgorithm:
		if symbol, err := goPlugin.Lookup("Algorithm"); err == nil {
			instance.Symbols["Algorithm"] = symbol
		}
	case PluginTypeVisualization:
		if symbol, err := goPlugin.Lookup("Visualization"); err == nil {
			instance.Symbols["Visualization"] = symbol
		}
	case PluginTypeAuthProvider:
		if symbol, err := goPlugin.Lookup("AuthProvider"); err == nil {
			instance.Symbols["AuthProvider"] = symbol
		}
	}
	
	// Try to load common utility symbols
	commonSymbols := []string{"New", "Create", "Factory", "Builder"}
	for _, symName := range commonSymbols {
		if symbol, err := goPlugin.Lookup(symName); err == nil {
			instance.Symbols[symName] = symbol
		}
	}
}

func (pm *PluginManager) notifyPluginLoaded(instance *PluginInstance) {
	for _, handler := range pm.eventHandlers {
		handler.OnPluginLoaded(instance)
	}
}

func (pm *PluginManager) notifyPluginUnloaded(pluginID string) {
	for _, handler := range pm.eventHandlers {
		handler.OnPluginUnloaded(pluginID)
	}
}

func (pm *PluginManager) notifyPluginError(pluginID string, err error) {
	for _, handler := range pm.eventHandlers {
		handler.OnPluginError(pluginID, err)
	}
}

// PluginRegistry provides a global registry for plugins
type PluginRegistry struct {
	managers map[string]*PluginManager
	mu       sync.RWMutex
}

var (
	globalRegistry *PluginRegistry
	registryOnce   sync.Once
)

// GetGlobalRegistry returns the global plugin registry
func GetGlobalRegistry() *PluginRegistry {
	registryOnce.Do(func() {
		globalRegistry = &PluginRegistry{
			managers: make(map[string]*PluginManager),
		}
	})
	return globalRegistry
}

// RegisterManager registers a plugin manager
func (pr *PluginRegistry) RegisterManager(name string, manager *PluginManager) {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	
	pr.managers[name] = manager
}

// GetManager returns a plugin manager by name
func (pr *PluginRegistry) GetManager(name string) (*PluginManager, bool) {
	pr.mu.RLock()
	defer pr.mu.RUnlock()
	
	manager, exists := pr.managers[name]
	return manager, exists
}

// UnregisterManager removes a plugin manager by name
func (pr *PluginRegistry) UnregisterManager(name string) {
	pr.mu.Lock()
	defer pr.mu.Unlock()
	
	delete(pr.managers, name)
}

// GetPluginsByInterface returns all plugins that implement a specific interface
func (pr *PluginRegistry) GetPluginsByInterface(interfaceName string) []*PluginInstance {
	pr.mu.RLock()
	defer pr.mu.RUnlock()
	
	var plugins []*PluginInstance
	for _, manager := range pr.managers {
		for _, plugin := range manager.plugins {
			if plugin.Loaded {
				for _, iface := range plugin.Metadata.Interfaces {
					if iface == interfaceName {
						plugins = append(plugins, plugin)
						break
					}
				}
			}
		}
	}
	
	return plugins
}

// Reflection-based plugin discovery and invocation

// CallPluginMethod calls a method on a plugin using reflection
func CallPluginMethod(pluginInstance *PluginInstance, methodName string, args ...interface{}) ([]interface{}, error) {
	symbol, exists := pluginInstance.Symbols["Plugin"]
	if !exists {
		return nil, errors.New("plugin symbol not found")
	}
	
	// Use reflection to find and call the method
	val := reflect.ValueOf(symbol)
	method := val.MethodByName(methodName)
	if !method.IsValid() {
		return nil, fmt.Errorf("method %s not found", methodName)
	}
	
	// Convert args to reflect values
	in := make([]reflect.Value, len(args))
	for i, arg := range args {
		in[i] = reflect.ValueOf(arg)
	}
	
	// Call the method
	results := method.Call(in)
	
	// Convert results back to interface{}
	out := make([]interface{}, len(results))
	for i, result := range results {
		out[i] = result.Interface()
	}
	
	return out, nil
}

// HasInterface checks if a plugin implements an interface
func HasInterface(pluginInstance *PluginInstance, interfaceType reflect.Type) bool {
	symbol, exists := pluginInstance.Symbols["Plugin"]
	if !exists {
		return false
	}
	
	val := reflect.ValueOf(symbol)
	typ := val.Type()
	
	return typ.Implements(interfaceType)
}