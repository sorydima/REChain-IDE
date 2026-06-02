package resource

import (
	"context"
	"testing"
	"time"

	"rechain-ide/shared/logging"
	"rechain-ide/shared/monitoring"
)

func TestResourceOptimizer(t *testing.T) {
	// Create a test logger
	logger := logging.NewConsoleLogger()

	// Create metrics
	metrics := monitoring.NewMetrics("test", "resource")

	// Create config with short interval for testing
	config := Config{
		Enabled:               true,
		CheckInterval:         100 * time.Millisecond,
		MemoryThreshold:       50.0, // Low threshold to trigger optimization
		CPUThreshold:          50.0,
		GoroutineThreshold:    100,
		CacheCleanupThreshold: 50.0,
		AutoOptimize:          true,
		OptimizationStrategies: []string{
			"memory_cleanup",
			"goroutine_limiting",
		},
	}

	// Create resource optimizer
	optimizer, err := NewResourceOptimizer(config, logger, metrics)
	if err != nil {
		t.Fatalf("Failed to create resource optimizer: %v", err)
	}
	defer optimizer.Shutdown()

	// Wait for at least one monitoring cycle
	time.Sleep(150 * time.Millisecond)

	// Get stats
	stats := optimizer.GetStats()

	// Check that stats were collected
	if stats.Timestamp.IsZero() {
		t.Error("Expected stats to have a timestamp")
	}

	// Check goroutine count (should be > 0)
	if stats.GoroutineCount <= 0 {
		t.Error("Expected positive goroutine count")
	}

	// Get optimizations
	optimizations := optimizer.GetOptimizations()

	// Note: optimizations may or may not have been applied depending on resource usage
	t.Logf("Collected %d optimizations", len(optimizations))
}

func TestResourceOptimizerDisabled(t *testing.T) {
	// Create a test logger
	logger := logging.NewConsoleLogger()

	// Create config with optimizer disabled
	config := Config{
		Enabled: false,
	}

	// Create resource optimizer
	optimizer, err := NewResourceOptimizer(config, logger, nil)
	if err != nil {
		t.Fatalf("Failed to create resource optimizer: %v", err)
	}

	// Shutdown should not panic
	optimizer.Shutdown()
}

func TestMemoryPool(t *testing.T) {
	// Create memory pool
	pool := NewMemoryPool(10, 1024) // 10 items of 1KB each

	// Get item from pool
	item, ok := pool.Get()
	if !ok {
		t.Error("Expected to get item from pool")
	}

	if len(item) != 1024 {
		t.Errorf("Expected item size 1024, got %d", len(item))
	}

	// Return item to pool
	pool.Put(item)

	// Get multiple items
	items := make([][]byte, 0, 10)
	for i := 0; i < 10; i++ {
		item, ok := pool.Get()
		if !ok {
			t.Errorf("Failed to get item %d from pool", i)
			break
		}
		items = append(items, item)
	}

	// Pool should be empty now
	_, ok = pool.Get()
	if ok {
		t.Error("Expected pool to be empty")
	}

	// Return items
	for _, item := range items {
		pool.Put(item)
	}
}

func TestResourceLimiter(t *testing.T) {
	// Create resource limiter
	limiter := NewResourceLimiter(100.0, 1000) // 100MB, 1000 goroutines

	// Test memory allocation
	if !limiter.CanAllocateMemory(50.0) {
		t.Error("Expected to be able to allocate 50MB")
	}

	if !limiter.AllocateMemory(50.0) {
		t.Error("Expected to allocate 50MB")
	}

	if limiter.CanAllocateMemory(60.0) {
		t.Error("Should not be able to allocate 60MB (would exceed 100MB limit)")
	}

	// Release memory
	limiter.ReleaseMemory(30.0)

	if !limiter.CanAllocateMemory(60.0) {
		t.Error("Should be able to allocate 60MB after releasing 30MB")
	}

	// Test goroutine spawning
	// This just checks the function doesn't panic
	canSpawn := limiter.CanSpawnGoroutine()
	if !canSpawn {
		t.Error("Expected to be able to spawn goroutine")
	}
}

func TestOptimizationApplication(t *testing.T) {
	// Create a test logger
	logger := logging.NewConsoleLogger()

	// Create metrics
	metrics := monitoring.NewMetrics("test", "optimization")

	// Create config
	config := DefaultConfig()
	config.CheckInterval = time.Hour // Long interval to prevent auto-optimization
	config.AutoOptimize = false

	// Create resource optimizer
	optimizer, err := NewResourceOptimizer(config, logger, metrics)
	if err != nil {
		t.Fatalf("Failed to create resource optimizer: %v", err)
	}
	defer optimizer.Shutdown()

	// Manually apply an optimization
	applied := optimizer.applyOptimization("memory_cleanup", "test")
	if !applied {
		t.Error("Expected memory cleanup optimization to be applied")
	}

	// Try to apply unknown optimization
	applied = optimizer.applyOptimization("unknown_optimization", "test")
	if applied {
		t.Error("Unknown optimization should not be applied")
	}

	// Get optimizations
	optimizations := optimizer.GetOptimizations()
	if len(optimizations) != 1 {
		t.Errorf("Expected 1 optimization, got %d", len(optimizations))
	}

	if optimizations[0].ID == "" {
		t.Error("Optimization should have an ID")
	}

	if optimizations[0].Name != "Memory Cleanup" {
		t.Errorf("Expected optimization name 'Memory Cleanup', got '%s'", optimizations[0].Name)
	}
}

func TestStatsCollection(t *testing.T) {
	// Create a test logger
	logger := logging.NewConsoleLogger()

	// Create config with optimizer disabled to test stats collection independently
	config := Config{
		Enabled: false,
	}

	// Create resource optimizer
	optimizer, err := NewResourceOptimizer(config, logger, nil)
	if err != nil {
		t.Fatalf("Failed to create resource optimizer: %v", err)
	}

	// Manually collect stats
	optimizer.collectStats()

	// Get stats
	stats := optimizer.GetStats()

	// Check that stats have reasonable values
	if stats.MemoryUsageMB < 0 {
		t.Error("Memory usage should not be negative")
	}

	if stats.GoroutineCount <= 0 {
		t.Error("Should have at least 1 goroutine")
	}

	if stats.Timestamp.IsZero() {
		t.Error("Stats should have a timestamp")
	}
}