package cache

import (
	"context"
	"testing"
	"time"

	"rechain-ide/shared/logging"
)

func TestMemoryCache_GetSet(t *testing.T) {
	config := DefaultConfig()
	config.MaxSize = 10 * 1024 * 1024 // 10MB
	config.MaxItems = 1000
	config.DefaultTTL = 5 * time.Minute
	
	logger := logging.New()
	cache := NewMemoryCache(config, logger)
	ctx := context.Background()
	
	// Test basic set and get
	key := "test-key"
	value := []byte("test-value")
	
	err := cache.Set(ctx, key, value, 0)
	if err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	
	// Test get
	retrieved, err := cache.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	
	if string(retrieved) != string(value) {
		t.Errorf("Expected value %s, got %s", string(value), string(retrieved))
	}
	
	// Test get non-existent key
	_, err = cache.Get(ctx, "non-existent")
	if err != ErrCacheMiss {
		t.Errorf("Expected ErrCacheMiss, got %v", err)
	}
}

func TestMemoryCache_Expiration(t *testing.T) {
	config := DefaultConfig()
	logger := logging.New()
	cache := NewMemoryCache(config, logger)
	ctx := context.Background()
	
	// Test with short TTL
	key := "expiring-key"
	value := []byte("expiring-value")
	
	err := cache.Set(ctx, key, value, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	
	// Should still be there
	_, err = cache.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get failed before expiration: %v", err)
	}
	
	// Wait for expiration
	time.Sleep(150 * time.Millisecond)
	
	// Should be expired
	_, err = cache.Get(ctx, key)
	if err != ErrCacheMiss {
		t.Errorf("Expected ErrCacheMiss after expiration, got %v", err)
	}
}

func TestMemoryCache_Delete(t *testing.T) {
	config := DefaultConfig()
	logger := logging.New()
	cache := NewMemoryCache(config, logger)
	ctx := context.Background()
	
	key := "delete-key"
	value := []byte("delete-value")
	
	err := cache.Set(ctx, key, value, 0)
	if err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	
	// Verify it exists
	_, err = cache.Get(ctx, key)
	if err != nil {
		t.Fatalf("Get failed before delete: %v", err)
	}
	
	// Delete
	err = cache.Delete(ctx, key)
	if err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	
	// Verify it's gone
	_, err = cache.Get(ctx, key)
	if err != ErrCacheMiss {
		t.Errorf("Expected ErrCacheMiss after delete, got %v", err)
	}
	
	// Delete non-existent key (should not error)
	err = cache.Delete(ctx, "non-existent")
	if err != nil {
		t.Errorf("Delete non-existent key should not error, got %v", err)
	}
}

func TestMemoryCache_Exists(t *testing.T) {
	config := DefaultConfig()
	logger := logging.New()
	cache := NewMemoryCache(config, logger)
	ctx := context.Background()
	
	key := "exists-key"
	value := []byte("exists-value")
	
	// Should not exist initially
	exists, err := cache.Exists(ctx, key)
	if err != nil {
		t.Fatalf("Exists failed: %v", err)
	}
	if exists {
		t.Error("Expected key to not exist initially")
	}
	
	// Set the key
	err = cache.Set(ctx, key, value, 0)
	if err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	
	// Should exist now
	exists, err = cache.Exists(ctx, key)
	if err != nil {
		t.Fatalf("Exists failed: %v", err)
	}
	if !exists {
		t.Error("Expected key to exist after set")
	}
	
	// Test with expired key
	expiringKey := "expiring-exists-key"
	err = cache.Set(ctx, expiringKey, value, 100*time.Millisecond)
	if err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	
	time.Sleep(150 * time.Millisecond)
	
	exists, err = cache.Exists(ctx, expiringKey)
	if err != nil {
		t.Fatalf("Exists failed: %v", err)
	}
	if exists {
		t.Error("Expected expired key to not exist")
	}
}

func TestMemoryCache_Clear(t *testing.T) {
	config := DefaultConfig()
	logger := logging.New()
	cache := NewMemoryCache(config, logger)
	ctx := context.Background()
	
	// Add some items
	for i := 0; i < 10; i++ {
		key := fmt.Sprintf("key-%d", i)
		value := []byte(fmt.Sprintf("value-%d", i))
		cache.Set(ctx, key, value, 0)
	}
	
	// Clear cache
	err := cache.Clear(ctx)
	if err != nil {
		t.Fatalf("Clear failed: %v", err)
	}
	
	// Verify all items are gone
	for i := 0; i < 10; i++ {
		key := fmt.Sprintf("key-%d", i)
		_, err := cache.Get(ctx, key)
		if err != ErrCacheMiss {
			t.Errorf("Expected ErrCacheMiss after clear, got %v for key %s", err, key)
		}
	}
	
	// Verify stats are reset
	stats, err := cache.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats failed: %v", err)
	}
	
	if stats.Items != 0 {
		t.Errorf("Expected 0 items after clear, got %d", stats.Items)
	}
	
	if stats.Size != 0 {
		t.Errorf("Expected 0 size after clear, got %d", stats.Size)
	}
}

func TestMemoryCache_Stats(t *testing.T) {
	config := DefaultConfig()
	logger := logging.New()
	cache := NewMemoryCache(config, logger)
	ctx := context.Background()
	
	// Get initial stats
	stats, err := cache.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats failed: %v", err)
	}
	
	if stats.Hits != 0 {
		t.Errorf("Expected 0 hits initially, got %d", stats.Hits)
	}
	
	if stats.Misses != 0 {
		t.Errorf("Expected 0 misses initially, got %d", stats.Misses)
	}
	
	// Perform some operations
	key := "stats-key"
	value := []byte("stats-value")
	
	// Set
	cache.Set(ctx, key, value, 0)
	
	// Get (hit)
	cache.Get(ctx, key)
	
	// Get non-existent (miss)
	cache.Get(ctx, "non-existent")
	
	// Get again (hit)
	cache.Get(ctx, key)
	
	// Get stats again
	stats, err = cache.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats failed: %v", err)
	}
	
	if stats.Hits != 2 {
		t.Errorf("Expected 2 hits, got %d", stats.Hits)
	}
	
	if stats.Misses != 1 {
		t.Errorf("Expected 1 miss, got %d", stats.Misses)
	}
	
	if stats.Items != 1 {
		t.Errorf("Expected 1 item, got %d", stats.Items)
	}
	
	// Check hit rate
	expectedHitRate := 2.0 / 3.0
	if stats.HitRate < expectedHitRate-0.01 || stats.HitRate > expectedHitRate+0.01 {
		t.Errorf("Expected hit rate ~%.2f, got %.2f", expectedHitRate, stats.HitRate)
	}
}

func TestMemoryCache_Eviction(t *testing.T) {
	config := DefaultConfig()
	config.MaxSize = 100 // Very small size for testing
	config.MaxItems = 3
	config.DefaultTTL = time.Hour
	
	logger := logging.New()
	cache := NewMemoryCache(config, logger)
	ctx := context.Background()
	
	// Add items until eviction occurs
	items := []struct {
		key   string
		value []byte
		size  int
	}{
		{"key1", []byte("value1"), 30},
		{"key2", []byte("value2"), 30},
		{"key3", []byte("value3"), 30},
		{"key4", []byte("value4"), 30}, // This should trigger eviction
	}
	
	for _, item := range items {
		err := cache.Set(ctx, item.key, item.value, 0)
		if err != nil && err != ErrCacheOverflow {
			t.Fatalf("Set failed for key %s: %v", item.key, err)
		}
	}
	
	// Check stats for evictions
	stats, err := cache.Stats(ctx)
	if err != nil {
		t.Fatalf("Stats failed: %v", err)
	}
	
	if stats.Evictions == 0 {
		t.Error("Expected evictions to occur")
	}
	
	if stats.Items > int64(config.MaxItems) {
		t.Errorf("Expected at most %d items, got %d", config.MaxItems, stats.Items)
	}
	
	if stats.Size > config.MaxSize {
		t.Errorf("Expected size <= %d, got %d", config.MaxSize, stats.Size)
	}
}

func TestMemoryCache_Overflow(t *testing.T) {
	config := DefaultConfig()
	config.MaxSize = 10 // Very small size
	config.MaxItems = 1
	
	logger := logging.New()
	cache := NewMemoryCache(config, logger)
	ctx := context.Background()
	
	// Try to set a value larger than max size
	largeValue := make([]byte, 20) // Larger than MaxSize
	err := cache.Set(ctx, "large-key", largeValue, 0)
	if err != ErrCacheOverflow {
		t.Errorf("Expected ErrCacheOverflow for large value, got %v", err)
	}
}

func TestCacheManager_GetSet(t *testing.T) {
	config := DefaultConfig()
	logger := logging.New()
	
	manager, err := NewCacheManager(config, logger)
	if err != nil {
		t.Fatalf("NewCacheManager failed: %v", err)
	}
	defer manager.Close()
	
	ctx := context.Background()
	
	// Test with struct
	type TestStruct struct {
		Name  string `json:"name"`
		Value int    `json:"value"`
	}
	
	key := "struct-key"
	value := TestStruct{
		Name:  "test",
		Value: 42,
	}
	
	// Set
	err = manager.Set(ctx, key, value, 0)
	if err != nil {
		t.Fatalf("Set failed: %v", err)
	}
	
	// Get
	var retrieved TestStruct
	err = manager.Get(ctx, key, &retrieved)
	if err != nil {
		t.Fatalf("Get failed: %v", err)
	}
	
	if retrieved.Name != value.Name || retrieved.Value != value.Value {
		t.Errorf("Expected %+v, got %+v", value, retrieved)
	}
}

func TestCacheManager_GetOrSet(t *testing.T) {
	config := DefaultConfig()
	logger := logging.New()
	
	manager, err := NewCacheManager(config, logger)
	if err != nil {
		t.Fatalf("NewCacheManager failed: %v", err)
	}
	defer manager.Close()
	
	ctx := context.Background()
	
	key := "getorset-key"
	counter := 0
	
	// Function that increments counter each time it's called
	computeFn := func() (interface{}, error) {
		counter++
		return fmt.Sprintf("value-%d", counter), nil
	}
	
	// First call should compute
	result1, err := manager.GetOrSet(ctx, key, 0, computeFn)
	if err != nil {
		t.Fatalf("GetOrSet failed: %v", err)
	}
	
	if result1 != "value-1" {
		t.Errorf("Expected value-1, got %v", result1)
	}
	
	if counter != 1 {
		t.Errorf("Expected computeFn to be called once, got %d", counter)
	}
	
	// Second call should get from cache
	result2, err := manager.GetOrSet(ctx, key, 0, computeFn)
	if err != nil {
		t.Fatalf("GetOrSet failed: %v", err)
	}
	
	if result2 != "value-1" {
		t.Errorf("Expected cached value value-1, got %v", result2)
	}
	
	if counter != 1 {
		t.Errorf("Expected computeFn not to be called again, got %d", counter)
	}
	
	// Delete and try again
	manager.Delete(ctx, key)
	
	result3, err := manager.GetOrSet(ctx, key, 0, computeFn)
	if err != nil {
		t.Fatalf("GetOrSet failed: %v", err)
	}
	
	if result3 != "value-2" {
		t.Errorf("Expected value-2 after delete, got %v", result3)
	}
	
	if counter != 2 {
		t.Errorf("Expected computeFn to be called again after delete, got %d", counter)
	}
}

func TestCacheManager_GenerateKey(t *testing.T) {
	config := DefaultConfig()
	logger := logging.New()
	
	manager, err := NewCacheManager(config, logger)
	if err != nil {
		t.Fatalf("NewCacheManager failed: %v", err)
	}
	defer manager.Close()
	
	// Test normal key
	key1 := manager.GenerateKey("prefix", "user", "123", "profile")
	expected1 := "prefix:user:123:profile"
	if key1 != expected1 {
		t.Errorf("Expected key %s, got %s", expected1, key1)
	}
	
	// Test long key (should be hashed)
	longKey := strings.Repeat("a", 300)
	key2 := manager.GenerateKey(longKey)
	
	if !strings.HasPrefix(key2, "hashed:") {
		t.Error("Expected long key to be hashed")
	}
	
	if len(key2) > 100 {
		t.Errorf("Expected hashed key to be short, got length %d", len(key2))
	}
	
	// Test same long key produces same hash
	key3 := manager.GenerateKey(longKey)
	if key2 != key3 {
		t.Error("Expected same long key to produce same hash")
	}
}

func TestDefaultCacheStrategy(t *testing.T) {
	strategy := NewDefaultCacheStrategy(5 * time.Minute)
	
	// Add patterns
	strategy.AddPattern("user:", 10*time.Minute)
	strategy.AddPattern("session:", 30*time.Minute)
	
	ctx := context.Background()
	
	// Test default TTL
	ttl := strategy.TTL(ctx, "default-key")
	if ttl != 5*time.Minute {
		t.Errorf("Expected default TTL 5m, got %v", ttl)
	}
	
	// Test pattern matching
	ttl = strategy.TTL(ctx, "user:123:profile")
	if ttl != 10*time.Minute {
		t.Errorf("Expected user pattern TTL 10m, got %v", ttl)
	}
	
	ttl = strategy.TTL(ctx, "session:abc123")
	if ttl != 30*time.Minute {
		t.Errorf("Expected session pattern TTL 30m, got %v", ttl)
	}
	
	// Test ShouldCache (always true for default strategy)
	if !strategy.ShouldCache(ctx, "any-key") {
		t.Error("Expected ShouldCache to return true")
	}
}

func TestCacheIntegration(t *testing.T) {
	config := DefaultConfig()
	logger := logging.New()
	
	manager, err := NewCacheManager(config, logger)
	if err != nil {
		t.Fatalf("NewCacheManager failed: %v", err)
	}
	defer manager.Close()
	
	ctx := context.Background()
	
	// Test complex workflow
	type User struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	
	users := []User{
		{ID: "1", Name: "Alice", Email: "alice@example.com"},
		{ID: "2", Name: "Bob", Email: "bob@example.com"},
		{ID: "3", Name: "Charlie", Email: "charlie@example.com"},
	}
	
	// Cache each user
	for _, user := range users {
		key := manager.GenerateKey("users", user.ID)
		err := manager.Set(ctx, key, user, 10*time.Minute)
		if err != nil {
			t.Fatalf("Failed to cache user %s: %v", user.ID, err)
		}
	}
	
	// Retrieve each user
	for _, expectedUser := range users {
		key := manager.GenerateKey("users", expectedUser.ID)
		var retrievedUser User
		err := manager.Get(ctx, key, &retrievedUser)
		if err != nil {
			t.Fatalf("Failed to retrieve user %s: %v", expectedUser.ID, err)
		}
		
		if retrievedUser.ID != expectedUser.ID || retrievedUser.Name != expectedUser.Name {
			t.Errorf("User mismatch: expected %+v, got %+v", expectedUser, retrievedUser)
		}
	}
	
	// Check stats
	stats, err := manager.Stats(ctx)
	if err != nil {
		t.Fatalf("Failed to get stats: %v", err)
	}
	
	if stats.Items != 3 {
		t.Errorf("Expected 3 items in cache, got %d", stats.Items)
	}
	
	// Clear cache
	err = manager.Clear(ctx)
	if err != nil {
		t.Fatalf("Failed to clear cache: %v", err)
	}
	
	// Verify cache is empty
	stats, err = manager.Stats(ctx)
	if err != nil {
		t.Fatalf("Failed to get stats after clear: %v", err)
	}
	
	if stats.Items != 0 {
		t.Errorf("Expected 0 items after clear, got %d", stats.Items)
	}
}

func TestCacheConcurrentAccess(t *testing.T) {
	config := DefaultConfig()
	config.MaxSize = 100 * 1024 * 1024 // 100MB
	config.MaxItems = 10000
	
	logger := logging.New()
	cache := NewMemoryCache(config, logger)
	ctx := context.Background()
	
	// Number of concurrent goroutines
	numGoroutines := 10
	operationsPerGoroutine := 100
	
	// Channel to collect errors
	errCh := make(chan error, numGoroutines*operationsPerGoroutine)
	
	// Start goroutines
	var wg sync.WaitGroup
	for i := 0; i < numGoroutines; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			
			for j := 0; j < operationsPerGoroutine; j++ {
				key := fmt.Sprintf("goroutine-%d-key-%d", id, j)
				value := []byte(fmt.Sprintf("goroutine-%d-value-%d", id, j))
				
				// Set
				err := cache.Set(ctx, key, value, 0)
				if err != nil {
					errCh <- fmt.Errorf("goroutine %d set failed: %v", id, err)
					continue
				}
				
				// Get
				retrieved, err := cache.Get(ctx, key)
				if err != nil {
					errCh <- fmt.Errorf("goroutine %d get failed: %v", id, err)
					continue
				}
				
				if string(retrieved) != string(value) {
					errCh <- fmt.Errorf("goroutine %d value mismatch", id)
				}
				
				// Exists
				exists, err := cache.Exists(ctx, key)
				if err != nil {
					errCh <- fmt.Errorf("goroutine %d exists failed: %v", id, err)
					continue
				}
				
				if !exists {
					errCh <- fmt.Errorf("goroutine %d key should exist", id)
				}
			}
		}(i)
	}
	
	// Wait for all goroutines to complete
	wg.Wait()
	close(errCh)
	
	// Check for errors
	var errors []string
	for err := range errCh {
		errors = append(errors, err.Error())
	}
	
	if len(errors) > 0 {
		t.Errorf("Concurrent access test failed with %d errors. First error: %s", len(errors), errors[0])
	}
	
	// Verify final state
	stats, err := cache.Stats(ctx)
	if err != nil {
		t.Fatalf("Failed to get stats: %v", err)
	}
	
	expectedItems := numGoroutines * operationsPerGoroutine
	if int(stats.Items) != expectedItems {
		t.Errorf("Expected %d items, got %d", expectedItems, stats.Items)
	}
}

// Helper function for fmt.Sprintf
func fmtSprintf(format string, args ...interface{}) string {
	return fmt.Sprintf(format, args...)
}

var fmt = struct {
	Sprintf func(string, ...interface{}) string
}{
	Sprintf: fmtSprintf,
}

// Helper for strings.Repeat
func stringsRepeat(s string, count int) string {
	result := ""
	for i := 0; i < count; i++ {
		result += s
	}
	return result
}

var strings = struct {
	Repeat func(string, int) string
}{
	Repeat: stringsRepeat,
}

// sync.WaitGroup wrapper
type syncWaitGroup struct {
	wg sync.WaitGroup
}

func (swg *syncWaitGroup) Add(delta int) {
	swg.wg.Add(delta)
}

func (swg *syncWaitGroup) Done() {
	swg.wg.Done()
}

func (swg *syncWaitGroup) Wait() {
	swg.wg.Wait()
}

var sync = struct {
	WaitGroup func() *syncWaitGroup
}{
	WaitGroup: func() *syncWaitGroup { return &syncWaitGroup{} },
}