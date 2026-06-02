package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"rechain-ide/shared/config"
	"rechain-ide/shared/logging"
	"rechain-ide/shared/resilience"
)

// ServiceType represents the type of external service
type ServiceType string

const (
	ServiceTypeAI          ServiceType = "ai"
	ServiceTypeVCS         ServiceType = "vcs"
	ServiceTypeMessaging   ServiceType = "messaging"
	ServiceTypeStorage     ServiceType = "storage"
	ServiceTypeMonitoring  ServiceType = "monitoring"
	ServiceTypePayment     ServiceType = "payment"
	ServiceTypeAuth        ServiceType = "auth"
)

// ServiceStatus represents the status of a service integration
type ServiceStatus string

const (
	ServiceStatusEnabled   ServiceStatus = "enabled"
	ServiceStatusDisabled  ServiceStatus = "disabled"
	ServiceStatusError     ServiceStatus = "error"
	ServiceStatusRateLimit ServiceStatus = "rate_limited"
)

// ServiceConfig holds configuration for an external service
type ServiceConfig struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Type        ServiceType       `json:"type"`
	Provider    string            `json:"provider"` // e.g., "openai", "github", "slack"
	BaseURL     string            `json:"base_url"`
	APIKey      string            `json:"api_key,omitempty"`
	APISecret   string            `json:"api_secret,omitempty"`
	Timeout     time.Duration     `json:"timeout"`
	RetryPolicy *resilience.RetryConfig `json:"retry_policy,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Parameters  map[string]string `json:"parameters,omitempty"`
	Enabled     bool              `json:"enabled"`
	Priority    int               `json:"priority"` // Higher priority = used first
}

// ServiceClient represents a client for an external service
type ServiceClient interface {
	// GetConfig returns the service configuration
	GetConfig() *ServiceConfig
	
	// TestConnection tests the connection to the service
	TestConnection(ctx context.Context) error
	
	// Execute sends a request to the service
	Execute(ctx context.Context, method, path string, body interface{}) (*ServiceResponse, error)
	
	// GetStatus returns the current service status
	GetStatus() ServiceStatus
	
	// Close closes the client connection
	Close() error
}

// ServiceResponse represents a response from an external service
type ServiceResponse struct {
	StatusCode int               `json:"status_code"`
	Headers    map[string]string `json:"headers"`
	Body       []byte            `json:"body"`
	Duration   time.Duration     `json:"duration"`
	Error      string            `json:"error,omitempty"`
}

// ServiceManager manages multiple external service integrations
type ServiceManager struct {
	clients map[string]ServiceClient
	configs map[string]*ServiceConfig
	logger  logging.Logger
	mu      sync.RWMutex
	
	// Circuit breaker for each service
	circuitBreakers map[string]*resilience.CircuitBreaker
}

// NewServiceManager creates a new service manager
func NewServiceManager(logger logging.Logger) *ServiceManager {
	return &ServiceManager{
		clients:         make(map[string]ServiceClient),
		configs:         make(map[string]*ServiceConfig),
		logger:          logger,
		circuitBreakers: make(map[string]*resilience.CircuitBreaker),
	}
}

// RegisterService registers a new service client
func (sm *ServiceManager) RegisterService(client ServiceClient) error {
	config := client.GetConfig()
	
	sm.mu.Lock()
	defer sm.mu.Unlock()
	
	if _, exists := sm.clients[config.ID]; exists {
		return fmt.Errorf("service with ID %s already registered", config.ID)
	}
	
	sm.clients[config.ID] = client
	sm.configs[config.ID] = config
	
	// Create circuit breaker for the service
	cbConfig := resilience.DefaultCircuitBreakerConfig(fmt.Sprintf("service-%s", config.ID))
	sm.circuitBreakers[config.ID] = resilience.NewCircuitBreaker(cbConfig)
	
	sm.logger.Info("Service registered",
		logging.String("service_id", config.ID),
		logging.String("service_name", config.Name),
		logging.String("provider", config.Provider),
		logging.String("type", string(config.Type)),
	)
	
	return nil
}

// GetService returns a service client by ID
func (sm *ServiceManager) GetService(serviceID string) (ServiceClient, error) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	
	client, exists := sm.clients[serviceID]
	if !exists {
		return nil, fmt.Errorf("service %s not found", serviceID)
	}
	
	return client, nil
}

// GetServicesByType returns all services of a specific type
func (sm *ServiceManager) GetServicesByType(serviceType ServiceType) []ServiceClient {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	
	var services []ServiceClient
	for _, client := range sm.clients {
		if client.GetConfig().Type == serviceType {
			services = append(services, client)
		}
	}
	
	return services
}

// ExecuteWithRetry executes a request with retry logic
func (sm *ServiceManager) ExecuteWithRetry(ctx context.Context, serviceID, method, path string, body interface{}) (*ServiceResponse, error) {
	client, err := sm.GetService(serviceID)
	if err != nil {
		return nil, err
	}
	
	cb := sm.circuitBreakers[serviceID]
	
	// Use circuit breaker
	var response *ServiceResponse
	err = cb.Execute(ctx, func() error {
		var execErr error
		response, execErr = client.Execute(ctx, method, path, body)
		return execErr
	})
	
	if err != nil {
		return nil, fmt.Errorf("service %s execution failed: %w", serviceID, err)
	}
	
	return response, nil
}

// TestAllServices tests connections to all registered services
func (sm *ServiceManager) TestAllServices(ctx context.Context) map[string]error {
	sm.mu.RLock()
	clients := make(map[string]ServiceClient)
	for id, client := range sm.clients {
		clients[id] = client
	}
	sm.mu.RUnlock()
	
	results := make(map[string]error)
	var wg sync.WaitGroup
	var mu sync.Mutex
	
	for id, client := range clients {
		wg.Add(1)
		go func(serviceID string, c ServiceClient) {
			defer wg.Done()
			
			ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			
			err := c.TestConnection(ctx)
			
			mu.Lock()
			results[serviceID] = err
			mu.Unlock()
			
			if err != nil {
				sm.logger.Error("Service connection test failed",
					logging.String("service_id", serviceID),
					logging.ErrorField(err),
				)
			} else {
				sm.logger.Info("Service connection test passed",
					logging.String("service_id", serviceID),
				)
			}
		}(id, client)
	}
	
	wg.Wait()
	return results
}

// BaseHTTPClient is a base implementation for HTTP-based service clients
type BaseHTTPClient struct {
	config     *ServiceConfig
	httpClient *http.Client
	logger     logging.Logger
	status     ServiceStatus
	mu         sync.RWMutex
}

// NewBaseHTTPClient creates a new base HTTP client
func NewBaseHTTPClient(config *ServiceConfig, logger logging.Logger) *BaseHTTPClient {
	client := &http.Client{
		Timeout: config.Timeout,
	}
	
	if config.Timeout == 0 {
		client.Timeout = 30 * time.Second
	}
	
	return &BaseHTTPClient{
		config:     config,
		httpClient: client,
		logger:     logger,
		status:     ServiceStatusEnabled,
	}
}

// GetConfig returns the service configuration
func (c *BaseHTTPClient) GetConfig() *ServiceConfig {
	return c.config
}

// TestConnection tests the connection to the service
func (c *BaseHTTPClient) TestConnection(ctx context.Context) error {
	// Default implementation: make a HEAD request to base URL
	req, err := http.NewRequestWithContext(ctx, "HEAD", c.config.BaseURL, nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}
	
	c.addHeaders(req)
	
	resp, err := c.httpClient.Do(req)
	if err != nil {
		c.setStatus(ServiceStatusError)
		return fmt.Errorf("connection test failed: %w", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode >= 400 {
		c.setStatus(ServiceStatusError)
		return fmt.Errorf("service returned status %d", resp.StatusCode)
	}
	
	c.setStatus(ServiceStatusEnabled)
	return nil
}

// Execute sends an HTTP request to the service
func (c *BaseHTTPClient) Execute(ctx context.Context, method, path string, body interface{}) (*ServiceResponse, error) {
	start := time.Now()
	
	// Build URL
	u, err := url.Parse(c.config.BaseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid base URL: %w", err)
	}
	u.Path = path
	
	// Create request body
	var reqBody io.Reader
	if body != nil {
		switch v := body.(type) {
		case []byte:
			reqBody = strings.NewReader(string(v))
		case string:
			reqBody = strings.NewReader(v)
		default:
			jsonData, err := json.Marshal(body)
			if err != nil {
				return nil, fmt.Errorf("failed to marshal request body: %w", err)
			}
			reqBody = strings.NewReader(string(jsonData))
		}
	}
	
	// Create request
	req, err := http.NewRequestWithContext(ctx, method, u.String(), reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	
	// Add headers
	c.addHeaders(req)
	if body != nil && reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	
	// Execute request
	resp, err := c.httpClient.Do(req)
	duration := time.Since(start)
	
	if err != nil {
		c.setStatus(ServiceStatusError)
		return &ServiceResponse{
			Duration: duration,
			Error:    err.Error(),
		}, err
	}
	defer resp.Body.Close()
	
	// Read response body
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return &ServiceResponse{
			StatusCode: resp.StatusCode,
			Duration:   duration,
			Error:      fmt.Sprintf("failed to read response body: %v", err),
		}, err
	}
	
	// Update status based on response
	if resp.StatusCode == 429 {
		c.setStatus(ServiceStatusRateLimit)
	} else if resp.StatusCode >= 500 {
		c.setStatus(ServiceStatusError)
	} else {
		c.setStatus(ServiceStatusEnabled)
	}
	
	// Convert headers
	headers := make(map[string]string)
	for k, v := range resp.Header {
		if len(v) > 0 {
			headers[k] = v[0]
		}
	}
	
	return &ServiceResponse{
		StatusCode: resp.StatusCode,
		Headers:    headers,
		Body:       respBody,
		Duration:   duration,
	}, nil
}

// GetStatus returns the current service status
func (c *BaseHTTPClient) GetStatus() ServiceStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.status
}

// Close closes the HTTP client
func (c *BaseHTTPClient) Close() error {
	c.httpClient.CloseIdleConnections()
	return nil
}

// addHeaders adds configured headers to the request
func (c *BaseHTTPClient) addHeaders(req *http.Request) {
	// Add API key if configured
	if c.config.APIKey != "" {
		req.Header.Set("Authorization", fmt.Sprintf("Bearer %s", c.config.APIKey))
	}
	
	// Add custom headers
	for key, value := range c.config.Headers {
		req.Header.Set(key, value)
	}
	
	// Add default headers
	req.Header.Set("User-Agent", "REChain-IDE/1.0")
	req.Header.Set("Accept", "application/json")
}

// setStatus updates the service status
func (c *BaseHTTPClient) setStatus(status ServiceStatus) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.status = status
}

// Default service configurations
func DefaultServiceConfigs() []*ServiceConfig {
	return []*ServiceConfig{
		// AI Services
		{
			ID:       "openai",
			Name:     "OpenAI",
			Type:     ServiceTypeAI,
			Provider: "openai",
			BaseURL:  "https://api.openai.com/v1",
			Timeout:  60 * time.Second,
			RetryPolicy: &resilience.RetryConfig{
				MaxAttempts: 3,
				InitialDelay: 1 * time.Second,
				MaxDelay:     10 * time.Second,
				BackoffFactor: 2.0,
			},
			Headers: map[string]string{
				"OpenAI-Organization": "",
			},
			Enabled:  true,
			Priority: 100,
		},
		{
			ID:       "anthropic",
			Name:     "Anthropic Claude",
			Type:     ServiceTypeAI,
			Provider: "anthropic",
			BaseURL:  "https://api.anthropic.com/v1",
			Timeout:  60 * time.Second,
			RetryPolicy: &resilience.RetryConfig{
				MaxAttempts: 3,
				InitialDelay: 1 * time.Second,
				MaxDelay:     10 * time.Second,
			},
			Headers: map[string]string{
				"anthropic-version": "2023-06-01",
			},
			Enabled:  true,
			Priority: 90,
		},
		{
			ID:       "huggingface",
			Name:     "Hugging Face",
			Type:     ServiceTypeAI,
			Provider: "huggingface",
			BaseURL:  "https://api-inference.huggingface.co",
			Timeout:  120 * time.Second,
			Enabled:  true,
			Priority: 80,
		},
		
		// Version Control Services
		{
			ID:       "github",
			Name:     "GitHub",
			Type:     ServiceTypeVCS,
			Provider: "github",
			BaseURL:  "https://api.github.com",
			Timeout:  30 * time.Second,
			Headers: map[string]string{
				"Accept": "application/vnd.github.v3+json",
			},
			Enabled:  true,
			Priority: 100,
		},
		{
			ID:       "gitlab",
			Name:     "GitLab",
			Type:     ServiceTypeVCS,
			Provider: "gitlab",
			BaseURL:  "https://gitlab.com/api/v4",
			Timeout:  30 * time.Second,
			Enabled:  true,
			Priority: 90,
		},
		
		// Messaging Services
		{
			ID:       "slack",
			Name:     "Slack",
			Type:     ServiceTypeMessaging,
			Provider: "slack",
			BaseURL:  "https://slack.com/api",
			Timeout:  10 * time.Second,
			Enabled:  true,
			Priority: 100,
		},
		{
			ID:       "discord",
			Name:     "Discord",
			Type:     ServiceTypeMessaging,
			Provider: "discord",
			BaseURL:  "https://discord.com/api/v10",
			Timeout:  10 * time.Second,
			Enabled:  true,
			Priority: 90,
		},
		
		// Storage Services
		{
			ID:       "s3",
			Name:     "Amazon S3",
			Type:     ServiceTypeStorage,
			Provider: "aws",
			BaseURL:  "https://s3.amazonaws.com",
			Timeout:  60 * time.Second,
			Enabled:  true,
			Priority: 100,
		},
		{
			ID:       "gcs",
			Name:     "Google Cloud Storage",
			Type:     ServiceTypeStorage,
			Provider: "google",
			BaseURL:  "https://storage.googleapis.com",
			Timeout:  60 * time.Second,
			Enabled:  true,
			Priority: 90,
		},
		
		// Monitoring Services
		{
			ID:       "prometheus",
			Name:     "Prometheus",
			Type:     ServiceTypeMonitoring,
			Provider: "prometheus",
			BaseURL:  "http://localhost:9090",
			Timeout:  10 * time.Second,
			Enabled:  true,
			Priority: 100,
		},
		{
			ID:       "grafana",
			Name:     "Grafana",
			Type:     ServiceTypeMonitoring,
			Provider: "grafana",
			BaseURL:  "http://localhost:3000",
			Timeout:  10 * time.Second,
			Enabled:  true,
			Priority: 90,
		},
	}
}

// LoadServiceConfigsFromEnv loads service configurations from environment
func LoadServiceConfigsFromEnv(cfg *config.Config) []*ServiceConfig {
	configs := DefaultServiceConfigs()
	
	// In a real implementation, this would read from environment variables
	// or configuration files and update the default configs
	
	return configs
}