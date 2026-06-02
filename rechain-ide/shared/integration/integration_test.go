package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"rechain-ide/shared/auth"
	"rechain-ide/shared/cache"
	"rechain-ide/shared/logging"
	"rechain-ide/shared/monitoring"
)

// TestIntegrationSuite tests integration between shared components
func TestIntegrationSuite(t *testing.T) {
	t.Run("AuthCacheIntegration", testAuthCacheIntegration)
	t.Run("CacheMonitoringIntegration", testCacheMonitoringIntegration)
	t.Run("AuthMonitoringIntegration", testAuthMonitoringIntegration)
	t.Run("EndToEndRequestFlow", testEndToEndRequestFlow)
}

// testAuthCacheIntegration tests integration between auth and cache
func testAuthCacheIntegration(t *testing.T) {
	ctx := context.Background()
	logger := logging.NewLogger("integration-test")
	
	// Create cache manager
	cacheConfig := cache.Config{
		MaxSize:          1000,
		DefaultTTL:       5 * time.Minute,
		CleanupInterval:  1 * time.Minute,
		EvictionPolicy:   cache.LRU,
	}
	
	cacheManager, err := cache.NewCacheManager(cacheConfig, logger)
	if err != nil {
		t.Fatalf("Failed to create cache manager: %v", err)
	}
	
	// Create auth manager
	authConfig := auth.Config{
		SecretKey:       []byte("test-secret-key-123456789012345678901234567890"),
		AccessDuration:  15 * time.Minute,
		RefreshDuration: 7 * 24 * time.Hour,
		Issuer:         "integration-test",
		Audience:       []string{"test-client"},
	}
	
	authManager := auth.NewAuthManager(authConfig, logger)
	
	// Test 1: Cache JWT validation results
	userID := "test-user-123"
	roles := []string{"developer", "viewer"}
	
	// Generate token
	token, err := authManager.GenerateToken(userID, roles)
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}
	
	// Cache the token validation result
	cacheKey := fmt.Sprintf("jwt_validate:%s", token)
	cacheManager.Set(ctx, cacheKey, true, 5*time.Minute)
	
	// Retrieve from cache
	cached, found := cacheManager.Get(ctx, cacheKey)
	if !found {
		t.Error("Token validation result not found in cache")
	}
	
	if cached != true {
		t.Error("Cached value incorrect")
	}
	
	// Test 2: Cache user permissions
	permissions := []auth.Permission{
		{Resource: "tasks", Action: "create"},
		{Resource: "tasks", Action: "read"},
		{Resource: "models", Action: "execute"},
	}
	
	permsKey := fmt.Sprintf("user_perms:%s", userID)
	cacheManager.Set(ctx, permsKey, permissions, 10*time.Minute)
	
	// Test 3: Concurrent access to auth cache
	concurrentTest := func() {
		for i := 0; i < 10; i++ {
			key := fmt.Sprintf("concurrent_test_%d", i)
			cacheManager.Set(ctx, key, fmt.Sprintf("value_%d", i), time.Minute)
			val, found := cacheManager.Get(ctx, key)
			if !found || val != fmt.Sprintf("value_%d", i) {
				t.Errorf("Concurrent test failed for key %s", key)
			}
		}
	}
	
	// Run concurrent tests
	for i := 0; i < 5; i++ {
		go concurrentTest()
	}
	
	// Give time for goroutines to complete
	time.Sleep(100 * time.Millisecond)
	
	t.Log("Auth-cache integration test passed")
}

// testCacheMonitoringIntegration tests integration between cache and monitoring
func testCacheMonitoringIntegration(t *testing.T) {
	ctx := context.Background()
	logger := logging.NewLogger("integration-test")
	
	// Create monitoring
	monitor, err := monitoring.NewMetrics("integration-test")
	if err != nil {
		t.Fatalf("Failed to create monitoring: %v", err)
	}
	
	// Create cache manager
	cacheConfig := cache.Config{
		MaxSize:          100,
		DefaultTTL:       2 * time.Minute,
		CleanupInterval:  30 * time.Second,
		EvictionPolicy:   cache.LRU,
	}
	
	cacheManager, err := cache.NewCacheManager(cacheConfig, logger)
	if err != nil {
		t.Fatalf("Failed to create cache manager: %v", err)
	}
	
	// Record cache operations in monitoring
	start := time.Now()
	
	// Perform cache operations
	for i := 0; i < 50; i++ {
		key := fmt.Sprintf("test_key_%d", i)
		value := fmt.Sprintf("test_value_%d", i)
		
		cacheManager.Set(ctx, key, value, time.Minute)
		
		// Record in monitoring
		monitor.IncCounter("cache_operations_total", map[string]string{
			"operation": "set",
			"cache":     "memory",
		})
	}
	
	// Test cache hits
	hits := 0
	misses := 0
	
	for i := 0; i < 50; i++ {
		key := fmt.Sprintf("test_key_%d", i)
		_, found := cacheManager.Get(ctx, key)
		
		if found {
			hits++
			monitor.IncCounter("cache_operations_total", map[string]string{
				"operation": "get",
				"result":    "hit",
			})
		} else {
			misses++
			monitor.IncCounter("cache_operations_total", map[string]string{
				"operation": "get",
				"result":    "miss",
			})
		}
	}
	
	// Record latency
	latency := time.Since(start).Seconds()
	monitor.ObserveHistogram("cache_operation_latency_seconds", latency, nil)
	
	// Verify monitoring recorded operations
	// Note: In a real test, we would query monitoring metrics
	// For now, we just verify no errors occurred
	
	t.Logf("Cache-monitoring integration test passed: %d hits, %d misses", hits, misses)
}

// testAuthMonitoringIntegration tests integration between auth and monitoring
func testAuthMonitoringIntegration(t *testing.T) {
	logger := logging.NewLogger("integration-test")
	
	// Create monitoring
	monitor, err := monitoring.NewMetrics("integration-test")
	if err != nil {
		t.Fatalf("Failed to create monitoring: %v", err)
	}
	
	// Create auth manager
	authConfig := auth.Config{
		SecretKey:       []byte("test-secret-key-123456789012345678901234567890"),
		AccessDuration:  15 * time.Minute,
		RefreshDuration: 7 * 24 * time.Hour,
		Issuer:         "integration-test",
		Audience:       []string{"test-client"},
	}
	
	authManager := auth.NewAuthManager(authConfig, logger)
	
	// Create test HTTP server with auth middleware
	mux := http.NewServeMux()
	
	// Protected endpoint
	mux.HandleFunc("/protected", func(w http.ResponseWriter, r *http.Request) {
		monitor.IncCounter("protected_endpoint_calls_total", nil)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("protected data"))
	})
	
	// Public endpoint
	mux.HandleFunc("/public", func(w http.ResponseWriter, r *http.Request) {
		monitor.IncCounter("public_endpoint_calls_total", nil)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("public data"))
	})
	
	// Wrap with auth middleware
	handler := authManager.Middleware(mux)
	
	// Create test server
	server := httptest.NewServer(handler)
	defer server.Close()
	
	// Test 1: Access public endpoint (should succeed)
	resp, err := http.Get(server.URL + "/public")
	if err != nil {
		t.Fatalf("Failed to access public endpoint: %v", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200 for public endpoint, got %d", resp.StatusCode)
	}
	
	// Test 2: Access protected endpoint without token (should fail)
	resp, err = http.Get(server.URL + "/protected")
	if err != nil {
		t.Fatalf("Failed to access protected endpoint: %v", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("Expected status 401 for unauthorized access, got %d", resp.StatusCode)
	}
	
	// Test 3: Access protected endpoint with valid token (should succeed)
	token, err := authManager.GenerateToken("test-user", []string{"developer"})
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}
	
	req, err := http.NewRequest("GET", server.URL+"/protected", nil)
	if err != nil {
		t.Fatalf("Failed to create request: %v", err)
	}
	
	req.Header.Set("Authorization", "Bearer "+token)
	
	client := &http.Client{}
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("Failed to access protected endpoint with token: %v", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200 for authorized access, got %d", resp.StatusCode)
	}
	
	t.Log("Auth-monitoring integration test passed")
}

// testEndToEndRequestFlow tests end-to-end request flow with all components
func testEndToEndRequestFlow(t *testing.T) {
	ctx := context.Background()
	logger := logging.NewLogger("integration-test")
	
	// Create all components
	monitor, err := monitoring.NewMetrics("e2e-test")
	if err != nil {
		t.Fatalf("Failed to create monitoring: %v", err)
	}
	
	cacheConfig := cache.Config{
		MaxSize:          1000,
		DefaultTTL:       5 * time.Minute,
		CleanupInterval:  1 * time.Minute,
		EvictionPolicy:   cache.LRU,
	}
	
	cacheManager, err := cache.NewCacheManager(cacheConfig, logger)
	if err != nil {
		t.Fatalf("Failed to create cache manager: %v", err)
	}
	
	authConfig := auth.Config{
		SecretKey:       []byte("test-secret-key-123456789012345678901234567890"),
		AccessDuration:  15 * time.Minute,
		RefreshDuration: 7 * 24 * time.Hour,
		Issuer:         "e2e-test",
		Audience:       []string{"test-client"},
	}
	
	authManager := auth.NewAuthManager(authConfig, logger)
	
	// Create test HTTP server
	mux := http.NewServeMux()
	
	// Complex endpoint that uses all components
	mux.HandleFunc("/api/task", func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		
		// Record request
		monitor.IncCounter("api_requests_total", map[string]string{
			"endpoint": "task",
			"method":   r.Method,
		})
		
		// Check cache first
		cacheKey := "api_task_" + r.URL.Query().Get("id")
		if cached, found := cacheManager.Get(ctx, cacheKey); found {
			// Cache hit
			monitor.IncCounter("cache_hits_total", map[string]string{"endpoint": "task"})
			
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			
			response := map[string]interface{}{
				"data":    cached,
				"cached":  true,
				"latency": time.Since(start).Milliseconds(),
			}
			
			json.NewEncoder(w).Encode(response)
			return
		}
		
		// Cache miss - simulate processing
		time.Sleep(10 * time.Millisecond)
		
		// Generate response
		responseData := map[string]interface{}{
			"id":        r.URL.Query().Get("id"),
			"status":    "completed",
			"result":    "simulated task result",
			"timestamp": time.Now().Unix(),
		}
		
		// Cache the result
		cacheManager.Set(ctx, cacheKey, responseData, 2*time.Minute)
		
		// Record cache miss
		monitor.IncCounter("cache_misses_total", map[string]string{"endpoint": "task"})
		
		// Record latency
		latency := time.Since(start).Seconds()
		monitor.ObserveHistogram("api_request_latency_seconds", latency, map[string]string{
			"endpoint": "task",
		})
		
		// Send response
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		
		response := map[string]interface{}{
			"data":    responseData,
			"cached":  false,
			"latency": time.Since(start).Milliseconds(),
		}
		
		json.NewEncoder(w).Encode(response)
	})
	
	// Wrap with auth middleware
	handler := authManager.Middleware(mux)
	
	// Add monitoring middleware
	handler = monitor.HTTPMiddleware(handler)
	
	// Create test server
	server := httptest.NewServer(handler)
	defer server.Close()
	
	// Generate token for testing
	token, err := authManager.GenerateToken("e2e-test-user", []string{"developer"})
	if err != nil {
		t.Fatalf("Failed to generate token: %v", err)
	}
	
	// Test 1: First request (should be cache miss)
	req, err := http.NewRequest("GET", server.URL+"/api/task?id=test-123", nil)
	if err != nil {
		t.Fatalf("Failed to create request: %v", err)
	}
	
	req.Header.Set("Authorization", "Bearer "+token)
	
	client := &http.Client{}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("Failed to make request: %v", err)
	}
	defer resp.Body.Close()
	
	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected status 200, got %d", resp.StatusCode)
	}
	
	var result1 map[string]interface{}
	if err := json.NewDecoder(resp.Body).Decode(&result1); err != nil {
		t.Fatalf("Failed to decode response: %v", err)
	}
	
	if result1["cached"] != false {
		t.Error("First request should not be cached")
	}
	
	// Test 2: Second request (should be cache hit)
	req2, err := http.NewRequest("GET", server.URL+"/api/task?id=test-123", nil)
	if err != nil {
		t.Fatalf("Failed to create request: %v", err)
	}
	
	req2.Header.Set("Authorization", "Bearer "+token)
	
	resp2, err := client.Do(req2)
	if err != nil {
		t.Fatalf("Failed to make second request: %v", err)
	}
	defer resp2.Body.Close()
	
	var result2 map[string]interface{}
	if err := json.NewDecoder(resp2.Body).Decode(&result2); err != nil {
		t.Fatalf("Failed to decode second response: %v", err)
	}
	
	if result2["cached"] != true {
		t.Error("Second request should be cached")
	}
	
	// Verify cached data is the same
	data1, _ := result1["data"].(map[string]interface{})
	data2, _ := result2["data"].(map[string]interface{})
	
	if data1["id"] != data2["id"] {
		t.Error("Cached data should be the same")
	}
	
	// Test 3: Request without auth (should fail)
	resp3, err := http.Get(server.URL + "/api/task?id=test-456")
	if err != nil {
		t.Fatalf("Failed to make unauthorized request: %v", err)
	}
	defer resp3.Body.Close()
	
	if resp3.StatusCode != http.StatusUnauthorized {
		t.Errorf("Expected status 401 for unauthorized request, got %d", resp3.StatusCode)
	}
	
	t.Log("End-to-end request flow test passed")
}

// TestConcurrentIntegration tests concurrent access to integrated components
func TestConcurrentIntegration(t *testing.T) {
	ctx := context.Background()
	logger := logging.NewLogger("concurrent-integration-test")
	
	// Create components
	cacheConfig := cache.Config{
		MaxSize:          10000,
		DefaultTTL:       5 * time.Minute,
		CleanupInterval:  1 * time.Minute,
		EvictionPolicy:   cache.LRU,
	}
	
	cacheManager, err := cache.NewCacheManager(cacheConfig, logger)
	if err != nil {
		t.Fatalf("Failed to create cache manager: %v", err)
	}
	
	// Concurrent test function
	testFunc := func(id int) {
		for i := 0; i < 100; i++ {
			key := fmt.Sprintf("concurrent_key_%d_%d", id, i)
			value := fmt.Sprintf("concurrent_value_%d_%d", id, i)
			
			// Set value
			cacheManager.Set(ctx, key, value, time.Minute)
			
			// Get value
			retrieved, found := cacheManager.Get(ctx, key)
			if !found {
				t.Errorf("Concurrent test %d: Key not found: %s", id, key)
			}
			
			if retrieved != value {
				t.Errorf("Concurrent test %d: Value mismatch for key %s", id, key)
			}
			
			// Use GetOrSet
			cached, err := cacheManager.GetOrSet(ctx, key, time.Minute, func() (interface{}, error) {
				return "computed_value", nil
			})
			
			if err != nil {
				t.Errorf("Concurrent test %d: GetOrSet failed: %v", id, err)
			}
			
			if cached != value { // Should return existing value, not computed
				t.Errorf("Concurrent test %d: GetOrSet returned wrong value", id)
			}
		}
	}
	
	// Run concurrent tests
	const numGoroutines = 10
	done := make(chan bool, numGoroutines)
	
	for i := 0; i < numGoroutines; i++ {
		go func(id int) {
			testFunc(id)
			done <- true
		}(i)
	}
	
	// Wait for all goroutines to complete
	for i := 0; i < numGoroutines; i++ {
		<-done
	}
	
	t.Log("Concurrent integration test passed")
}