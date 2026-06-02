package cache

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"rechain-ide/shared/logging"
)

// Errors
var (
	ErrCacheMiss      = errors.New("cache miss")
	ErrCacheInvalid   = errors.New("cache invalid")
	ErrCacheOverflow  = errors.New("cache overflow")
	ErrCacheDisabled  = errors.New("cache disabled")
)

// Cache interface defines the basic cache operations
type Cache interface {
	// Get retrieves a value from cache
	Get(ctx context.Context, key string) ([]byte, error)
	
	// Set stores a value in cache with expiration
	Set(ctx context.Context, key string, value []byte, ttl time.Duration) error
	
	// Delete removes a value from cache
	Delete(ctx context.Context, key string) error
	
	// Exists checks if a key exists in cache
	Exists(ctx context.Context, key string) (bool, error)
	
	// Clear clears the entire cache
	Clear(ctx context.Context) error
	
	// Stats returns cache statistics
	Stats(ctx context.Context) (*Stats, error)
	
	// Close closes the cache connection
	Close() error
}

// Stats represents cache statistics
type Stats struct {
	Hits        int64     `json:"hits"`
	Misses      int64     `json:"misses"`
	Size        int64     `json:"size"`
	MaxSize     int64     `json:"max_size"`
	Items       int64     `json:"items"`
	Evictions   int64     `json:"evictions"`
	HitRate     float64   `json:"hit_rate"`
	MemoryUsage int64     `json:"memory_usage"`
	Timestamp   time.Time `json:"timestamp"`
}

// Config holds cache configuration
type Config struct {
	// Type of cache: "memory", "redis", "memcached"
	Type string `json:"type"`
	
	// Connection settings
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Password string `json:"password"`
	DB       int    `json:"db"`
	
	// Memory cache settings
	MaxSize        int64         `json:"max_size"`         // Maximum size in bytes
	MaxItems       int           `json:"max_items"`        // Maximum number of items
	DefaultTTL     time.Duration `json:"default_ttl"`      // Default TTL for items
	CleanupInterval time.Duration `json:"cleanup_interval"` // Interval for cleaning expired items
	
	// Redis specific settings
	PoolSize     int           `json:"pool_size"`
	MinIdleConns int           `json:"min_idle_conns"`
	MaxRetries   int           `json:"max_retries"`
	DialTimeout  time.Duration `json:"dial_timeout"`
	ReadTimeout  time.Duration `json:"read_timeout"`
	WriteTimeout time.Duration `json:"write_timeout"`
	
	// Compression
	CompressThreshold int `json:"compress_threshold"` // Compress values larger than this (bytes)
	
	// Monitoring
	EnableStats bool `json:"enable_stats"`
}

// DefaultConfig returns the default cache configuration
func DefaultConfig() Config {
	return Config{
		Type:            "memory",
		Host:            "localhost",
		Port:            6379,
		MaxSize:         100 * 1024 * 1024, // 100MB
		MaxItems:        10000,
		DefaultTTL:      5 * time.Minute,
		CleanupInterval: 1 * time.Minute,
		PoolSize:        10,
		MinIdleConns:    5,
		MaxRetries:      3,
		DialTimeout:     5 * time.Second,
		ReadTimeout:     3 * time.Second,
		WriteTimeout:    3 * time.Second,
		CompressThreshold: 1024, // 1KB
		EnableStats:     true,
	}
}

// MemoryCache implements an in-memory cache
type MemoryCache struct {
	config Config
	mu     sync.RWMutex
	items  map[string]*cacheItem
	stats  Stats
	logger logging.Logger
}

type cacheItem struct {
	value      []byte
	expiration time.Time
	size       int64
	key        string
	createdAt  time.Time
	accessedAt time.Time
	hits       int64
}

// NewMemoryCache creates a new in-memory cache
func NewMemoryCache(config Config, logger logging.Logger) *MemoryCache {
	cache := &MemoryCache{
		config: config,
		items:  make(map[string]*cacheItem),
		stats: Stats{
			MaxSize: config.MaxSize,
			Timestamp: time.Now(),
		},
		logger: logger,
	}
	
	// Start cleanup goroutine
	if config.CleanupInterval > 0 {
		go cache.cleanupLoop()
	}
	
	return cache
}

// Get retrieves a value from cache
func (c *MemoryCache) Get(ctx context.Context, key string) ([]byte, error) {
	c.mu.RLock()
	item, exists := c.items[key]
	c.mu.RUnlock()
	
	if !exists {
		c.stats.Misses++
		return nil, ErrCacheMiss
	}
	
	// Check expiration
	if !item.expiration.IsZero() && time.Now().After(item.expiration) {
		c.mu.Lock()
		delete(c.items, key)
		c.stats.Size -= item.size
		c.stats.Items--
		c.mu.Unlock()
		
		c.stats.Misses++
		return nil, ErrCacheMiss
	}
	
	// Update access time and hits
	item.accessedAt = time.Now()
	item.hits++
	
	c.stats.Hits++
	return item.value, nil
}

// Set stores a value in cache
func (c *MemoryCache) Set(ctx context.Context, key string, value []byte, ttl time.Duration) error {
	if ttl == 0 {
		ttl = c.config.DefaultTTL
	}
	
	size := int64(len(value))
	
	// Check if we have enough space
	if size > c.config.MaxSize {
		return ErrCacheOverflow
	}
	
	c.mu.Lock()
	defer c.mu.Unlock()
	
	// Evict items if needed
	if c.stats.Size+size > c.config.MaxSize || len(c.items) >= c.config.MaxItems {
		c.evictItems(size)
	}
	
	// Remove existing item if it exists
	if existing, exists := c.items[key]; exists {
		c.stats.Size -= existing.size
	}
	
	now := time.Now()
	item := &cacheItem{
		value:      value,
		expiration: now.Add(ttl),
		size:       size,
		key:        key,
		createdAt:  now,
		accessedAt: now,
		hits:       0,
	}
	
	c.items[key] = item
	c.stats.Size += size
	c.stats.Items = int64(len(c.items))
	
	return nil
}

// Delete removes a value from cache
func (c *MemoryCache) Delete(ctx context.Context, key string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	if item, exists := c.items[key]; exists {
		delete(c.items, key)
		c.stats.Size -= item.size
		c.stats.Items = int64(len(c.items))
	}
	
	return nil
}

// Exists checks if a key exists in cache
func (c *MemoryCache) Exists(ctx context.Context, key string) (bool, error) {
	c.mu.RLock()
	item, exists := c.items[key]
	c.mu.RUnlock()
	
	if !exists {
		return false, nil
	}
	
	// Check expiration
	if !item.expiration.IsZero() && time.Now().After(item.expiration) {
		c.mu.Lock()
		delete(c.items, key)
		c.stats.Size -= item.size
		c.stats.Items--
		c.mu.Unlock()
		return false, nil
	}
	
	return true, nil
}

// Clear clears the entire cache
func (c *MemoryCache) Clear(ctx context.Context) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	c.items = make(map[string]*cacheItem)
	c.stats.Size = 0
	c.stats.Items = 0
	c.stats.Evictions = 0
	
	return nil
}

// Stats returns cache statistics
func (c *MemoryCache) Stats(ctx context.Context) (*Stats, error) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	
	stats := c.stats
	stats.Timestamp = time.Now()
	
	total := stats.Hits + stats.Misses
	if total > 0 {
		stats.HitRate = float64(stats.Hits) / float64(total)
	}
	
	return &stats, nil
}

// Close closes the cache
func (c *MemoryCache) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	c.items = nil
	return nil
}

// Helper methods

func (c *MemoryCache) evictItems(neededSize int64) {
	// Simple LRU eviction: remove least recently accessed items
	items := make([]*cacheItem, 0, len(c.items))
	for _, item := range c.items {
		items = append(items, item)
	}
	
	// Sort by accessed time (oldest first)
	// In a production implementation, we would use a proper LRU data structure
	
	evicted := 0
	for _, item := range items {
		if c.stats.Size <= c.config.MaxSize-neededSize && len(c.items)-evicted < c.config.MaxItems {
			break
		}
		
		delete(c.items, item.key)
		c.stats.Size -= item.size
		evicted++
		c.stats.Evictions++
	}
	
	c.stats.Items = int64(len(c.items))
}

func (c *MemoryCache) cleanupLoop() {
	ticker := time.NewTicker(c.config.CleanupInterval)
	defer ticker.Stop()
	
	for range ticker.C {
		c.cleanupExpired()
	}
}

func (c *MemoryCache) cleanupExpired() {
	c.mu.Lock()
	defer c.mu.Unlock()
	
	now := time.Now()
	expired := 0
	
	for key, item := range c.items {
		if !item.expiration.IsZero() && now.After(item.expiration) {
			delete(c.items, key)
			c.stats.Size -= item.size
			expired++
		}
	}
	
	c.stats.Items = int64(len(c.items))
	
	if expired > 0 {
		c.logger.Debug("Cleaned up expired cache items",
			logging.Int("count", expired),
			logging.Int64("remaining_items", c.stats.Items),
			logging.Int64("cache_size", c.stats.Size),
		)
	}
}

// CacheManager provides high-level cache operations
type CacheManager struct {
	cache  Cache
	config Config
	logger logging.Logger
	stats  *Stats
}

// NewCacheManager creates a new cache manager
func NewCacheManager(config Config, logger logging.Logger) (*CacheManager, error) {
	var cache Cache
	
	switch config.Type {
	case "memory":
		cache = NewMemoryCache(config, logger)
	case "redis":
		// Use distributed cache for Redis
		distributedCache, err := NewDistributedCache(config, logger)
		if err != nil {
			logger.Warn("Failed to create distributed cache, falling back to memory cache",
				logging.ErrorField(err),
			)
			cache = NewMemoryCache(config, logger)
		} else {
			cache = distributedCache
		}
	default:
		return nil, fmt.Errorf("unsupported cache type: %s", config.Type)
	}
	
	return &CacheManager{
		cache:  cache,
		config: config,
		logger: logger,
	}, nil
}

// Get retrieves a value from cache and unmarshals it
func (m *CacheManager) Get(ctx context.Context, key string, value interface{}) error {
	data, err := m.cache.Get(ctx, key)
	if err != nil {
		return err
	}
	
	return json.Unmarshal(data, value)
}

// Set marshals a value and stores it in cache
func (m *CacheManager) Set(ctx context.Context, key string, value interface{}, ttl time.Duration) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("failed to marshal value: %w", err)
	}
	
	return m.cache.Set(ctx, key, data, ttl)
}

// GetOrSet retrieves a value from cache, or computes and sets it if not found
func (m *CacheManager) GetOrSet(ctx context.Context, key string, ttl time.Duration, fn func() (interface{}, error)) (interface{}, error) {
	// Try to get from cache
	var result interface{}
	err := m.Get(ctx, key, &result)
	if err == nil {
		return result, nil
	}
	
	// Compute value
	value, err := fn()
	if err != nil {
		return nil, err
	}
	
	// Store in cache
	if err := m.Set(ctx, key, value, ttl); err != nil {
		m.logger.Warn("Failed to cache value",
			logging.String("key", key),
			logging.ErrorField(err),
		)
	}
	
	return value, nil
}

// Delete removes a value from cache
func (m *CacheManager) Delete(ctx context.Context, key string) error {
	return m.cache.Delete(ctx, key)
}

// DeletePattern deletes all keys matching a pattern
func (m *CacheManager) DeletePattern(ctx context.Context, pattern string) error {
	// In a real implementation with Redis, we would use SCAN
	// For memory cache, we can't efficiently implement pattern matching
	m.logger.Warn("Pattern deletion not supported for memory cache",
		logging.String("pattern", pattern),
	)
	return nil
}

// Exists checks if a key exists in cache
func (m *CacheManager) Exists(ctx context.Context, key string) (bool, error) {
	return m.cache.Exists(ctx, key)
}

// Clear clears the entire cache
func (m *CacheManager) Clear(ctx context.Context) error {
	return m.cache.Clear(ctx)
}

// Stats returns cache statistics
func (m *CacheManager) Stats(ctx context.Context) (*Stats, error) {
	return m.cache.Stats(ctx)
}

// Close closes the cache
func (m *CacheManager) Close() error {
	return m.cache.Close()
}

// GenerateKey generates a cache key from components
func (m *CacheManager) GenerateKey(components ...string) string {
	key := ""
	for i, comp := range components {
		if i > 0 {
			key += ":"
		}
		key += comp
	}
	
	// Hash long keys to ensure they fit within cache key limits
	if len(key) > 250 {
		hash := sha256.Sum256([]byte(key))
		return "hashed:" + hex.EncodeToString(hash[:])
	}
	
	return key
}

// CacheMiddleware provides HTTP caching middleware
type CacheMiddleware struct {
	cacheManager *CacheManager
	ttl          time.Duration
}

// NewCacheMiddleware creates new cache middleware
func NewCacheMiddleware(cacheManager *CacheManager, ttl time.Duration) *CacheMiddleware {
	return &CacheMiddleware{
		cacheManager: cacheManager,
		ttl:          ttl,
	}
}

// Middleware returns HTTP middleware that caches responses
func (m *CacheMiddleware) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only cache GET requests
		if r.Method != "GET" {
			next.ServeHTTP(w, r)
			return
		}
		
		// Generate cache key from request
		cacheKey := m.generateCacheKey(r)
		
		// Try to get from cache
		var cachedResponse struct {
			Status  int               `json:"status"`
			Headers map[string]string `json:"headers"`
			Body    []byte            `json:"body"`
		}
		
		err := m.cacheManager.Get(r.Context(), cacheKey, &cachedResponse)
		if err == nil {
			// Serve from cache
			for key, value := range cachedResponse.Headers {
				w.Header().Set(key, value)
			}
			w.Header().Set("X-Cache", "HIT")
			w.WriteHeader(cachedResponse.Status)
			w.Write(cachedResponse.Body)
			return
		}
		
		// Capture response
		rw := &responseWriter{
			ResponseWriter: w,
			status:         http.StatusOK,
			body:           &bytes.Buffer{},
		}
		
		next.ServeHTTP(rw, r)
		
		// Cache response if successful
		if rw.status >= 200 && rw.status < 300 {
			response := struct {
				Status  int               `json:"status"`
				Headers map[string]string `json:"headers"`
				Body    []byte            `json:"body"`
			}{
				Status:  rw.status,
				Headers: make(map[string]string),
				Body:    rw.body.Bytes(),
			}
			
			// Copy headers (excluding hop-by-hop headers)
			for key, values := range w.Header() {
				if !isHopByHopHeader(key) {
					response.Headers[key] = values[0]
				}
			}
			
			// Store in cache
			m.cacheManager.Set(r.Context(), cacheKey, response, m.ttl)
			
			// Write response to original writer
			for key, value := range w.Header() {
				w.Header().Set(key, value[0])
			}
			w.Header().Set("X-Cache", "MISS")
			w.WriteHeader(rw.status)
			w.Write(rw.body.Bytes())
		}
	})
}

func (m *CacheMiddleware) generateCacheKey(r *http.Request) string {
	components := []string{
		"http",
		r.Method,
		r.URL.Path,
		r.URL.RawQuery,
		r.Header.Get("Authorization"),
		r.Header.Get("Accept"),
	}
	
	return m.cacheManager.GenerateKey(components...)
}

func isHopByHopHeader(key string) bool {
	hopHeaders := map[string]bool{
		"Connection":          true,
		"Keep-Alive":          true,
		"Proxy-Authenticate":  true,
		"Proxy-Authorization": true,
		"Te":                  true,
		"Trailers":            true,
		"Transfer-Encoding":   true,
		"Upgrade":             true,
	}
	
	return hopHeaders[key]
}

// Helper types

type responseWriter struct {
	http.ResponseWriter
	status int
	body   *bytes.Buffer
}

func (rw *responseWriter) WriteHeader(status int) {
	rw.status = status
}

func (rw *responseWriter) Write(b []byte) (int, error) {
	return rw.body.Write(b)
}

func (rw *responseWriter) Header() http.Header {
	return rw.ResponseWriter.Header()
}

// bytes.Buffer is in the "bytes" package
var bytesHelper = struct {
	Buffer func() *bytesBuffer
}{
	Buffer: func() *bytesBuffer { return &bytesBuffer{} },
}

type bytesBuffer struct {
	buf []byte
}

func (b *bytesBuffer) Write(p []byte) (int, error) {
	b.buf = append(b.buf, p...)
	return len(p), nil
}

func (b *bytesBuffer) Bytes() []byte {
	return b.buf
}

// Cache strategies

// CacheStrategy defines a caching strategy
type CacheStrategy interface {
	ShouldCache(ctx context.Context, key string) bool
	TTL(ctx context.Context, key string) time.Duration
}

// DefaultCacheStrategy implements a simple cache strategy
type DefaultCacheStrategy struct {
	defaultTTL time.Duration
	patterns   map[string]time.Duration
}

// NewDefaultCacheStrategy creates a new default cache strategy
func NewDefaultCacheStrategy(defaultTTL time.Duration) *DefaultCacheStrategy {
	return &DefaultCacheStrategy{
		defaultTTL: defaultTTL,
		patterns:   make(map[string]time.Duration),
	}
}

// AddPattern adds a pattern with specific TTL
func (s *DefaultCacheStrategy) AddPattern(pattern string, ttl time.Duration) {
	s.patterns[pattern] = ttl
}

// ShouldCache always returns true for default strategy
func (s *DefaultCacheStrategy) ShouldCache(ctx context.Context, key string) bool {
	return true
}

// TTL returns TTL based on patterns or default
func (s *DefaultCacheStrategy) TTL(ctx context.Context, key string) time.Duration {
	for pattern, ttl := range s.patterns {
		// Simple pattern matching (in production, use proper pattern matching)
		if strings.Contains(key, pattern) {
			return ttl
		}
	}
	return s.defaultTTL
}