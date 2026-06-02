package config

import (
	"encoding/json"
	"fmt"
	"io/ioutil"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"
)

// Config represents the application configuration
type Config struct {
	mu          sync.RWMutex
	data        map[string]interface{}
	configFile  string
	envPrefix   string
	callbacks   []func(key string, oldVal, newVal interface{})
	lastReload  time.Time
}

// New creates a new configuration instance
func New() *Config {
	return &Config{
		data:       make(map[string]interface{}),
		envPrefix:  "RECHAIN_",
		lastReload: time.Now(),
	}
}

// Load loads configuration from multiple sources
func (c *Config) Load() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Start with defaults
	c.setDefaults()

	// Load from config file if specified
	if c.configFile != "" {
		if err := c.loadFromFile(c.configFile); err != nil {
			return fmt.Errorf("failed to load config file: %w", err)
		}
	}

	// Override with environment variables
	c.loadFromEnv()

	// Validate configuration
	if err := c.validate(); err != nil {
		return fmt.Errorf("config validation failed: %w", err)
	}

	c.lastReload = time.Now()
	return nil
}

// SetConfigFile sets the configuration file path
func (c *Config) SetConfigFile(path string) {
	c.configFile = path
}

// SetEnvPrefix sets the environment variable prefix
func (c *Config) SetEnvPrefix(prefix string) {
	c.envPrefix = prefix
}

// Get retrieves a configuration value
func (c *Config) Get(key string) interface{} {
	c.mu.RLock()
	defer c.mu.RUnlock()

	keys := strings.Split(key, ".")
	return c.getNested(c.data, keys)
}

// GetString retrieves a string configuration value
func (c *Config) GetString(key string) string {
	val := c.Get(key)
	if val == nil {
		return ""
	}
	return fmt.Sprintf("%v", val)
}

// GetInt retrieves an integer configuration value
func (c *Config) GetInt(key string) int {
	val := c.Get(key)
	if val == nil {
		return 0
	}

	switch v := val.(type) {
	case int:
		return v
	case float64:
		return int(v)
	case string:
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
		return 0
	default:
		return 0
	}
}

// GetBool retrieves a boolean configuration value
func (c *Config) GetBool(key string) bool {
	val := c.Get(key)
	if val == nil {
		return false
	}

	switch v := val.(type) {
	case bool:
		return v
	case string:
		b, _ := strconv.ParseBool(v)
		return b
	default:
		return false
	}
}

// GetDuration retrieves a duration configuration value
func (c *Config) GetDuration(key string) time.Duration {
	val := c.GetString(key)
	if val == "" {
		return 0
	}

	d, err := time.ParseDuration(val)
	if err != nil {
		return 0
	}
	return d
}

// Set sets a configuration value
func (c *Config) Set(key string, value interface{}) {
	c.mu.Lock()
	defer c.mu.Unlock()

	oldVal := c.Get(key)
	keys := strings.Split(key, ".")
	c.setNested(c.data, keys, value)

	// Notify callbacks
	for _, cb := range c.callbacks {
		cb(key, oldVal, value)
	}
}

// Watch registers a callback for configuration changes
func (c *Config) Watch(callback func(key string, oldVal, newVal interface{})) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.callbacks = append(c.callbacks, callback)
}

// Reload reloads configuration from sources
func (c *Config) Reload() error {
	return c.Load()
}

// All returns all configuration as a map
func (c *Config) All() map[string]interface{} {
	c.mu.RLock()
	defer c.mu.RUnlock()

	// Return a copy
	result := make(map[string]interface{})
	for k, v := range c.data {
		result[k] = v
	}
	return result
}

// Save saves configuration to file
func (c *Config) Save(path string) error {
	c.mu.RLock()
	defer c.mu.RUnlock()

	data, err := yaml.Marshal(c.data)
	if err != nil {
		return err
	}

	return ioutil.WriteFile(path, data, 0644)
}

// Private methods

func (c *Config) setDefaults() {
	// Server defaults
	c.data["server"] = map[string]interface{}{
		"host": "localhost",
		"port": 8080,
		"read_timeout":  "30s",
		"write_timeout": "30s",
		"idle_timeout":  "60s",
	}

	// Database defaults
	c.data["database"] = map[string]interface{}{
		"host":     "localhost",
		"port":     5432,
		"username": "rechain",
		"password": "",
		"name":     "rechain_ide",
		"ssl_mode": "disable",
		"max_connections": 20,
		"max_idle_connections": 5,
	}

	// Redis defaults
	c.data["redis"] = map[string]interface{}{
		"host":     "localhost",
		"port":     6379,
		"password": "",
		"db":       0,
		"pool_size": 10,
	}

	// Logging defaults
	c.data["logging"] = map[string]interface{}{
		"level":  "info",
		"format": "json",
		"output": "stdout",
	}

	// AI/ML defaults
	c.data["ai"] = map[string]interface{}{
		"max_concurrent_requests": 10,
		"request_timeout":         "30s",
		"retry_count":             3,
		"retry_delay":             "1s",
	}

	// Monitoring defaults
	c.data["monitoring"] = map[string]interface{}{
		"enabled":           true,
		"prometheus_port":   9090,
		"metrics_path":      "/metrics",
		"health_check_path": "/health",
	}
}

func (c *Config) loadFromFile(path string) error {
	ext := strings.ToLower(filepath.Ext(path))

	data, err := ioutil.ReadFile(path)
	if err != nil {
		return err
	}

	var configData map[string]interface{}

	switch ext {
	case ".json":
		if err := json.Unmarshal(data, &configData); err != nil {
			return err
		}
	case ".yaml", ".yml":
		if err := yaml.Unmarshal(data, &configData); err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported config file format: %s", ext)
	}

	// Merge with existing data
	c.mergeMaps(c.data, configData)
	return nil
}

func (c *Config) loadFromEnv() {
	for _, env := range os.Environ() {
		if !strings.HasPrefix(env, c.envPrefix) {
			continue
		}

		parts := strings.SplitN(env, "=", 2)
		if len(parts) != 2 {
			continue
		}

		key := strings.TrimPrefix(parts[0], c.envPrefix)
		value := parts[1]

		// Convert env key to nested map structure
		keys := strings.Split(strings.ToLower(key), "_")
		c.setNested(c.data, keys, value)
	}
}

func (c *Config) validate() error {
	// Basic validation rules
	required := []string{
		"server.host",
		"server.port",
	}

	for _, key := range required {
		if c.Get(key) == nil {
			return fmt.Errorf("required configuration missing: %s", key)
		}
	}

	// Validate port ranges
	port := c.GetInt("server.port")
	if port < 1 || port > 65535 {
		return fmt.Errorf("invalid server port: %d", port)
	}

	return nil
}

func (c *Config) getNested(data map[string]interface{}, keys []string) interface{} {
	if len(keys) == 0 {
		return data
	}

	key := keys[0]
	val, ok := data[key]
	if !ok {
		return nil
	}

	if len(keys) == 1 {
		return val
	}

	if nested, ok := val.(map[string]interface{}); ok {
		return c.getNested(nested, keys[1:])
	}

	return nil
}

func (c *Config) setNested(data map[string]interface{}, keys []string, value interface{}) {
	if len(keys) == 0 {
		return
	}

	key := keys[0]

	if len(keys) == 1 {
		data[key] = value
		return
	}

	// Ensure nested map exists
	if _, ok := data[key].(map[string]interface{}); !ok {
		data[key] = make(map[string]interface{})
	}

	if nested, ok := data[key].(map[string]interface{}); ok {
		c.setNested(nested, keys[1:], value)
	}
}

func (c *Config) mergeMaps(dest, src map[string]interface{}) {
	for key, srcVal := range src {
		if destVal, ok := dest[key]; ok {
			if destMap, ok := destVal.(map[string]interface{}); ok {
				if srcMap, ok := srcVal.(map[string]interface{}); ok {
					c.mergeMaps(destMap, srcMap)
					continue
				}
			}
		}
		dest[key] = srcVal
	}
}

// Helper functions

// LoadFromFile loads configuration from a file
func LoadFromFile(path string) (*Config, error) {
	config := New()
	config.SetConfigFile(path)
	if err := config.Load(); err != nil {
		return nil, err
	}
	return config, nil
}

// LoadFromEnv loads configuration from environment variables
func LoadFromEnv(prefix string) (*Config, error) {
	config := New()
	config.SetEnvPrefix(prefix)
	if err := config.Load(); err != nil {
		return nil, err
	}
	return config, nil
}

// BindStruct binds configuration to a struct
func BindStruct(config *Config, prefix string, dest interface{}) error {
	destVal := reflect.ValueOf(dest)
	if destVal.Kind() != reflect.Ptr || destVal.IsNil() {
		return fmt.Errorf("destination must be a non-nil pointer")
	}

	destVal = destVal.Elem()
	destType := destVal.Type()

	for i := 0; i < destType.NumField(); i++ {
		field := destType.Field(i)
		fieldVal := destVal.Field(i)

		// Get field tag
		tag := field.Tag.Get("config")
		if tag == "" {
			tag = strings.ToLower(field.Name)
		}

		// Build config key
		key := tag
		if prefix != "" {
			key = prefix + "." + tag
		}

		// Get config value
		configVal := config.Get(key)
		if configVal == nil {
			continue
		}

		// Set field value based on type
		switch field.Type.Kind() {
		case reflect.String:
			fieldVal.SetString(fmt.Sprintf("%v", configVal))
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			if num, ok := configVal.(int); ok {
				fieldVal.SetInt(int64(num))
			} else if str, ok := configVal.(string); ok {
				if num, err := strconv.ParseInt(str, 10, 64); err == nil {
					fieldVal.SetInt(num)
				}
			}
		case reflect.Bool:
			if b, ok := configVal.(bool); ok {
				fieldVal.SetBool(b)
			} else if str, ok := configVal.(string); ok {
				if b, err := strconv.ParseBool(str); err == nil {
					fieldVal.SetBool(b)
				}
			}
		case reflect.Map:
			// Handle nested structs
			if _, ok := configVal.(map[string]interface{}); ok {
				nested := reflect.New(field.Type).Interface()
				if err := BindStruct(config, key, nested); err == nil {
					fieldVal.Set(reflect.ValueOf(nested).Elem())
				}
			}
		}
	}

	return nil
}