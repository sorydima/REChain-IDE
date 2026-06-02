package internal

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"rechain-ide/shared/cache"
	"rechain-ide/shared/logging"
)

// CacheMiddleware provides HTTP response caching
type CacheMiddleware struct {
	cacheManager *cache.CacheManager
	logger       logging.Logger
	config       CacheMiddlewareConfig
}

// CacheMiddlewareConfig holds cache middleware configuration
type CacheMiddlewareConfig struct {
	Enabled           bool
	DefaultTTL        time.Duration
	MaxBodySize       int64
	CacheableMethods  []string
	CacheablePaths    []string
	ExcludedPaths     []string
	VaryHeaders       []string
	IncludeQueryParams bool
}

// DefaultCacheMiddlewareConfig returns default cache middleware configuration
func DefaultCacheMiddlewareConfig() CacheMiddlewareConfig {
	return CacheMiddlewareConfig{
		Enabled:           true,
		DefaultTTL:        5 * time.Minute,
		MaxBodySize:       10 * 1024 * 1024, // 10MB
		CacheableMethods:  []string{"GET", "HEAD"},
		CacheablePaths:    []string{"/api/v1/"},
		ExcludedPaths:     []string{"/api/v1/auth/", "/api/v1/tasks/", "/api/v1/queue/"},
		VaryHeaders:       []string{"Authorization", "Accept", "Accept-Encoding"},
		IncludeQueryParams: true,
	}
}

// NewCacheMiddleware creates a new cache middleware
func NewCacheMiddleware(cacheManager *cache.CacheManager, logger logging.Logger) *CacheMiddleware {
	return &CacheMiddleware{
		cacheManager: cacheManager,
		logger:       logger,
		config:       DefaultCacheMiddlewareConfig(),
	}
}

// WithConfig sets the cache middleware configuration
func (m *CacheMiddleware) WithConfig(config CacheMiddlewareConfig) *CacheMiddleware {
	m.config = config
	return m
}

// Middleware returns an HTTP middleware that caches responses
func (m *CacheMiddleware) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Check if caching is enabled
		if !m.config.Enabled {
			next.ServeHTTP(w, r)
			return
		}

		// Check if method is cacheable
		if !m.isCacheableMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}

		// Check if path is cacheable
		if !m.isCacheablePath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		// Check if path is excluded
		if m.isExcludedPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}

		// Generate cache key
		cacheKey := m.generateCacheKey(r)

		// Try to get from cache
		ctx := r.Context()
		cachedResponse, err := m.cacheManager.Get(ctx, cacheKey)
		if err == nil && cachedResponse != nil {
			// Parse cached response
			var response cachedHTTPResponse
			if err := m.cacheManager.Unmarshal(ctx, cacheKey, &response); err == nil {
				m.logger.Debug("Cache hit",
					logging.String("path", r.URL.Path),
					logging.String("method", r.Method),
					logging.String("key", cacheKey[:min(20, len(cacheKey))]+"..."),
				)

				// Write cached response
				m.writeCachedResponse(w, &response)
				return
			}
		}

		// Cache miss or invalid cache entry
		m.logger.Debug("Cache miss",
			logging.String("path", r.URL.Path),
			logging.String("method", r.Method),
			logging.String("key", cacheKey[:min(20, len(cacheKey))]+"..."),
		)

		// Create response recorder
		recorder := newResponseRecorder(w)

		// Process request
		next.ServeHTTP(recorder, r)

		// Check if response should be cached
		if m.shouldCacheResponse(recorder) {
			// Prepare response for caching
			response := m.prepareResponseForCaching(recorder, r)

			// Store in cache
			ttl := m.getTTLForPath(r.URL.Path)
			if err := m.cacheManager.Set(ctx, cacheKey, response, ttl); err != nil {
				m.logger.Warn("Failed to cache response",
					logging.String("path", r.URL.Path),
					logging.ErrorField(err),
				)
			} else {
				m.logger.Debug("Response cached",
					logging.String("path", r.URL.Path),
					logging.Duration("ttl", ttl),
				)
			}
		}
	})
}

// isCacheableMethod checks if the HTTP method is cacheable
func (m *CacheMiddleware) isCacheableMethod(method string) bool {
	for _, m := range m.config.CacheableMethods {
		if strings.EqualFold(method, m) {
			return true
		}
	}
	return false
}

// isCacheablePath checks if the path is cacheable
func (m *CacheMiddleware) isCacheablePath(path string) bool {
	for _, prefix := range m.config.CacheablePaths {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// isExcludedPath checks if the path is excluded from caching
func (m *CacheMiddleware) isExcludedPath(path string) bool {
	for _, prefix := range m.config.ExcludedPaths {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// generateCacheKey generates a cache key for the request
func (m *CacheMiddleware) generateCacheKey(r *http.Request) string {
	key := r.Method + ":" + r.URL.Path

	if m.config.IncludeQueryParams && r.URL.RawQuery != "" {
		key += "?" + r.URL.RawQuery
	}

	// Include vary headers in cache key
	for _, header := range m.config.VaryHeaders {
		if value := r.Header.Get(header); value != "" {
			key += ":" + header + "=" + value
		}
	}

	// Hash long keys
	if len(key) > 250 {
		// Use cache manager's key generation
		return m.cacheManager.GenerateKey(key)
	}

	return key
}

// shouldCacheResponse checks if the response should be cached
func (m *CacheMiddleware) shouldCacheResponse(recorder *responseRecorder) bool {
	// Check status code
	if recorder.statusCode < 200 || recorder.statusCode >= 300 {
		return false
	}

	// Check body size
	if int64(len(recorder.body)) > m.config.MaxBodySize {
		return false
	}

	// Check for no-cache headers
	if strings.Contains(recorder.Header().Get("Cache-Control"), "no-cache") ||
		strings.Contains(recorder.Header().Get("Cache-Control"), "no-store") {
		return false
	}

	// Check for private cache control
	if strings.Contains(recorder.Header().Get("Cache-Control"), "private") {
		return false
	}

	return true
}

// getTTLForPath returns TTL for a specific path
func (m *CacheMiddleware) getTTLForPath(path string) time.Duration {
	// Path-specific TTL rules
	switch {
	case strings.Contains(path, "/models"):
		return 1 * time.Minute
	case strings.Contains(path, "/drivers"):
		return 30 * time.Second
	case strings.Contains(path, "/health"):
		return 10 * time.Second
	default:
		return m.config.DefaultTTL
	}
}

// prepareResponseForCaching prepares response for caching
func (m *CacheMiddleware) prepareResponseForCaching(recorder *responseRecorder, r *http.Request) cachedHTTPResponse {
	// Copy headers
	headers := make(map[string]string)
	for key, values := range recorder.Header() {
		if len(values) > 0 {
			// Skip hop-by-hop headers
			if isHopHeader(key) {
				continue
			}
			headers[key] = values[0]
		}
	}

	// Add cache control headers
	headers["X-Cache"] = "MISS"
	headers["X-Cache-Timestamp"] = time.Now().UTC().Format(time.RFC3339)

	return cachedHTTPResponse{
		StatusCode: recorder.statusCode,
		Headers:    headers,
		Body:       recorder.body,
		Timestamp:  time.Now(),
	}
}

// writeCachedResponse writes cached response to the client
func (m *CacheMiddleware) writeCachedResponse(w http.ResponseWriter, response *cachedHTTPResponse) {
	// Set headers
	for key, value := range response.Headers {
		w.Header().Set(key, value)
	}

	// Update cache headers
	w.Header().Set("X-Cache", "HIT")
	w.Header().Set("Age", fmt.Sprintf("%.0f", time.Since(response.Timestamp).Seconds()))

	// Write status and body
	w.WriteHeader(response.StatusCode)
	w.Write(response.Body)
}

// cachedHTTPResponse represents a cached HTTP response
type cachedHTTPResponse struct {
	StatusCode int               `json:"status_code"`
	Headers    map[string]string `json:"headers"`
	Body       []byte            `json:"body"`
	Timestamp  time.Time         `json:"timestamp"`
}

// responseRecorder records HTTP responses
type responseRecorder struct {
	http.ResponseWriter
	statusCode int
	body       []byte
}

// newResponseRecorder creates a new response recorder
func newResponseRecorder(w http.ResponseWriter) *responseRecorder {
	return &responseRecorder{
		ResponseWriter: w,
		statusCode:     http.StatusOK,
	}
}

// WriteHeader records the status code
func (r *responseRecorder) WriteHeader(statusCode int) {
	r.statusCode = statusCode
	r.ResponseWriter.WriteHeader(statusCode)
}

// Write records the response body
func (r *responseRecorder) Write(b []byte) (int, error) {
	r.body = append(r.body, b...)
	return r.ResponseWriter.Write(b)
}

// isHopHeader checks if a header is a hop-by-hop header
func isHopHeader(key string) bool {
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

// min returns the minimum of two integers
func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}