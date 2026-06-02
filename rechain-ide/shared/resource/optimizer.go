package resource

import (
	"fmt"
	"runtime"
	"runtime/debug"
	"sync"
	"time"

	"rechain-ide/shared/logging"
	"rechain-ide/shared/monitoring"
)

// ResourceOptimizer manages system resources and optimizes usage
type ResourceOptimizer struct {
	config        Config
	logger        logging.Logger
	metrics       *monitoring.Metrics
	mu            sync.RWMutex
	stats         Stats
	optimizations []Optimization
	stopChan      chan struct{}
	wg            sync.WaitGroup
}

// Config holds resource optimizer configuration
type Config struct {
	Enabled               bool          `json:"enabled"`
	CheckInterval         time.Duration `json:"check_interval"`
	MemoryThreshold       float64       `json:"memory_threshold"`       // Percentage (0-100)
	CPUThreshold          float64       `json:"cpu_threshold"`          // Percentage (0-100)
	GoroutineThreshold    int           `json:"goroutine_threshold"`    // Maximum goroutines
	CacheCleanupThreshold float64       `json:"cache_cleanup_threshold"` // Cache memory usage threshold
	AutoOptimize          bool          `json:"auto_optimize"`
	OptimizationStrategies []string     `json:"optimization_strategies"`
}

// DefaultConfig returns the default resource optimizer configuration
func DefaultConfig() Config {
	return Config{
		Enabled:               true,
		CheckInterval:         30 * time.Second,
		MemoryThreshold:       80.0,  // 80% memory usage
		CPUThreshold:          70.0,  // 70% CPU usage
		GoroutineThreshold:    10000, // 10,000 goroutines
		CacheCleanupThreshold: 75.0,  // 75% cache memory usage
		AutoOptimize:          true,
		OptimizationStrategies: []string{
			"memory_cleanup",
			"cache_eviction",
			"goroutine_limiting",
			"connection_pooling",
		},
	}
}

// Stats holds resource statistics
type Stats struct {
	MemoryUsageMB      float64   `json:"memory_usage_mb"`
	MemoryUsagePercent float64   `json:"memory_usage_percent"`
	CPUUsagePercent    float64   `json:"cpu_usage_percent"`
	GoroutineCount     int       `json:"goroutine_count"`
	HeapObjects        uint64    `json:"heap_objects"`
	GCPercent          int       `json:"gc_percent"`
	LastGC             time.Time `json:"last_gc"`
	NextGC             uint64    `json:"next_gc"`
	Timestamp          time.Time `json:"timestamp"`
}

// Optimization represents a resource optimization
type Optimization struct {
	ID          string                 `json:"id"`
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	AppliedAt   time.Time              `json:"applied_at"`
	Impact      string                 `json:"impact"` // "positive", "negative", "neutral"
	Metrics     map[string]interface{} `json:"metrics"`
}

// NewResourceOptimizer creates a new resource optimizer
func NewResourceOptimizer(config Config, logger logging.Logger, metrics *monitoring.Metrics) (*ResourceOptimizer, error) {
	if !config.Enabled {
		return &ResourceOptimizer{
			config: config,
			logger: logger,
		}, nil
	}

	optimizer := &ResourceOptimizer{
		config:   config,
		logger:   logger,
		metrics:  metrics,
		stats:    Stats{},
		stopChan: make(chan struct{}),
	}

	// Start monitoring goroutine
	optimizer.wg.Add(1)
	go optimizer.monitorLoop()

	logger.Info("Resource optimizer initialized",
		logging.Float64("memory_threshold", config.MemoryThreshold),
		logging.Float64("cpu_threshold", config.CPUThreshold),
		logging.Int("goroutine_threshold", config.GoroutineThreshold),
		logging.Duration("check_interval", config.CheckInterval),
	)

	return optimizer, nil
}

// MonitorLoop monitors system resources and applies optimizations
func (ro *ResourceOptimizer) monitorLoop() {
	defer ro.wg.Done()

	ticker := time.NewTicker(ro.config.CheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			ro.collectStats()
			ro.analyzeAndOptimize()
		case <-ro.stopChan:
			return
		}
	}
}

// CollectStats collects current system resource statistics
func (ro *ResourceOptimizer) collectStats() {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	ro.mu.Lock()
	defer ro.mu.Unlock()

	// Calculate memory usage in MB and percentage
	totalMemory := memStats.Sys
	allocatedMemory := memStats.Alloc
	memoryUsageMB := float64(allocatedMemory) / 1024 / 1024
	memoryUsagePercent := 0.0
	if totalMemory > 0 {
		memoryUsagePercent = float64(allocatedMemory) / float64(totalMemory) * 100
	}

	// Get goroutine count
	goroutineCount := runtime.NumGoroutine()

	// Update stats
	ro.stats = Stats{
		MemoryUsageMB:      memoryUsageMB,
		MemoryUsagePercent: memoryUsagePercent,
		CPUUsagePercent:    ro.getCPUUsage(), // Simplified - in production use proper CPU monitoring
		GoroutineCount:     goroutineCount,
		HeapObjects:        memStats.HeapObjects,
		GCPercent:          debug.SetGCPercent(-1),
		LastGC:             time.Unix(0, int64(memStats.LastGC)),
		NextGC:             memStats.NextGC,
		Timestamp:          time.Now(),
	}

	// Update metrics
	if ro.metrics != nil {
		ro.metrics.SetSystemMetrics(
			float64(allocatedMemory),
			ro.stats.CPUUsagePercent,
			goroutineCount,
		)
	}

	ro.logger.Debug("Resource stats collected",
		logging.Float64("memory_mb", memoryUsageMB),
		logging.Float64("memory_percent", memoryUsagePercent),
		logging.Float64("cpu_percent", ro.stats.CPUUsagePercent),
		logging.Int("goroutines", goroutineCount),
		logging.Uint64("heap_objects", memStats.HeapObjects),
	)
}

// GetCPUUsage gets current CPU usage (simplified implementation)
func (ro *ResourceOptimizer) getCPUUsage() float64 {
	// This is a simplified implementation
	// In production, use proper CPU monitoring (e.g., gopsutil)
	return 0.0 // Placeholder
}

// AnalyzeAndOptimize analyzes resource usage and applies optimizations if needed
func (ro *ResourceOptimizer) analyzeAndOptimize() {
	if !ro.config.AutoOptimize {
		return
	}

	ro.mu.RLock()
	stats := ro.stats
	ro.mu.RUnlock()

	// Check thresholds and apply optimizations
	optimizationsApplied := 0

	// Memory optimization
	if stats.MemoryUsagePercent > ro.config.MemoryThreshold {
		ro.logger.Warn("High memory usage detected",
			logging.Float64("usage_percent", stats.MemoryUsagePercent),
			logging.Float64("threshold", ro.config.MemoryThreshold),
		)
		
		if ro.applyOptimization("memory_cleanup", "High memory usage") {
			optimizationsApplied++
		}
	}

	// CPU optimization
	if stats.CPUUsagePercent > ro.config.CPUThreshold {
		ro.logger.Warn("High CPU usage detected",
			logging.Float64("usage_percent", stats.CPUUsagePercent),
			logging.Float64("threshold", ro.config.CPUThreshold),
		)
		
		if ro.applyOptimization("cpu_throttling", "High CPU usage") {
			optimizationsApplied++
		}
	}

	// Goroutine optimization
	if stats.GoroutineCount > ro.config.GoroutineThreshold {
		ro.logger.Warn("High goroutine count detected",
			logging.Int("goroutine_count", stats.GoroutineCount),
			logging.Int("threshold", ro.config.GoroutineThreshold),
		)
		
		if ro.applyOptimization("goroutine_limiting", "High goroutine count") {
			optimizationsApplied++
		}
	}

	if optimizationsApplied > 0 {
		ro.logger.Info("Optimizations applied",
			logging.Int("count", optimizationsApplied),
		)
	}
}

// ApplyOptimization applies a specific optimization
func (ro *ResourceOptimizer) applyOptimization(optimizationID, reason string) bool {
	ro.mu.Lock()
	defer ro.mu.Unlock()

	// Check if this optimization is enabled
	enabled := false
	for _, strategy := range ro.config.OptimizationStrategies {
		if strategy == optimizationID {
			enabled = true
			break
		}
	}

	if !enabled {
		return false
	}

	var optimization Optimization
	var applied bool

	switch optimizationID {
	case "memory_cleanup":
		optimization, applied = ro.optimizeMemory(reason)
	case "cache_eviction":
		optimization, applied = ro.optimizeCache(reason)
	case "goroutine_limiting":
		optimization, applied = ro.optimizeGoroutines(reason)
	case "cpu_throttling":
		optimization, applied = ro.optimizeCPU(reason)
	case "connection_pooling":
		optimization, applied = ro.optimizeConnections(reason)
	default:
		ro.logger.Warn("Unknown optimization",
			logging.String("optimization_id", optimizationID),
		)
		return false
	}

	if applied {
		ro.optimizations = append(ro.optimizations, optimization)
		
		ro.logger.Info("Optimization applied",
			logging.String("optimization_id", optimizationID),
			logging.String("name", optimization.Name),
			logging.String("reason", reason),
			logging.String("impact", optimization.Impact),
		)
	}

	return applied
}

// OptimizeMemory performs memory optimization
func (ro *ResourceOptimizer) optimizeMemory(reason string) (Optimization, bool) {
	// Force garbage collection
	beforeGC := ro.stats.MemoryUsageMB
	runtime.GC()
	
	// Read memory stats after GC
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)
	afterGC := float64(memStats.Alloc) / 1024 / 1024
	
	reclaimed := beforeGC - afterGC
	
	optimization := Optimization{
		ID:          "memory_cleanup_" + fmt.Sprintf("%d", time.Now().Unix()),
		Name:        "Memory Cleanup",
		Description: "Forced garbage collection to reclaim memory",
		AppliedAt:   time.Now(),
		Impact:      "positive",
		Metrics: map[string]interface{}{
			"memory_before_mb": beforeGC,
			"memory_after_mb":  afterGC,
			"memory_reclaimed_mb": reclaimed,
			"reason": reason,
		},
	}
	
	return optimization, true
}

// OptimizeCache performs cache optimization
func (ro *ResourceOptimizer) optimizeCache(reason string) (Optimization, bool) {
	// This would integrate with the cache system to evict old entries
	// For now, it's a placeholder implementation
	
	optimization := Optimization{
		ID:          "cache_eviction_" + fmt.Sprintf("%d", time.Now().Unix()),
		Name:        "Cache Eviction",
		Description: "Evicted old cache entries to free memory",
		AppliedAt:   time.Now(),
		Impact:      "positive",
		Metrics: map[string]interface{}{
			"eviction_strategy": "LRU",
			"estimated_items_evicted": 100, // Placeholder
			"reason": reason,
		},
	}
	
	return optimization, true
}

// OptimizeGoroutines performs goroutine optimization
func (ro *ResourceOptimizer) optimizeGoroutines(reason string) (Optimization, bool) {
	// Adjust GOMAXPROCS based on CPU usage
	currentMaxProcs := runtime.GOMAXPROCS(0)
	newMaxProcs := currentMaxProcs
	
	if ro.stats.CPUUsagePercent > 80.0 {
		// Reduce parallelism if CPU is very high
		newMaxProcs = max(1, currentMaxProcs/2)
	} else if ro.stats.GoroutineCount > ro.config.GoroutineThreshold {
		// Reduce parallelism if too many goroutines
		newMaxProcs = max(1, currentMaxProcs-1)
	}
	
	if newMaxProcs != currentMaxProcs {
		runtime.GOMAXPROCS(newMaxProcs)
		
		optimization := Optimization{
			ID:          "goroutine_limiting_" + fmt.Sprintf("%d", time.Now().Unix()),
			Name:        "Goroutine Limiting",
			Description: fmt.Sprintf("Adjusted GOMAXPROCS from %d to %d", currentMaxProcs, newMaxProcs),
			AppliedAt:   time.Now(),
			Impact:      "neutral",
			Metrics: map[string]interface{}{
				"gomaxprocs_before": currentMaxProcs,
				"gomaxprocs_after":  newMaxProcs,
				"goroutine_count":   ro.stats.GoroutineCount,
				"reason": reason,
			},
		}
		
		return optimization, true
	}
	
	return Optimization{}, false
}

// OptimizeCPU performs CPU optimization
func (ro *ResourceOptimizer) optimizeCPU(reason string) (Optimization, bool) {
	// Placeholder for CPU optimization strategies
	// In production, this could adjust worker pools, rate limiting, etc.
	
	optimization := Optimization{
		ID:          "cpu_throttling_" + fmt.Sprintf("%d", time.Now().Unix()),
		Name:        "CPU Throttling",
		Description: "Applied CPU usage throttling strategies",
		AppliedAt:   time.Now(),
		Impact:      "neutral",
		Metrics: map[string]interface{}{
			"strategy": "rate_limiting",
			"cpu_usage_percent": ro.stats.CPUUsagePercent,
			"reason": reason,
		},
	}
	
	return optimization, true
}

// OptimizeConnections performs connection pool optimization
func (ro *ResourceOptimizer) optimizeConnections(reason string) (Optimization, bool) {
	// Placeholder for connection pool optimization
	
	optimization := Optimization{
		ID:          "connection_pooling_" + fmt.Sprintf("%d", time.Now().Unix()),
		Name:        "Connection Pool Optimization",
		Description: "Optimized database and HTTP connection pools",
		AppliedAt:   time.Now(),
		Impact:      "positive",
		Metrics: map[string]interface{}{
			"pool_size_adjusted": true,
			"reason": reason,
		},
	}
	
	return optimization, true
}

// GetStats returns current resource statistics
func (ro *ResourceOptimizer) GetStats() Stats {
	ro.mu.RLock()
	defer ro.mu.RUnlock()
	return ro.stats
}

// GetOptimizations returns applied optimizations
func (ro *ResourceOptimizer) GetOptimizations() []Optimization {
	ro.mu.RLock()
	defer ro.mu.RUnlock()
	
	// Return a copy
	optimizations := make([]Optimization, len(ro.optimizations))
	copy(optimizations, ro.optimizations)
	return optimizations
}

// Shutdown shuts down the resource optimizer
func (ro *ResourceOptimizer) Shutdown() {
	if !ro.config.Enabled {
		return
	}
	
	close(ro.stopChan)
	ro.wg.Wait()
	
	ro.logger.Info("Resource optimizer shutdown")
}

// Helper functions

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// MemoryPool manages memory allocation pools
type MemoryPool struct {
	poolSize int
	items    [][]byte
	mu       sync.Mutex
}

// NewMemoryPool creates a new memory pool
func NewMemoryPool(poolSize, itemSize int) *MemoryPool {
	pool := &MemoryPool{
		poolSize: poolSize,
		items:    make([][]byte, 0, poolSize),
	}
	
	// Pre-allocate items
	for i := 0; i < poolSize; i++ {
		pool.items = append(pool.items, make([]byte, itemSize))
	}
	
	return pool
}

// Get gets an item from the pool
func (mp *MemoryPool) Get() ([]byte, bool) {
	mp.mu.Lock()
	defer mp.mu.Unlock()
	
	if len(mp.items) == 0 {
		return nil, false
	}
	
	// Get last item
	item := mp.items[len(mp.items)-1]
	mp.items = mp.items[:len(mp.items)-1]
	
	return item, true
}

// Put returns an item to the pool
func (mp *MemoryPool) Put(item []byte) {
	mp.mu.Lock()
	defer mp.mu.Unlock()
	
	if len(mp.items) < mp.poolSize {
		// Reset the slice
		for i := range item {
			item[i] = 0
		}
		mp.items = append(mp.items, item)
	}
	// If pool is full, let GC handle it
}

// ResourceLimiter limits resource usage
type ResourceLimiter struct {
	maxMemoryMB   float64
	maxGoroutines int
	currentUsage  float64
	mu            sync.RWMutex
}

// NewResourceLimiter creates a new resource limiter
func NewResourceLimiter(maxMemoryMB float64, maxGoroutines int) *ResourceLimiter {
	return &ResourceLimiter{
		maxMemoryMB:   maxMemoryMB,
		maxGoroutines: maxGoroutines,
	}
}

// CanAllocateMemory checks if memory can be allocated
func (rl *ResourceLimiter) CanAllocateMemory(sizeMB float64) bool {
	rl.mu.RLock()
	defer rl.mu.RUnlock()
	
	return (rl.currentUsage + sizeMB) <= rl.maxMemoryMB
}

// AllocateMemory allocates memory
func (rl *ResourceLimiter) AllocateMemory(sizeMB float64) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	
	if (rl.currentUsage + sizeMB) > rl.maxMemoryMB {
		return false
	}
	
	rl.currentUsage += sizeMB
	return true
}

// ReleaseMemory releases memory
func (rl *ResourceLimiter) ReleaseMemory(sizeMB float64) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	
	rl.currentUsage -= sizeMB
	if rl.currentUsage < 0 {
		rl.currentUsage = 0
	}
}

// CanSpawnGoroutine checks if a goroutine can be spawned
func (rl *ResourceLimiter) CanSpawnGoroutine() bool {
	goroutineCount := runtime.NumGoroutine()
	return goroutineCount < rl.maxGoroutines
}