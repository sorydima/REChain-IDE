package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"rechain-ide/shared/logging"
)

// DistributedCache provides distributed caching with synchronization
type DistributedCache struct {
	client    *redis.Client
	config    Config
	logger    logging.Logger
	pubsub    *redis.PubSub
	mu        sync.RWMutex
	listeners map[string][]CacheListener
	stats     Stats
}

// CacheListener is a callback for cache synchronization events
type CacheListener func(ctx context.Context, key string, value []byte, eventType string)

// NewDistributedCache creates a new distributed cache using Redis
func NewDistributedCache(config Config, logger logging.Logger) (*DistributedCache, error) {
	if config.Type != "redis" {
		return nil, fmt.Errorf("distributed cache requires redis type, got: %s", config.Type)
	}

	// Create Redis client
	client := redis.NewClient(&redis.Options{
		Addr:         fmt.Sprintf("%s:%d", config.Host, config.Port),
		Password:     config.Password,
		DB:           config.DB,
		PoolSize:     config.PoolSize,
		MinIdleConns: config.MinIdleConns,
		DialTimeout:  config.DialTimeout,
		ReadTimeout:  config.ReadTimeout,
		WriteTimeout: config.WriteTimeout,
	})

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to Redis: %w", err)
	}

	dc := &DistributedCache{
		client:    client,
		config:    config,
		logger:    logger,
		listeners: make(map[string][]CacheListener),
		stats: Stats{
			Timestamp: time.Now(),
		},
	}

	// Subscribe to cache synchronization channel
	dc.pubsub = client.Subscribe(ctx, "cache:sync")
	go dc.listenForSyncEvents()

	// Start stats collection
	go dc.collectStats()

	logger.Info("Distributed cache initialized",
		logging.String("host", config.Host),
		logging.Int("port", config.Port),
		logging.Int("db", config.DB),
	)

	return dc, nil
}

// Get retrieves a value from cache
func (dc *DistributedCache) Get(ctx context.Context, key string) ([]byte, error) {
	start := time.Now()
	data, err := dc.client.Get(ctx, key).Bytes()
	elapsed := time.Since(start)

	dc.mu.Lock()
	if err == nil {
		dc.stats.Hits++
	} else if err == redis.Nil {
		dc.stats.Misses++
		err = ErrCacheMiss
	}
	dc.stats.HitRate = calculateHitRate(dc.stats.Hits, dc.stats.Misses)
	dc.mu.Unlock()

	dc.logger.Debug("Cache get operation",
		logging.String("key", key),
		logging.Bool("hit", err == nil),
		logging.Duration("duration", elapsed),
	)

	return data, err
}

// Set stores a value in cache with expiration
func (dc *DistributedCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	start := time.Now()
	
	if ttl <= 0 {
		ttl = dc.config.DefaultTTL
	}

	err := dc.client.Set(ctx, key, value, ttl).Err()
	elapsed := time.Since(start)

	if err == nil {
		// Publish synchronization event
		dc.publishSyncEvent(ctx, "set", key, value)
		
		dc.mu.Lock()
		dc.stats.Size += int64(len(value))
		dc.stats.Items++
		dc.mu.Unlock()
	}

	dc.logger.Debug("Cache set operation",
		logging.String("key", key),
		logging.Int("value_size", len(value)),
		logging.Duration("ttl", ttl),
		logging.Duration("duration", elapsed),
	)

	return err
}

// Delete removes a value from cache
func (dc *DistributedCache) Delete(ctx context.Context, key string) error {
	start := time.Now()
	
	deleted, err := dc.client.Del(ctx, key).Result()
	elapsed := time.Since(start)

	if err == nil && deleted > 0 {
		// Publish synchronization event
		dc.publishSyncEvent(ctx, "delete", key, nil)
		
		dc.mu.Lock()
		dc.stats.Items--
		// Note: We can't accurately track size on delete without reading the value
		dc.mu.Unlock()
	}

	dc.logger.Debug("Cache delete operation",
		logging.String("key", key),
		logging.Int64("deleted", deleted),
		logging.Duration("duration", elapsed),
	)

	return err
}

// Exists checks if a key exists in cache
func (dc *DistributedCache) Exists(ctx context.Context, key string) (bool, error) {
	exists, err := dc.client.Exists(ctx, key).Result()
	return exists > 0, err
}

// Clear clears the entire cache (use with caution in distributed environment)
func (dc *DistributedCache) Clear(ctx context.Context) error {
	start := time.Now()
	
	// Use FLUSHDB to clear current database
	err := dc.client.FlushDB(ctx).Err()
	elapsed := time.Since(start)

	if err == nil {
		// Publish synchronization event
		dc.publishSyncEvent(ctx, "clear", "", nil)
		
		dc.mu.Lock()
		dc.stats.Size = 0
		dc.stats.Items = 0
		dc.stats.Evictions = 0
		dc.mu.Unlock()
	}

	dc.logger.Info("Cache cleared",
		logging.Duration("duration", elapsed),
	)

	return err
}

// Stats returns cache statistics
func (dc *DistributedCache) Stats(ctx context.Context) (*Stats, error) {
	dc.mu.RLock()
	stats := dc.stats
	dc.mu.RUnlock()

	// Get Redis info
	info, err := dc.client.Info(ctx, "memory", "stats").Result()
	if err == nil {
		// Parse memory usage from Redis info
		// In a real implementation, we would parse the INFO output
		// For now, just log that we got info (to use the variable)
		_ = info // Use the variable to avoid compilation error
		stats.MemoryUsage = dc.stats.Size
	}

	stats.Timestamp = time.Now()
	stats.HitRate = calculateHitRate(stats.Hits, stats.Misses)

	return &stats, nil
}

// Close closes the cache connection
func (dc *DistributedCache) Close() error {
	if dc.pubsub != nil {
		dc.pubsub.Close()
	}
	return dc.client.Close()
}

// AddListener adds a listener for cache synchronization events
func (dc *DistributedCache) AddListener(keyPattern string, listener CacheListener) {
	dc.mu.Lock()
	defer dc.mu.Unlock()
	
	dc.listeners[keyPattern] = append(dc.listeners[keyPattern], listener)
}

// PublishSyncEvent publishes a cache synchronization event
func (dc *DistributedCache) publishSyncEvent(ctx context.Context, eventType, key string, value []byte) {
	syncEvent := SyncEvent{
		EventType: eventType,
		Key:       key,
		Value:     value,
		Timestamp: time.Now(),
		Source:    "cache-node", // In production, use unique node ID
	}

	data, err := json.Marshal(syncEvent)
	if err != nil {
		dc.logger.Error("Failed to marshal sync event",
			logging.ErrorField(err),
			logging.String("event_type", eventType),
			logging.String("key", key),
		)
		return
	}

	err = dc.client.Publish(ctx, "cache:sync", data).Err()
	if err != nil {
		dc.logger.Error("Failed to publish sync event",
			logging.ErrorField(err),
			logging.String("event_type", eventType),
			logging.String("key", key),
		)
	}
}

// ListenForSyncEvents listens for cache synchronization events
func (dc *DistributedCache) listenForSyncEvents() {
	ch := dc.pubsub.Channel()
	
	for msg := range ch {
		var event SyncEvent
		if err := json.Unmarshal([]byte(msg.Payload), &event); err != nil {
			dc.logger.Error("Failed to unmarshal sync event",
				logging.ErrorField(err),
				logging.String("payload", msg.Payload),
			)
			continue
		}

		dc.handleSyncEvent(context.Background(), event)
	}
}

// HandleSyncEvent processes a synchronization event
func (dc *DistributedCache) handleSyncEvent(ctx context.Context, event SyncEvent) {
	dc.mu.RLock()
	listeners := dc.listeners[event.Key]
	// Also check for pattern matches
	for pattern, patternListeners := range dc.listeners {
		if pattern != event.Key && matchesPattern(event.Key, pattern) {
			listeners = append(listeners, patternListeners...)
		}
	}
	dc.mu.RUnlock()

	// Notify listeners
	for _, listener := range listeners {
		go listener(ctx, event.Key, event.Value, event.EventType)
	}

	dc.logger.Debug("Processed sync event",
		logging.String("event_type", event.EventType),
		logging.String("key", event.Key),
		logging.String("source", event.Source),
	)
}

// CollectStats periodically collects cache statistics
func (dc *DistributedCache) collectStats() {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for range ticker.C {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		
		// Get memory usage from Redis
		info, err := dc.client.Info(ctx, "memory").Result()
		if err == nil {
			dc.mu.Lock()
			// Parse used_memory from Redis info
			// Simplified parsing - in production use proper parsing
			if len(info) > 0 {
				// Extract used_memory value
				// This is a simplified implementation
				dc.stats.MemoryUsage = dc.stats.Size // Fallback
			}
			dc.mu.Unlock()
		}
		
		cancel()
	}
}

// SyncEvent represents a cache synchronization event
type SyncEvent struct {
	EventType string    `json:"event_type"` // "set", "delete", "clear"
	Key       string    `json:"key"`
	Value     []byte    `json:"value,omitempty"`
	Timestamp time.Time `json:"timestamp"`
	Source    string    `json:"source"`
}

// Helper functions

func calculateHitRate(hits, misses int64) float64 {
	total := hits + misses
	if total == 0 {
		return 0.0
	}
	return float64(hits) / float64(total)
}

func matchesPattern(key, pattern string) bool {
	// Simple pattern matching for now
	// In production, implement proper pattern matching (glob or regex)
	if pattern == "*" {
		return true
	}
	if len(pattern) > 0 && pattern[len(pattern)-1] == '*' {
		return len(key) >= len(pattern)-1 && key[:len(pattern)-1] == pattern[:len(pattern)-1]
	}
	return key == pattern
}

// DistributedCacheManager provides high-level distributed cache operations
type DistributedCacheManager struct {
	cache  *DistributedCache
	config Config
	logger logging.Logger
}

// NewDistributedCacheManager creates a new distributed cache manager
func NewDistributedCacheManager(config Config, logger logging.Logger) (*DistributedCacheManager, error) {
	cache, err := NewDistributedCache(config, logger)
	if err != nil {
		return nil, err
	}

	return &DistributedCacheManager{
		cache:  cache,
		config: config,
		logger: logger,
	}, nil
}

// GetOrSetWithLock retrieves a value from cache, or computes and sets it with distributed lock
func (dcm *DistributedCacheManager) GetOrSetWithLock(ctx context.Context, key string, ttl time.Duration, fn func() (interface{}, error)) (interface{}, error) {
	// Try to get from cache first
	data, err := dcm.cache.Get(ctx, key)
	var result interface{}
	if err == nil {
		// Unmarshal the data
		if err := json.Unmarshal(data, &result); err != nil {
			dcm.logger.Warn("Failed to unmarshal cached value",
				logging.String("key", key),
				logging.ErrorField(err),
			)
			// Continue to compute new value
		} else {
			return result, nil
		}
	}

	// Acquire distributed lock
	lockKey := fmt.Sprintf("lock:%s", key)
	lock, err := dcm.acquireLock(ctx, lockKey, 10*time.Second)
	if err != nil {
		return nil, fmt.Errorf("failed to acquire lock: %w", err)
	}
	defer dcm.releaseLock(ctx, lock)

	// Check cache again (double-check locking)
	data, err = dcm.cache.Get(ctx, key)
	if err == nil {
		if err := json.Unmarshal(data, &result); err == nil {
			return result, nil
		}
	}

	// Compute value
	value, err := fn()
	if err != nil {
		return nil, err
	}

	// Store in cache
	data, err = json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal value: %w", err)
	}
	
	if err := dcm.cache.Set(ctx, key, data, ttl); err != nil {
		dcm.logger.Warn("Failed to cache value",
			logging.String("key", key),
			logging.ErrorField(err),
		)
	}

	return value, nil
}

// AcquireLock acquires a distributed lock
func (dcm *DistributedCacheManager) acquireLock(ctx context.Context, key string, timeout time.Duration) (string, error) {
	lockID := fmt.Sprintf("lock-%d", time.Now().UnixNano())
	
	// Try to acquire lock with SET NX EX
	success, err := dcm.cache.client.SetNX(ctx, key, lockID, timeout).Result()
	if err != nil {
		return "", err
	}
	if !success {
		return "", errors.New("lock already acquired")
	}
	
	return lockID, nil
}

// ReleaseLock releases a distributed lock
func (dcm *DistributedCacheManager) releaseLock(ctx context.Context, lockID string) error {
	// Use Lua script to ensure atomic lock release
	script := `
		if redis.call("get", KEYS[1]) == ARGV[1] then
			return redis.call("del", KEYS[1])
		else
			return 0
		end
	`
	
	_, err := dcm.cache.client.Eval(ctx, script, []string{lockID}, lockID).Result()
	return err
}

// Get returns the underlying cache
func (dcm *DistributedCacheManager) Get() *DistributedCache {
	return dcm.cache
}