package internal

import (
	"context"
	"net/http"
	"strings"

	"rechain-ide/shared/auth"
	"rechain-ide/shared/logging"
)

// AuthMiddleware provides authentication and authorization middleware
type AuthMiddleware struct {
	authService *auth.AuthService
	logger      logging.Logger
}

// NewAuthMiddleware creates a new authentication middleware
func NewAuthMiddleware(authService *auth.AuthService, logger logging.Logger) *AuthMiddleware {
	return &AuthMiddleware{
		authService: authService,
		logger:      logger,
	}
}

// Middleware returns an HTTP middleware that validates JWT tokens
func (m *AuthMiddleware) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Skip authentication for health checks and metrics endpoints
		if m.shouldSkipAuth(r) {
			next.ServeHTTP(w, r)
			return
		}

		// Extract token from Authorization header
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			// Check for API key in header
			apiKey := r.Header.Get("X-API-Key")
			if apiKey == "" {
				m.unauthorized(w, "Missing authorization token or API key")
				return
			}

			// Validate API key
			ctx := r.Context()
			valid, err := m.authService.ValidateAPIKey(ctx, apiKey)
			if err != nil || !valid {
				m.unauthorized(w, "Invalid API key")
				return
			}

			// API key is valid, continue with request
			next.ServeHTTP(w, r)
			return
		}

		// Validate JWT token
		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			m.unauthorized(w, "Invalid authorization header format")
			return
		}

		token := parts[1]
		ctx := r.Context()

		// Validate token
		claims, err := m.authService.ValidateToken(ctx, token)
		if err != nil {
			m.unauthorized(w, "Invalid token: "+err.Error())
			return
		}

		// Check if token is expired
		if claims.IsExpired() {
			m.unauthorized(w, "Token expired")
			return
		}

		// Add claims to context
		ctx = context.WithValue(ctx, auth.ContextKeyClaims, claims)
		ctx = context.WithValue(ctx, auth.ContextKeyUserID, claims.UserID)
		ctx = context.WithValue(ctx, auth.ContextKeyRoles, claims.Roles)

		// Check authorization based on route and method
		if !m.isAuthorized(r, claims) {
			m.forbidden(w, "Insufficient permissions")
			return
		}

		// Update request with new context
		r = r.WithContext(ctx)
		next.ServeHTTP(w, r)
	})
}

// shouldSkipAuth checks if the request should skip authentication
func (m *AuthMiddleware) shouldSkipAuth(r *http.Request) bool {
	path := r.URL.Path
	method := r.Method

	// Health checks
	if path == "/health" || path == "/healthz" || path == "/ready" || path == "/live" {
		return true
	}

	// Metrics endpoints (read-only)
	if path == "/metrics" && method == "GET" {
		return true
	}

	// Public API endpoints
	if path == "/api/v1/auth/login" && method == "POST" {
		return true
	}
	if path == "/api/v1/auth/register" && method == "POST" {
		return true
	}
	if path == "/api/v1/auth/refresh" && method == "POST" {
		return true
	}

	// Swagger/OpenAPI documentation
	if strings.HasPrefix(path, "/docs") || strings.HasPrefix(path, "/swagger") {
		return true
	}

	return false
}

// isAuthorized checks if the user has permission to access the resource
func (m *AuthMiddleware) isAuthorized(r *http.Request, claims *auth.Claims) bool {
	path := r.URL.Path
	method := r.Method

	// Admin can access everything
	if claims.HasRole("admin") {
		return true
	}

	// Check route-based permissions
	switch {
	// Task management
	case strings.HasPrefix(path, "/api/v1/tasks"):
		if method == "GET" {
			// Users can view their own tasks
			return claims.HasRole("user") || claims.HasRole("developer")
		}
		if method == "POST" {
			// Users can create tasks
			return claims.HasRole("user") || claims.HasRole("developer")
		}
		if method == "PUT" || method == "DELETE" {
			// Only developers and admins can modify tasks
			return claims.HasRole("developer") || claims.HasRole("admin")
		}

	// Model management
	case strings.HasPrefix(path, "/api/v1/models"):
		// Only developers and admins can manage models
		return claims.HasRole("developer") || claims.HasRole("admin")

	// System management
	case strings.HasPrefix(path, "/api/v1/system"):
		// Only admins can access system endpoints
		return claims.HasRole("admin")

	// User management
	case strings.HasPrefix(path, "/api/v1/users"):
		if method == "GET" && strings.HasSuffix(path, "/profile") {
			// Users can view their own profile
			return true
		}
		// Other user operations require admin
		return claims.HasRole("admin")

	default:
		// Default allow for authenticated users
		return claims.HasRole("user") || claims.HasRole("developer") || claims.HasRole("admin")
	}
}

// unauthorized sends an unauthorized response
func (m *AuthMiddleware) unauthorized(w http.ResponseWriter, message string) {
	m.logger.Warn("Unauthorized access attempt",
		logging.String("message", message),
	)

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("WWW-Authenticate", `Bearer realm="api"`)
	w.WriteHeader(http.StatusUnauthorized)
	response := map[string]string{
		"error":   "unauthorized",
		"message": message,
	}
	jsonResponse, _ := json.Marshal(response)
	w.Write(jsonResponse)
}

// forbidden sends a forbidden response
func (m *AuthMiddleware) forbidden(w http.ResponseWriter, message string) {
	m.logger.Warn("Forbidden access attempt",
		logging.String("message", message),
	)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusForbidden)
	response := map[string]string{
		"error":   "forbidden",
		"message": message,
	}
	jsonResponse, _ := json.Marshal(response)
	w.Write(jsonResponse)
}

// RateLimitMiddleware provides rate limiting based on user/API key
type RateLimitMiddleware struct {
	limiter    *auth.RateLimiter
	logger     logging.Logger
}

// NewRateLimitMiddleware creates a new rate limit middleware
func NewRateLimitMiddleware(limiter *auth.RateLimiter, logger logging.Logger) *RateLimitMiddleware {
	return &RateLimitMiddleware{
		limiter:    limiter,
		logger:     logger,
	}
}

// Middleware returns an HTTP middleware that enforces rate limits
func (m *RateLimitMiddleware) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Skip rate limiting for certain endpoints
		if m.shouldSkipRateLimit(r) {
			next.ServeHTTP(w, r)
			return
		}

		// Get identifier (user ID or API key)
		identifier := m.getIdentifier(r)
		if identifier == "" {
			// If no identifier, use IP address
			identifier = r.RemoteAddr
		}

		// Check rate limit
		allowed, remaining, reset, err := m.limiter.Allow(r.Context(), identifier, r.URL.Path)
		if err != nil {
			m.logger.Error("Rate limiter error",
				logging.String("identifier", identifier),
				logging.String("path", r.URL.Path),
				logging.ErrorField(err),
			)
			// On error, allow the request
			next.ServeHTTP(w, r)
			return
		}

		// Set rate limit headers
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(m.limiter.GetLimit()))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(remaining))
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset, 10))

		if !allowed {
			m.logger.Warn("Rate limit exceeded",
				logging.String("identifier", identifier),
				logging.String("path", r.URL.Path),
			)

			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Retry-After", strconv.FormatInt(reset-time.Now().Unix(), 10))
			w.WriteHeader(http.StatusTooManyRequests)
			response := map[string]string{
				"error":   "rate_limit_exceeded",
				"message": "Too many requests",
			}
			jsonResponse, _ := json.Marshal(response)
			w.Write(jsonResponse)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// shouldSkipRateLimit checks if the request should skip rate limiting
func (m *RateLimitMiddleware) shouldSkipRateLimit(r *http.Request) bool {
	path := r.URL.Path

	// Health checks
	if path == "/health" || path == "/healthz" || path == "/ready" || path == "/live" {
		return true
	}

	// Metrics endpoints
	if path == "/metrics" {
		return true
	}

	return false
}

// getIdentifier extracts user identifier from request
func (m *RateLimitMiddleware) getIdentifier(r *http.Request) string {
	// Try to get user ID from context (if authenticated)
	if ctx := r.Context(); ctx != nil {
		if userID, ok := ctx.Value(auth.ContextKeyUserID).(string); ok && userID != "" {
			return "user:" + userID
		}
	}

	// Try API key
	if apiKey := r.Header.Get("X-API-Key"); apiKey != "" {
		return "apikey:" + apiKey
	}

	// Try JWT token
	if authHeader := r.Header.Get("Authorization"); authHeader != "" {
		parts := strings.Split(authHeader, " ")
		if len(parts) == 2 && strings.ToLower(parts[0]) == "bearer" {
			// Use token hash as identifier
			tokenHash := sha256.Sum256([]byte(parts[1]))
			return "token:" + hex.EncodeToString(tokenHash[:])
		}
	}

	return ""
}
