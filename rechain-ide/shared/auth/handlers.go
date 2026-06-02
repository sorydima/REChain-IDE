package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"rechain-ide/shared/logging"
)

// AuthHandlers provides HTTP handlers for authentication
type AuthHandlers struct {
	authService *AuthService
	logger      logging.Logger
}

// NewAuthHandlers creates new authentication handlers
func NewAuthHandlers(authService *AuthService, logger logging.Logger) *AuthHandlers {
	return &AuthHandlers{
		authService: authService,
		logger:      logger,
	}
}

// RegisterRequest represents a user registration request
type RegisterRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Username string `json:"username" validate:"required,min=3,max=50"`
	Password string `json:"password" validate:"required,min=8"`
	Name     string `json:"name,omitempty" validate:"max=100"`
}

// LoginRequest represents a user login request
type LoginRequest struct {
	Email    string `json:"email" validate:"required"`
	Password string `json:"password" validate:"required"`
}

// RefreshTokenRequest represents a refresh token request
type RefreshTokenRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

// ChangePasswordRequest represents a password change request
type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" validate:"required"`
	NewPassword     string `json:"new_password" validate:"required,min=8"`
}

// APIKeyRequest represents an API key generation request
type APIKeyRequest struct {
	Name string `json:"name" validate:"required,max=100"`
}

// Response types

// AuthResponse represents an authentication response
type AuthResponse struct {
	User       *User      `json:"user"`
	Tokens     *TokenPair `json:"tokens"`
	ExpiresAt  time.Time  `json:"expires_at"`
}

// ErrorResponse represents an error response
type ErrorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Details interface{} `json:"details,omitempty"`
	} `json:"error"`
}

// RegisterHandler handles user registration
func (h *AuthHandlers) RegisterHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	
	// Parse request
	var req RegisterRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, "invalid_request", "Invalid request body", http.StatusBadRequest)
		return
	}
	
	// Validate request
	if err := validateRegisterRequest(&req); err != nil {
		h.sendError(w, "validation_error", err.Error(), http.StatusBadRequest)
		return
	}
	
	// Register user
	user, tokens, err := h.authService.Register(ctx, req.Email, req.Username, req.Password, req.Name)
	if err != nil {
		h.handleAuthError(w, err)
		return
	}
	
	// Log registration
	h.logger.Info("User registered",
		logging.String("user_id", user.ID),
		logging.String("email", user.Email),
		logging.String("username", user.Username),
	)
	
	// Send response
	h.sendAuthResponse(w, user, tokens, http.StatusCreated)
}

// LoginHandler handles user login
func (h *AuthHandlers) LoginHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	
	// Parse request
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, "invalid_request", "Invalid request body", http.StatusBadRequest)
		return
	}
	
	// Validate request
	if err := validateLoginRequest(&req); err != nil {
		h.sendError(w, "validation_error", err.Error(), http.StatusBadRequest)
		return
	}
	
	// Login user
	user, tokens, err := h.authService.Login(ctx, req.Email, req.Password)
	if err != nil {
		h.handleAuthError(w, err)
		return
	}
	
	// Log login
	h.logger.Info("User logged in",
		logging.String("user_id", user.ID),
		logging.String("email", user.Email),
		logging.String("username", user.Username),
	)
	
	// Send response
	h.sendAuthResponse(w, user, tokens, http.StatusOK)
}

// RefreshTokenHandler handles token refresh
func (h *AuthHandlers) RefreshTokenHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	
	// Parse request
	var req RefreshTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, "invalid_request", "Invalid request body", http.StatusBadRequest)
		return
	}
	
	// Validate request
	if req.RefreshToken == "" {
		h.sendError(w, "validation_error", "Refresh token is required", http.StatusBadRequest)
		return
	}
	
	// Refresh token
	tokens, err := h.authService.RefreshToken(ctx, req.RefreshToken)
	if err != nil {
		h.handleAuthError(w, err)
		return
	}
	
	// Get user from token
	user, err := h.authService.ValidateToken(ctx, tokens.AccessToken)
	if err != nil {
		h.sendError(w, "invalid_token", "Failed to validate token", http.StatusInternalServerError)
		return
	}
	
	// Log token refresh
	h.logger.Info("Token refreshed",
		logging.String("user_id", user.ID),
		logging.String("email", user.Email),
	)
	
	// Send response
	h.sendAuthResponse(w, user, tokens, http.StatusOK)
}

// LogoutHandler handles user logout
func (h *AuthHandlers) LogoutHandler(w http.ResponseWriter, r *http.Request) {
	// In a real implementation, we would:
	// 1. Add the token to a blacklist
	// 2. Clear session data
	// 3. Revoke refresh token
	
	// For now, just return success
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Successfully logged out",
	})
}

// MeHandler returns current user information
func (h *AuthHandlers) MeHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	
	// Get user from context
	user, ok := GetUserFromContext(ctx)
	if !ok {
		h.sendError(w, "authentication_required", "Authentication required", http.StatusUnauthorized)
		return
	}
	
	// Return user info (without sensitive data)
	safeUser := &User{
		ID:          user.ID,
		Email:       user.Email,
		Username:    user.Username,
		Name:        user.Name,
		AvatarURL:   user.AvatarURL,
		Roles:       user.Roles,
		Permissions: user.Permissions,
		Preferences: user.Preferences,
		IsActive:    user.IsActive,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.UpdatedAt,
		LastLoginAt: user.LastLoginAt,
	}
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"user": safeUser,
	})
}

// ChangePasswordHandler handles password change
func (h *AuthHandlers) ChangePasswordHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	
	// Get user from context
	user, ok := GetUserFromContext(ctx)
	if !ok {
		h.sendError(w, "authentication_required", "Authentication required", http.StatusUnauthorized)
		return
	}
	
	// Parse request
	var req ChangePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, "invalid_request", "Invalid request body", http.StatusBadRequest)
		return
	}
	
	// Validate request
	if err := validateChangePasswordRequest(&req); err != nil {
		h.sendError(w, "validation_error", err.Error(), http.StatusBadRequest)
		return
	}
	
	// Change password
	err := h.authService.ChangePassword(ctx, user.ID, req.CurrentPassword, req.NewPassword)
	if err != nil {
		h.handleAuthError(w, err)
		return
	}
	
	// Log password change
	h.logger.Info("Password changed",
		logging.String("user_id", user.ID),
		logging.String("email", user.Email),
	)
	
	// Send response
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Password changed successfully",
	})
}

// GenerateAPIKeyHandler generates a new API key
func (h *AuthHandlers) GenerateAPIKeyHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	
	// Get user from context
	user, ok := GetUserFromContext(ctx)
	if !ok {
		h.sendError(w, "authentication_required", "Authentication required", http.StatusUnauthorized)
		return
	}
	
	// Parse request
	var req APIKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		h.sendError(w, "invalid_request", "Invalid request body", http.StatusBadRequest)
		return
	}
	
	// Validate request
	if req.Name == "" {
		h.sendError(w, "validation_error", "API key name is required", http.StatusBadRequest)
		return
	}
	
	// Generate API key
	apiKey, err := h.authService.GenerateAPIKey(ctx, user.ID, req.Name)
	if err != nil {
		h.sendError(w, "internal_error", "Failed to generate API key", http.StatusInternalServerError)
		return
	}
	
	// Log API key generation
	h.logger.Info("API key generated",
		logging.String("user_id", user.ID),
		logging.String("email", user.Email),
		logging.String("api_key_name", req.Name),
	)
	
	// Send response
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"api_key": apiKey,
		"name":    req.Name,
		"created_at": time.Now().UTC(),
		"warning": "Save this API key now - it will not be shown again",
	})
}

// RevokeAPIKeyHandler revokes an API key
func (h *AuthHandlers) RevokeAPIKeyHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	
	// Get user from context
	user, ok := GetUserFromContext(ctx)
	if !ok {
		h.sendError(w, "authentication_required", "Authentication required", http.StatusUnauthorized)
		return
	}
	
	// Get API key from query parameter
	apiKey := r.URL.Query().Get("api_key")
	if apiKey == "" {
		h.sendError(w, "validation_error", "API key is required", http.StatusBadRequest)
		return
	}
	
	// Revoke API key
	err := h.authService.RevokeAPIKey(ctx, user.ID, apiKey)
	if err != nil {
		h.sendError(w, "internal_error", "Failed to revoke API key", http.StatusInternalServerError)
		return
	}
	
	// Log API key revocation
	h.logger.Info("API key revoked",
		logging.String("user_id", user.ID),
		logging.String("email", user.Email),
	)
	
	// Send response
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"message": "API key revoked successfully",
	})
}

// ListAPIKeysHandler lists user's API keys
func (h *AuthHandlers) ListAPIKeysHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	
	// Get user from context
	_, ok := GetUserFromContext(ctx)
	if !ok {
		h.sendError(w, "authentication_required", "Authentication required", http.StatusUnauthorized)
		return
	}
	
	// In a real implementation, we would retrieve API keys from storage
	// For now, return empty list
	apiKeys := []map[string]interface{}{}
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"api_keys": apiKeys,
		"count":    len(apiKeys),
	})
}

// Helper methods

func (h *AuthHandlers) sendAuthResponse(w http.ResponseWriter, user *User, tokens *TokenPair, statusCode int) {
	expiresAt := time.Now().Add(time.Duration(tokens.ExpiresIn) * time.Second)
	
	response := AuthResponse{
		User:      user,
		Tokens:    tokens,
		ExpiresAt: expiresAt,
	}
	
	// Set cookies (optional)
	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    tokens.AccessToken,
		Path:     "/",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
		Expires:  expiresAt,
	})
	
	http.SetCookie(w, &http.Cookie{
		Name:     "refresh_token",
		Value:    tokens.RefreshToken,
		Path:     "/api/auth/refresh",
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
		Expires:  time.Now().Add(7 * 24 * time.Hour),
	})
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(response)
}

func (h *AuthHandlers) sendError(w http.ResponseWriter, code, message string, statusCode int) {
	response := ErrorResponse{}
	response.Error.Code = code
	response.Error.Message = message
	
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(response)
}

func (h *AuthHandlers) handleAuthError(w http.ResponseWriter, err error) {
	switch err {
	case ErrInvalidCredentials:
		h.sendError(w, "invalid_credentials", "Invalid email or password", http.StatusUnauthorized)
	case ErrUserNotFound:
		h.sendError(w, "user_not_found", "User not found", http.StatusNotFound)
	case ErrUserAlreadyExists:
		h.sendError(w, "user_exists", "User already exists", http.StatusConflict)
	case ErrInvalidToken:
		h.sendError(w, "invalid_token", "Invalid token", http.StatusUnauthorized)
	case ErrExpiredToken:
		h.sendError(w, "expired_token", "Token expired", http.StatusUnauthorized)
	case ErrInsufficientPermissions:
		h.sendError(w, "insufficient_permissions", "Insufficient permissions", http.StatusForbidden)
	default:
		h.logger.Error("Authentication error",
			logging.ErrorField(err),
		)
		h.sendError(w, "internal_error", "Internal server error", http.StatusInternalServerError)
	}
}

// Validation functions

func validateRegisterRequest(req *RegisterRequest) error {
	if req.Email == "" {
		return errors.New("email is required")
	}
	
	if req.Username == "" {
		return errors.New("username is required")
	}
	
	if len(req.Username) < 3 || len(req.Username) > 50 {
		return errors.New("username must be between 3 and 50 characters")
	}
	
	if req.Password == "" {
		return errors.New("password is required")
	}
	
	if len(req.Password) < 8 {
		return errors.New("password must be at least 8 characters")
	}
	
	// Simple email validation
	if !strings.Contains(req.Email, "@") || !strings.Contains(req.Email, ".") {
		return errors.New("invalid email format")
	}
	
	return nil
}

func validateLoginRequest(req *LoginRequest) error {
	if req.Email == "" {
		return errors.New("email is required")
	}
	
	if req.Password == "" {
		return errors.New("password is required")
	}
	
	return nil
}

func validateChangePasswordRequest(req *ChangePasswordRequest) error {
	if req.CurrentPassword == "" {
		return errors.New("current password is required")
	}
	
	if req.NewPassword == "" {
		return errors.New("new password is required")
	}
	
	if len(req.NewPassword) < 8 {
		return errors.New("new password must be at least 8 characters")
	}
	
	if req.CurrentPassword == req.NewPassword {
		return errors.New("new password must be different from current password")
	}
	
	return nil
}

// Router setup

// SetupRoutes sets up authentication routes
func (h *AuthHandlers) SetupRoutes(mux *http.ServeMux) {
	// Public routes
	mux.HandleFunc("POST /api/v1/auth/register", h.RegisterHandler)
	mux.HandleFunc("POST /api/v1/auth/login", h.LoginHandler)
	mux.HandleFunc("POST /api/v1/auth/refresh", h.RefreshTokenHandler)
	
	// Protected routes (require authentication)
	protected := http.NewServeMux()
	protected.HandleFunc("POST /api/v1/auth/logout", h.LogoutHandler)
	protected.HandleFunc("GET /api/v1/auth/me", h.MeHandler)
	protected.HandleFunc("POST /api/v1/auth/change-password", h.ChangePasswordHandler)
	protected.HandleFunc("POST /api/v1/auth/api-keys", h.GenerateAPIKeyHandler)
	protected.HandleFunc("DELETE /api/v1/auth/api-keys", h.RevokeAPIKeyHandler)
	protected.HandleFunc("GET /api/v1/auth/api-keys", h.ListAPIKeysHandler)
	
	// Wrap protected routes with authentication middleware
	mux.Handle("/api/v1/auth/", h.authService.Middleware(protected))
}

// Health check handler
func (h *AuthHandlers) HealthHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "healthy",
		"service": "auth",
		"timestamp": time.Now().UTC(),
	})
}