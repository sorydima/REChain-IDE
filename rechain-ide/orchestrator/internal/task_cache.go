package internal

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"rechain-ide/shared/cache"
	"rechain-ide/shared/logging"
)

// TaskCache provides caching for task processing
type TaskCache struct {
	cacheManager *cache.CacheManager
	logger       logging.Logger
	config       TaskCacheConfig
}

// TaskCacheConfig holds task cache configuration
type TaskCacheConfig struct {
	Enabled             bool
	ModelResultsTTL     time.Duration
	RAGContextTTL       time.Duration
	TaskSpecTTL         time.Duration
	MergeResultsTTL     time.Duration
	MaxCacheSize        int64
	CompressionEnabled  bool
}

// DefaultTaskCacheConfig returns default task cache configuration
func DefaultTaskCacheConfig() TaskCacheConfig {
	return TaskCacheConfig{
		Enabled:             true,
		ModelResultsTTL:     10 * time.Minute,
		RAGContextTTL:       30 * time.Minute,
		TaskSpecTTL:         5 * time.Minute,
		MergeResultsTTL:     15 * time.Minute,
		MaxCacheSize:        100 * 1024 * 1024, // 100MB
		CompressionEnabled:  true,
	}
}

// NewTaskCache creates a new task cache
func NewTaskCache(cacheManager *cache.CacheManager, logger logging.Logger) *TaskCache {
	return &TaskCache{
		cacheManager: cacheManager,
		logger:       logger,
		config:       DefaultTaskCacheConfig(),
	}
}

// WithConfig sets the task cache configuration
func (tc *TaskCache) WithConfig(config TaskCacheConfig) *TaskCache {
	tc.config = config
	return tc
}

// CacheModelResult caches a model result
func (tc *TaskCache) CacheModelResult(ctx context.Context, taskID, modelID string, inputHash string, result interface{}) error {
	if !tc.config.Enabled {
		return nil
	}

	cacheKey := tc.generateModelResultKey(taskID, modelID, inputHash)
	
	ttl := tc.config.ModelResultsTTL
	if err := tc.cacheManager.Set(ctx, cacheKey, result, ttl); err != nil {
		tc.logger.Warn("Failed to cache model result",
			logging.String("task_id", taskID),
			logging.String("model_id", modelID),
			logging.ErrorField(err),
		)
		return err
	}

	tc.logger.Debug("Model result cached",
		logging.String("task_id", taskID),
		logging.String("model_id", modelID),
		logging.Duration("ttl", ttl),
	)

	return nil
}

// GetModelResult retrieves a cached model result
func (tc *TaskCache) GetModelResult(ctx context.Context, taskID, modelID, inputHash string, result interface{}) (bool, error) {
	if !tc.config.Enabled {
		return false, nil
	}

	cacheKey := tc.generateModelResultKey(taskID, modelID, inputHash)
	
	if err := tc.cacheManager.Get(ctx, cacheKey, result); err != nil {
		if err == cache.ErrCacheMiss {
			return false, nil
		}
		return false, err
	}

	tc.logger.Debug("Model result cache hit",
		logging.String("task_id", taskID),
		logging.String("model_id", modelID),
	)

	return true, nil
}

// CacheRAGContext caches RAG context for a query
func (tc *TaskCache) CacheRAGContext(ctx context.Context, query string, context interface{}) error {
	if !tc.config.Enabled {
		return nil
	}

	cacheKey := tc.generateRAGContextKey(query)
	
	ttl := tc.config.RAGContextTTL
	if err := tc.cacheManager.Set(ctx, cacheKey, context, ttl); err != nil {
		tc.logger.Warn("Failed to cache RAG context",
			logging.String("query", truncateString(query, 50)),
			logging.ErrorField(err),
		)
		return err
	}

	return nil
}

// GetRAGContext retrieves cached RAG context
func (tc *TaskCache) GetRAGContext(ctx context.Context, query string, context interface{}) (bool, error) {
	if !tc.config.Enabled {
		return false, nil
	}

	cacheKey := tc.generateRAGContextKey(query)
	
	if err := tc.cacheManager.Get(ctx, cacheKey, context); err != nil {
		if err == cache.ErrCacheMiss {
			return false, nil
		}
		return false, err
	}

	return true, nil
}

// CacheTaskSpec caches task specification
func (tc *TaskCache) CacheTaskSpec(ctx context.Context, taskID string, spec interface{}) error {
	if !tc.config.Enabled {
		return nil
	}

	cacheKey := tc.generateTaskSpecKey(taskID)
	
	ttl := tc.config.TaskSpecTTL
	if err := tc.cacheManager.Set(ctx, cacheKey, spec, ttl); err != nil {
		tc.logger.Warn("Failed to cache task spec",
			logging.String("task_id", taskID),
			logging.ErrorField(err),
		)
		return err
	}

	return nil
}

// GetTaskSpec retrieves cached task specification
func (tc *TaskCache) GetTaskSpec(ctx context.Context, taskID string, spec interface{}) (bool, error) {
	if !tc.config.Enabled {
		return false, nil
	}

	cacheKey := tc.generateTaskSpecKey(taskID)
	
	if err := tc.cacheManager.Get(ctx, cacheKey, spec); err != nil {
		if err == cache.ErrCacheMiss {
			return false, nil
		}
		return false, err
	}

	return true, nil
}

// CacheMergeResult caches merge result
func (tc *TaskCache) CacheMergeResult(ctx context.Context, taskID string, inputHash string, result interface{}) error {
	if !tc.config.Enabled {
		return nil
	}

	cacheKey := tc.generateMergeResultKey(taskID, inputHash)
	
	ttl := tc.config.MergeResultsTTL
	if err := tc.cacheManager.Set(ctx, cacheKey, result, ttl); err != nil {
		tc.logger.Warn("Failed to cache merge result",
			logging.String("task_id", taskID),
			logging.ErrorField(err),
		)
		return err
	}

	return nil
}

// GetMergeResult retrieves cached merge result
func (tc *TaskCache) GetMergeResult(ctx context.Context, taskID, inputHash string, result interface{}) (bool, error) {
	if !tc.config.Enabled {
		return false, nil
	}

	cacheKey := tc.generateMergeResultKey(taskID, inputHash)
	
	if err := tc.cacheManager.Get(ctx, cacheKey, result); err != nil {
		if err == cache.ErrCacheMiss {
			return false, nil
		}
		return false, err
	}

	return true, nil
}

// InvalidateTaskCache invalidates all cache entries for a task
func (tc *TaskCache) InvalidateTaskCache(ctx context.Context, taskID string) error {
	if !tc.config.Enabled {
		return nil
	}

	// Generate pattern for task-related cache keys
	pattern := fmt.Sprintf("task:%s:*", taskID)
	
	// Note: Memory cache doesn't support pattern deletion efficiently
	// In production with Redis, we would use SCAN and DEL
	tc.logger.Info("Task cache invalidation requested",
		logging.String("task_id", taskID),
		logging.String("pattern", pattern),
	)

	// For memory cache, we can't efficiently delete by pattern
	// This is a limitation of the current implementation
	return nil
}

// GetStats returns cache statistics
func (tc *TaskCache) GetStats(ctx context.Context) (*cache.Stats, error) {
	return tc.cacheManager.Stats(ctx)
}

// Clear clears the entire cache
func (tc *TaskCache) Clear(ctx context.Context) error {
	return tc.cacheManager.Clear(ctx)
}

// generateModelResultKey generates cache key for model results
func (tc *TaskCache) generateModelResultKey(taskID, modelID, inputHash string) string {
	if inputHash == "" {
		inputHash = "default"
	}
	key := fmt.Sprintf("model_result:%s:%s:%s", taskID, modelID, inputHash)
	return tc.cacheManager.GenerateKey(key)
}

// generateRAGContextKey generates cache key for RAG context
func (tc *TaskCache) generateRAGContextKey(query string) string {
	// Hash long queries
	queryHash := hashString(query)
	return tc.cacheManager.GenerateKey("rag_context", queryHash)
}

// generateTaskSpecKey generates cache key for task specification
func (tc *TaskCache) generateTaskSpecKey(taskID string) string {
	return tc.cacheManager.GenerateKey("task_spec", taskID)
}

// generateMergeResultKey generates cache key for merge results
func (tc *TaskCache) generateMergeResultKey(taskID, inputHash string) string {
	if inputHash == "" {
		inputHash = "default"
	}
	return tc.cacheManager.GenerateKey("merge_result", taskID, inputHash)
}

// hashString creates a SHA256 hash of a string
func hashString(s string) string {
	hash := sha256.Sum256([]byte(s))
	return hex.EncodeToString(hash[:])
}

// truncateString truncates a string to max length
func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// TaskCacheMiddleware provides caching for task processing endpoints
type TaskCacheMiddleware struct {
	taskCache *TaskCache
	logger    logging.Logger
}

// NewTaskCacheMiddleware creates a new task cache middleware
func NewTaskCacheMiddleware(taskCache *TaskCache, logger logging.Logger) *TaskCacheMiddleware {
	return &TaskCacheMiddleware{
		taskCache: taskCache,
		logger:    logger,
	}
}

// ModelResultCache caches model results during task processing
func (m *TaskCacheMiddleware) ModelResultCache(next ModelProcessor) ModelProcessor {
	return func(ctx context.Context, taskID, modelID, input string) (interface{}, error) {
		// Generate input hash for cache key
		inputHash := hashString(input)

		// Try to get from cache
		var cachedResult interface{}
		hit, err := m.taskCache.GetModelResult(ctx, taskID, modelID, inputHash, &cachedResult)
		if err != nil {
			m.logger.Warn("Cache read error",
				logging.String("task_id", taskID),
				logging.String("model_id", modelID),
				logging.ErrorField(err),
			)
		}

		if hit {
			m.logger.Debug("Using cached model result",
				logging.String("task_id", taskID),
				logging.String("model_id", modelID),
			)
			return cachedResult, nil
		}

		// Process with actual model
		result, err := next(ctx, taskID, modelID, input)
		if err != nil {
			return nil, err
		}

		// Cache the result
		if err := m.taskCache.CacheModelResult(ctx, taskID, modelID, inputHash, result); err != nil {
			m.logger.Warn("Failed to cache model result",
				logging.String("task_id", taskID),
				logging.String("model_id", modelID),
				logging.ErrorField(err),
			)
		}

		return result, nil
	}
}

// RAGContextCache caches RAG context retrieval
func (m *TaskCacheMiddleware) RAGContextCache(next RAGContextProvider) RAGContextProvider {
	return func(ctx context.Context, query string) (interface{}, error) {
		// Try to get from cache
		var cachedContext interface{}
		hit, err := m.taskCache.GetRAGContext(ctx, query, &cachedContext)
		if err != nil {
			m.logger.Warn("RAG cache read error",
				logging.String("query", truncateString(query, 50)),
				logging.ErrorField(err),
			)
		}

		if hit {
			m.logger.Debug("Using cached RAG context",
				logging.String("query", truncateString(query, 50)),
			)
			return cachedContext, nil
		}

		// Retrieve context from RAG service
		context, err := next(ctx, query)
		if err != nil {
			return nil, err
		}

		// Cache the context
		if err := m.taskCache.CacheRAGContext(ctx, query, context); err != nil {
			m.logger.Warn("Failed to cache RAG context",
				logging.String("query", truncateString(query, 50)),
				logging.ErrorField(err),
			)
		}

		return context, nil
	}
}

// ModelProcessor processes a model with input
type ModelProcessor func(ctx context.Context, taskID, modelID, input string) (interface{}, error)

// RAGContextProvider provides RAG context for a query
type RAGContextProvider func(ctx context.Context, query string) (interface{}, error)