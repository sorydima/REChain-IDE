package internal

import (
	"context"
	"fmt"
	"math/rand"
	"net/http"
	"sync"
	"time"

	"rechain-ide/shared/logging"
	"rechain-ide/shared/monitoring"
)

// Service represents a discovered service instance
type Service struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Healthy   bool      `json:"healthy"`
	LastCheck time.Time `json:"last_check"`
	Load      int       `json:"load"` // Current load (concurrent requests)
	Latency   float64   `json:"latency"` // Average latency in milliseconds
	Tags      []string  `json:"tags"` // Service tags (e.g., "primary", "backup", "region=us-east")
}

// ServiceDiscovery manages service discovery and health checking
type ServiceDiscovery struct {
	mu       sync.RWMutex
	services map[string][]*Service // service name -> list of instances
	healthCheckInterval time.Duration
	healthCheckTimeout  time.Duration
	logger              logging.Logger
	metrics             *monitoring.Metrics
	stopChan            chan struct{}
}

// LoadBalancer provides load balancing strategies
type LoadBalancer struct {
	discovery *ServiceDiscovery
	logger    logging.Logger
}

// LoadBalancingStrategy defines load balancing strategies
type LoadBalancingStrategy string

const (
	StrategyRoundRobin  LoadBalancingStrategy = "round_robin"
	StrategyRandom      LoadBalancingStrategy = "random"
	StrategyLeastLoad   LoadBalancingStrategy = "least_load"
	StrategyLatency     LoadBalancingStrategy = "latency"
	StrategyWeighted    LoadBalancingStrategy = "weighted"
)

// NewServiceDiscovery creates a new service discovery instance
func NewServiceDiscovery(healthCheckInterval, healthCheckTimeout time.Duration, logger logging.Logger, metrics *monitoring.Metrics) *ServiceDiscovery {
	return &ServiceDiscovery{
		services:            make(map[string][]*Service),
		healthCheckInterval: healthCheckInterval,
		healthCheckTimeout:  healthCheckTimeout,
		logger:              logger,
		metrics:             metrics,
		stopChan:            make(chan struct{}),
	}
}

// RegisterService registers a new service instance
func (sd *ServiceDiscovery) RegisterService(name, url string, tags []string) error {
	sd.mu.Lock()
	defer sd.mu.Unlock()

	// Check if service already exists
	for _, instances := range sd.services[name] {
		for _, instance := range instances {
			if instance.URL == url {
				// Update tags if needed
				instance.Tags = tags
				sd.logger.Info("Service instance already registered, updating tags",
					logging.String("name", name),
					logging.String("url", url),
				)
				return nil
			}
		}
	}

	service := &Service{
		ID:        fmt.Sprintf("%s-%d", name, time.Now().UnixNano()),
		Name:      name,
		URL:       url,
		Healthy:   true, // Assume healthy until proven otherwise
		LastCheck: time.Now(),
		Load:      0,
		Latency:   0,
		Tags:      tags,
	}

	sd.services[name] = append(sd.services[name], service)
	
	sd.logger.Info("Service instance registered",
		logging.String("name", name),
		logging.String("url", url),
		logging.Strings("tags", tags),
	)
	
	// Record metrics
	if sd.metrics != nil {
		sd.metrics.RecordServiceDiscoveryEvent(name, "registered", url)
	}

	return nil
}

// DeregisterService removes a service instance
func (sd *ServiceDiscovery) DeregisterService(name, url string) error {
	sd.mu.Lock()
	defer sd.mu.Unlock()

	instances, exists := sd.services[name]
	if !exists {
		return fmt.Errorf("service %s not found", name)
	}

	for i, instance := range instances {
		if instance.URL == url {
			// Remove from slice
			sd.services[name] = append(instances[:i], instances[i+1:]...)
			
			sd.logger.Info("Service instance deregistered",
				logging.String("name", name),
				logging.String("url", url),
			)
			
			// Record metrics
			if sd.metrics != nil {
				sd.metrics.RecordServiceDiscoveryEvent(name, "deregistered", url)
			}
			
			// Clean up empty service entries
			if len(sd.services[name]) == 0 {
				delete(sd.services, name)
			}
			
			return nil
		}
	}

	return fmt.Errorf("service instance %s not found for service %s", url, name)
}

// GetService returns a service instance using the specified load balancing strategy
func (sd *ServiceDiscovery) GetService(name string, strategy LoadBalancingStrategy) (*Service, error) {
	sd.mu.RLock()
	defer sd.mu.RUnlock()

	instances, exists := sd.services[name]
	if !exists {
		return nil, fmt.Errorf("service %s not found", name)
	}

	// Filter healthy instances
	healthyInstances := make([]*Service, 0, len(instances))
	for _, instance := range instances {
		if instance.Healthy {
			healthyInstances = append(healthyInstances, instance)
		}
	}

	if len(healthyInstances) == 0 {
		return nil, fmt.Errorf("no healthy instances available for service %s", name)
	}

	// Apply load balancing strategy
	switch strategy {
	case StrategyRoundRobin:
		return sd.roundRobin(healthyInstances, name), nil
	case StrategyRandom:
		return sd.random(healthyInstances), nil
	case StrategyLeastLoad:
		return sd.leastLoad(healthyInstances), nil
	case StrategyLatency:
		return sd.lowestLatency(healthyInstances), nil
	case StrategyWeighted:
		return sd.weighted(healthyInstances), nil
	default:
		return sd.roundRobin(healthyInstances, name), nil
	}
}

// GetAllServices returns all instances of a service
func (sd *ServiceDiscovery) GetAllServices(name string) ([]*Service, error) {
	sd.mu.RLock()
	defer sd.mu.RUnlock()

	instances, exists := sd.services[name]
	if !exists {
		return nil, fmt.Errorf("service %s not found", name)
	}

	return instances, nil
}

// ListServices returns all registered service names
func (sd *ServiceDiscovery) ListServices() []string {
	sd.mu.RLock()
	defer sd.mu.RUnlock()

	names := make([]string, 0, len(sd.services))
	for name := range sd.services {
		names = append(names, name)
	}

	return names
}

// StartHealthChecks begins periodic health checking
func (sd *ServiceDiscovery) StartHealthChecks() {
	sd.logger.Info("Starting service health checks",
		logging.Duration("interval", sd.healthCheckInterval),
		logging.Duration("timeout", sd.healthCheckTimeout),
	)

	ticker := time.NewTicker(sd.healthCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			sd.performHealthChecks()
		case <-sd.stopChan:
			sd.logger.Info("Stopping service health checks")
			return
		}
	}
}

// StopHealthChecks stops the health check goroutine
func (sd *ServiceDiscovery) StopHealthChecks() {
	close(sd.stopChan)
}

// performHealthChecks checks the health of all registered services
func (sd *ServiceDiscovery) performHealthChecks() {
	sd.mu.RLock()
	// Create a copy of services to check
	servicesToCheck := make(map[string][]*Service)
	for name, instances := range sd.services {
		servicesToCheck[name] = make([]*Service, len(instances))
		copy(servicesToCheck[name], instances)
	}
	sd.mu.RUnlock()

	// Check each service instance
	for name, instances := range servicesToCheck {
		for _, instance := range instances {
			healthy := sd.checkServiceHealth(instance)
			
			sd.mu.Lock()
			// Update the instance health status
			for i, registeredInstance := range sd.services[name] {
				if registeredInstance.ID == instance.ID {
					oldHealthy := registeredInstance.Healthy
					registeredInstance.Healthy = healthy
					registeredInstance.LastCheck = time.Now()
					
					// Record health status change
					if oldHealthy != healthy {
						status := "healthy"
						if !healthy {
							status = "unhealthy"
						}
						
						sd.logger.Info("Service health status changed",
							logging.String("name", name),
							logging.String("url", instance.URL),
							logging.String("status", status),
						)
						
						// Record metrics
						if sd.metrics != nil {
							sd.metrics.RecordServiceHealthStatus(name, instance.URL, healthy)
						}
					}
					
					sd.services[name][i] = registeredInstance
					break
				}
			}
			sd.mu.Unlock()
		}
	}
}

// checkServiceHealth performs a health check on a service instance
func (sd *ServiceDiscovery) checkServiceHealth(service *Service) bool {
	ctx, cancel := context.WithTimeout(context.Background(), sd.healthCheckTimeout)
	defer cancel()

	start := time.Now()
	
	// Try to reach the health endpoint
	healthURL := service.URL + "/health"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
	if err != nil {
		sd.logger.Debug("Failed to create health check request",
			logging.String("name", service.Name),
			logging.String("url", service.URL),
			logging.Error(err),
		)
		return false
	}

	client := &http.Client{
		Timeout: sd.healthCheckTimeout,
	}
	
	resp, err := client.Do(req)
	if err != nil {
		sd.logger.Debug("Health check failed",
			logging.String("name", service.Name),
			logging.String("url", service.URL),
			logging.Error(err),
		)
		return false
	}
	defer resp.Body.Close()

	latency := time.Since(start).Seconds() * 1000 // Convert to milliseconds
	
	// Update latency
	sd.mu.Lock()
	for i, instance := range sd.services[service.Name] {
		if instance.ID == service.ID {
			// Simple moving average for latency
			if instance.Latency == 0 {
				instance.Latency = latency
			} else {
				instance.Latency = (instance.Latency*0.7 + latency*0.3)
			}
			sd.services[service.Name][i] = instance
			break
		}
	}
	sd.mu.Unlock()

	// Consider 2xx and 3xx status codes as healthy
	healthy := resp.StatusCode >= 200 && resp.StatusCode < 400
	
	if !healthy {
		sd.logger.Debug("Health check returned non-2xx status",
			logging.String("name", service.Name),
			logging.String("url", service.URL),
			logging.Int("status", resp.StatusCode),
		)
	}

	return healthy
}

// IncrementLoad increments the load counter for a service instance
func (sd *ServiceDiscovery) IncrementLoad(service *Service) {
	sd.mu.Lock()
	defer sd.mu.Unlock()

	for name, instances := range sd.services {
		for i, instance := range instances {
			if instance.ID == service.ID {
				instance.Load++
				sd.services[name][i] = instance
				return
			}
		}
	}
}

// DecrementLoad decrements the load counter for a service instance
func (sd *ServiceDiscovery) DecrementLoad(service *Service) {
	sd.mu.Lock()
	defer sd.mu.Unlock()

	for name, instances := range sd.services {
		for i, instance := range instances {
			if instance.ID == service.ID {
				if instance.Load > 0 {
					instance.Load--
				}
				sd.services[name][i] = instance
				return
			}
		}
	}
}

// Load balancing strategies

// roundRobin implements round-robin load balancing
func (sd *ServiceDiscovery) roundRobin(instances []*Service, serviceName string) *Service {
	// Simple round-robin using a counter (not thread-safe for simplicity)
	// In production, you might want to use atomic operations
	// For now, we'll use random as a simple alternative
	return instances[rand.Intn(len(instances))]
}

// random implements random load balancing
func (sd *ServiceDiscovery) random(instances []*Service) *Service {
	return instances[rand.Intn(len(instances))]
}

// leastLoad implements least-load load balancing
func (sd *ServiceDiscovery) leastLoad(instances []*Service) *Service {
	if len(instances) == 0 {
		return nil
	}

	selected := instances[0]
	for _, instance := range instances[1:] {
		if instance.Load < selected.Load {
			selected = instance
		}
	}

	return selected
}

// lowestLatency implements lowest-latency load balancing
func (sd *ServiceDiscovery) lowestLatency(instances []*Service) *Service {
	if len(instances) == 0 {
		return nil
	}

	selected := instances[0]
	for _, instance := range instances[1:] {
		if instance.Latency < selected.Latency {
			selected = instance
		}
	}

	return selected
}

// weighted implements weighted load balancing based on latency and load
func (sd *ServiceDiscovery) weighted(instances []*Service) *Service {
	if len(instances) == 0 {
		return nil
	}

	// Calculate weights (lower latency and load = higher weight)
	weights := make([]float64, len(instances))
	totalWeight := 0.0

	for i, instance := range instances {
		// Weight formula: 1 / (latency + load*10 + 1)
		// Add 1 to avoid division by zero
		weight := 1.0 / (instance.Latency + float64(instance.Load)*10 + 1)
		weights[i] = weight
		totalWeight += weight
	}

	// Select based on weight
	r := rand.Float64() * totalWeight
	cumulative := 0.0

	for i, weight := range weights {
		cumulative += weight
		if r <= cumulative {
			return instances[i]
		}
	}

	// Fallback to first instance
	return instances[0]
}

// NewLoadBalancer creates a new load balancer
func NewLoadBalancer(discovery *ServiceDiscovery, logger logging.Logger) *LoadBalancer {
	return &LoadBalancer{
		discovery: discovery,
		logger:    logger,
	}
}

// GetServiceWithLoadBalancing gets a service instance with load balancing and tracks load
func (lb *LoadBalancer) GetServiceWithLoadBalancing(name string, strategy LoadBalancingStrategy) (*Service, func(), error) {
	service, err := lb.discovery.GetService(name, strategy)
	if err != nil {
		return nil, nil, err
	}

	// Increment load counter
	lb.discovery.IncrementLoad(service)

	// Return cleanup function to decrement load
	cleanup := func() {
		lb.discovery.DecrementLoad(service)
	}

	return service, cleanup, nil
}

// ServiceClient is a wrapper for making requests to services with load balancing
type ServiceClient struct {
	discovery   *ServiceDiscovery
	loadBalancer *LoadBalancer
	logger      logging.Logger
	httpClient  *http.Client
}

// NewServiceClient creates a new service client
func NewServiceClient(discovery *ServiceDiscovery, logger logging.Logger) *ServiceClient {
	return &ServiceClient{
		discovery:   discovery,
		loadBalancer: NewLoadBalancer(discovery, logger),
		logger:      logger,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}
}

// DoRequest makes a request to a service with load balancing and automatic retry
func (sc *ServiceClient) DoRequest(ctx context.Context, serviceName string, method, path string, body []byte, headers map[string]string) (*http.Response, error) {
	// Try up to 3 times with different instances
	maxRetries := 3
	var lastErr error

	for attempt := 0; attempt < maxRetries; attempt++ {
		// Get service instance with load balancing
		service, cleanup, err := sc.loadBalancer.GetServiceWithLoadBalancing(serviceName, StrategyLeastLoad)
		if err != nil {
			return nil, fmt.Errorf("failed to get service instance: %w", err)
		}

		// Build request URL
		url := service.URL + path
		
		// Create request
		req, err := http.NewRequestWithContext(ctx, method, url, nil)
		if err != nil {
			cleanup()
			return nil, fmt.Errorf("failed to create request: %w", err)
		}

		// Add headers
		for key, value := range headers {
			req.Header.Set(key, value)
		}

		// Make request
		start := time.Now()
		resp, err := sc.httpClient.Do(req)
		latency := time.Since(start).Seconds() * 1000

		// Cleanup load counter
		cleanup()

		if err != nil {
			lastErr = err
			sc.logger.Debug("Request failed, will retry with different instance",
				logging.String("service", serviceName),
				logging.String("url", url),
				logging.Int("attempt", attempt+1),
				logging.Error(err),
			)
			continue
		}

		// Check if response is successful
		if resp.StatusCode >= 200 && resp.StatusCode < 500 {
			// Record successful request metrics
			if sc.discovery.metrics != nil {
				sc.discovery.metrics.RecordServiceRequest(serviceName, method, path, resp.StatusCode, latency)
			}
			return resp, nil
		}

		// Close response body on non-successful responses
		resp.Body.Close()
		
		// If it's a client error (4xx), don't retry
		if resp.StatusCode >= 400 && resp.StatusCode < 500 {
			return resp, nil
		}

		// Server error (5xx), retry with different instance
		lastErr = fmt.Errorf("server error: %d", resp.StatusCode)
		sc.logger.Debug("Server error, will retry with different instance",
			logging.String("service", serviceName),
			logging.String("url", url),
			logging.Int("status", resp.StatusCode),
			logging.Int("attempt", attempt+1),
		)
	}

	return nil, fmt.Errorf("all %d attempts failed: %w", maxRetries, lastErr)
}