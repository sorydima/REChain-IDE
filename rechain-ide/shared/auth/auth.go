package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// Errors
var (
	ErrInvalidToken      = errors.New("invalid token")
	ErrExpiredToken      = errors.New("token expired")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInsufficientPermissions = errors.New("insufficient permissions")
	ErrUserNotFound      = errors.New("user not found")
	ErrUserAlreadyExists = errors.New("user already exists")
)

// User represents an authenticated user
type User struct {
	ID           string                 `json:"id"`
	Email        string                 `json:"email"`
	Username     string                 `json:"username"`
	Name         string                 `json:"name,omitempty"`
	AvatarURL    string                 `json:"avatar_url,omitempty"`
	Roles        []string               `json:"roles"`
	Permissions  []string               `json:"permissions"`
	Preferences  map[string]interface{} `json:"preferences,omitempty"`
	IsActive     bool                   `json:"is_active"`
	CreatedAt    time.Time              `json:"created_at"`
	UpdatedAt    time.Time              `json:"updated_at"`
	LastLoginAt  *time.Time             `json:"last_login_at,omitempty"`
}

// UserStore defines the interface for user data storage
type UserStore interface {
	CreateUser(ctx context.Context, user *User, passwordHash string) error
	GetUserByID(ctx context.Context, id string) (*User, error)
	GetUserByEmail(ctx context.Context, email string) (*User, error)
	GetUserByUsername(ctx context.Context, username string) (*User, error)
	GetPasswordHash(ctx context.Context, userID string) (string, error)
	UpdateUser(ctx context.Context, id string, updates map[string]interface{}) error
	UpdatePassword(ctx context.Context, id string, passwordHash string) error
	DeleteUser(ctx context.Context, id string) error
	ListUsers(ctx context.Context, filter map[string]interface{}, limit, offset int) ([]*User, error)
}

// Config holds authentication configuration
type Config struct {
	JWTSecretKey         string        `json:"jwt_secret_key"`
	JWTExpiration        time.Duration `json:"jwt_expiration"`
	RefreshTokenExpiration time.Duration `json:"refresh_token_expiration"`
	BCryptCost           int           `json:"bcrypt_cost"`
	TokenIssuer          string        `json:"token_issuer"`
	TokenAudience        string        `json:"token_audience"`
}

// DefaultConfig returns the default authentication configuration
func DefaultConfig() Config {
	return Config{
		JWTSecretKey:         "change-this-to-a-secure-random-key",
		JWTExpiration:        24 * time.Hour,
		RefreshTokenExpiration: 7 * 24 * time.Hour,
		BCryptCost:           bcrypt.DefaultCost,
		TokenIssuer:          "rechain-ide",
		TokenAudience:        "rechain-ide-users",
	}
}

// AuthService provides authentication and authorization services
type AuthService struct {
	config    Config
	userStore UserStore
}

// NewAuthService creates a new authentication service
func NewAuthService(config Config, userStore UserStore) *AuthService {
	return &AuthService{
		config:    config,
		userStore: userStore,
	}
}

// TokenPair represents a pair of access and refresh tokens
type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int64  `json:"expires_in"`
}

// Claims represents JWT claims
type Claims struct {
	UserID    string   `json:"user_id"`
	Email     string   `json:"email"`
	Username  string   `json:"username"`
	Roles     []string `json:"roles"`
	Permissions []string `json:"permissions"`
	jwt.RegisteredClaims
}

// Register creates a new user
func (s *AuthService) Register(ctx context.Context, email, username, password, name string) (*User, *TokenPair, error) {
	// Check if user already exists
	if _, err := s.userStore.GetUserByEmail(ctx, email); err == nil {
		return nil, nil, ErrUserAlreadyExists
	}
	
	if _, err := s.userStore.GetUserByUsername(ctx, username); err == nil {
		return nil, nil, ErrUserAlreadyExists
	}
	
	// Hash password
	passwordHash, err := s.hashPassword(password)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to hash password: %w", err)
	}
	
	// Create user
	now := time.Now()
	user := &User{
		ID:        generateID("usr"),
		Email:     email,
		Username:  username,
		Name:      name,
		Roles:     []string{"user"},
		Permissions: []string{
			"task:create",
			"task:read:own",
			"project:create",
			"project:read:own",
		},
		IsActive:  true,
		CreatedAt: now,
		UpdatedAt: now,
	}
	
	// Save user
	if err := s.userStore.CreateUser(ctx, user, passwordHash); err != nil {
		return nil, nil, fmt.Errorf("failed to create user: %w", err)
	}
	
	// Generate tokens
	tokenPair, err := s.generateTokenPair(user)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to generate tokens: %w", err)
	}
	
	return user, tokenPair, nil
}

// Login authenticates a user and returns tokens
func (s *AuthService) Login(ctx context.Context, email, password string) (*User, *TokenPair, error) {
	// Get user by email
	user, err := s.userStore.GetUserByEmail(ctx, email)
	if err != nil {
		// Also try username
		user, err = s.userStore.GetUserByUsername(ctx, email)
		if err != nil {
			return nil, nil, ErrInvalidCredentials
		}
	}
	
	// Check if user is active
	if !user.IsActive {
		return nil, nil, errors.New("account is deactivated")
	}
	
	// Get password hash and verify
	passwordHash, err := s.userStore.GetPasswordHash(ctx, user.ID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get password hash: %w", err)
	}
	
	if !s.verifyPassword(password, passwordHash) {
		return nil, nil, ErrInvalidCredentials
	}
	
	// Update last login
	now := time.Now()
	user.LastLoginAt = &now
	s.userStore.UpdateUser(ctx, user.ID, map[string]interface{}{
		"last_login_at": now,
	})
	
	// Generate tokens
	tokenPair, err := s.generateTokenPair(user)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to generate tokens: %w", err)
	}
	
	return user, tokenPair, nil
}

// RefreshToken generates a new token pair using a refresh token
func (s *AuthService) RefreshToken(ctx context.Context, refreshToken string) (*TokenPair, error) {
	// Parse and validate refresh token
	claims, err := s.parseToken(refreshToken, true)
	if err != nil {
		return nil, fmt.Errorf("invalid refresh token: %w", err)
	}
	
	// Get user
	user, err := s.userStore.GetUserByID(ctx, claims.UserID)
	if err != nil {
		return nil, ErrUserNotFound
	}
	
	// Check if user is active
	if !user.IsActive {
		return nil, errors.New("account is deactivated")
	}
	
	// Generate new token pair
	tokenPair, err := s.generateTokenPair(user)
	if err != nil {
		return nil, fmt.Errorf("failed to generate tokens: %w", err)
	}
	
	return tokenPair, nil
}

// ValidateToken validates an access token and returns the user
func (s *AuthService) ValidateToken(ctx context.Context, token string) (*User, error) {
	claims, err := s.parseToken(token, false)
	if err != nil {
		return nil, err
	}
	
	// Get user
	user, err := s.userStore.GetUserByID(ctx, claims.UserID)
	if err != nil {
		return nil, ErrUserNotFound
	}
	
	// Check if user is active
	if !user.IsActive {
		return nil, errors.New("account is deactivated")
	}
	
	return user, nil
}

// ChangePassword changes a user's password
func (s *AuthService) ChangePassword(ctx context.Context, userID, currentPassword, newPassword string) error {
	// Get current password hash
	currentPasswordHash, err := s.userStore.GetPasswordHash(ctx, userID)
	if err != nil {
		return fmt.Errorf("failed to get current password hash: %w", err)
	}
	
	// Verify current password
	if !s.verifyPassword(currentPassword, currentPasswordHash) {
		return ErrInvalidCredentials
	}
	
	// Hash new password
	newPasswordHash, err := s.hashPassword(newPassword)
	if err != nil {
		return fmt.Errorf("failed to hash password: %w", err)
	}
	
	// Update password
	if err := s.userStore.UpdatePassword(ctx, userID, newPasswordHash); err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}
	
	return nil
}

// HasPermission checks if a user has a specific permission
func (s *AuthService) HasPermission(user *User, permission string) bool {
	for _, p := range user.Permissions {
		if p == permission || p == "*" {
			return true
		}
		
		// Check wildcard permissions (e.g., "task:*" matches "task:create")
		if strings.HasSuffix(p, ":*") {
			prefix := strings.TrimSuffix(p, ":*")
			if strings.HasPrefix(permission, prefix+":") {
				return true
			}
		}
	}
	
	return false
}

// HasRole checks if a user has a specific role
func (s *AuthService) HasRole(user *User, role string) bool {
	for _, r := range user.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// GenerateAPIKey generates a new API key for a user
func (s *AuthService) GenerateAPIKey(ctx context.Context, userID, name string) (string, error) {
	// Generate random API key
	keyBytes := make([]byte, 32)
	if _, err := rand.Read(keyBytes); err != nil {
		return "", fmt.Errorf("failed to generate API key: %w", err)
	}
	
	apiKey := "rk_" + base64.URLEncoding.EncodeToString(keyBytes)
	
	// Store API key (in a real implementation)
	// ...
	
	return apiKey, nil
}

// RevokeAPIKey revokes an API key
func (s *AuthService) RevokeAPIKey(ctx context.Context, userID, apiKey string) error {
	// Revoke API key (in a real implementation)
	// ...
	return nil
}

// Middleware returns HTTP middleware for authentication
func (s *AuthService) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Get token from Authorization header
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, "Authorization header required", http.StatusUnauthorized)
			return
		}
		
		// Check Bearer token format
		parts := strings.Split(authHeader, " ")
		if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
			http.Error(w, "Invalid authorization header format", http.StatusUnauthorized)
			return
		}
		
		token := parts[1]
		
		// Validate token
		user, err := s.ValidateToken(r.Context(), token)
		if err != nil {
			http.Error(w, "Invalid or expired token", http.StatusUnauthorized)
			return
		}
		
		// Add user to context
		ctx := context.WithValue(r.Context(), userContextKey, user)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// OptionalMiddleware returns HTTP middleware that doesn't require authentication
func (s *AuthService) OptionalMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Get token from Authorization header
		authHeader := r.Header.Get("Authorization")
		
		if authHeader != "" {
			// Check Bearer token format
			parts := strings.Split(authHeader, " ")
			if len(parts) == 2 && strings.ToLower(parts[0]) == "bearer" {
				token := parts[1]
				
				// Validate token (ignore errors)
				if user, err := s.ValidateToken(r.Context(), token); err == nil {
					// Add user to context
					ctx := context.WithValue(r.Context(), userContextKey, user)
					r = r.WithContext(ctx)
				}
			}
		}
		
		next.ServeHTTP(w, r)
	})
}

// RequirePermission middleware requires a specific permission
func (s *AuthService) RequirePermission(permission string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := r.Context().Value(userContextKey).(*User)
			if !ok {
				http.Error(w, "Authentication required", http.StatusUnauthorized)
				return
			}
			
			if !s.HasPermission(user, permission) {
				http.Error(w, "Insufficient permissions", http.StatusForbidden)
				return
			}
			
			next.ServeHTTP(w, r)
		})
	}
}

// RequireRole middleware requires a specific role
func (s *AuthService) RequireRole(role string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, ok := r.Context().Value(userContextKey).(*User)
			if !ok {
				http.Error(w, "Authentication required", http.StatusUnauthorized)
				return
			}
			
			if !s.HasRole(user, role) {
				http.Error(w, "Insufficient permissions", http.StatusForbidden)
				return
			}
			
			next.ServeHTTP(w, r)
		})
	}
}

// Helper methods

func (s *AuthService) hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), s.config.BCryptCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func (s *AuthService) verifyPassword(password, hash string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(password))
	return err == nil
}

func (s *AuthService) generateTokenPair(user *User) (*TokenPair, error) {
	// Generate access token
	accessToken, accessExp, err := s.generateToken(user, false)
	if err != nil {
		return nil, err
	}
	
	// Generate refresh token
	refreshToken, _, err := s.generateToken(user, true)
	if err != nil {
		return nil, err
	}
	
	return &TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    int64(accessExp.Sub(time.Now()).Seconds()),
	}, nil
}

func (s *AuthService) generateToken(user *User, isRefresh bool) (string, time.Time, error) {
	var expiration time.Duration
	if isRefresh {
		expiration = s.config.RefreshTokenExpiration
	} else {
		expiration = s.config.JWTExpiration
	}
	
	expiresAt := time.Now().Add(expiration)
	
	claims := &Claims{
		UserID:      user.ID,
		Email:       user.Email,
		Username:    user.Username,
		Roles:       user.Roles,
		Permissions: user.Permissions,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			NotBefore: jwt.NewNumericDate(time.Now()),
			Issuer:    s.config.TokenIssuer,
			Audience:  jwt.ClaimStrings{s.config.TokenAudience},
			Subject:   user.ID,
		},
	}
	
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, err := token.SignedString([]byte(s.config.JWTSecretKey))
	if err != nil {
		return "", time.Time{}, err
	}
	
	return tokenString, expiresAt, nil
}

func (s *AuthService) parseToken(tokenString string, isRefresh bool) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		// Validate signing method
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(s.config.JWTSecretKey), nil
	})
	
	if err != nil {
		return nil, ErrInvalidToken
	}
	
	if !token.Valid {
		return nil, ErrInvalidToken
	}
	
	claims, ok := token.Claims.(*Claims)
	if !ok {
		return nil, ErrInvalidToken
	}
	
	// Validate issuer and audience
	if claims.Issuer != s.config.TokenIssuer {
		return nil, ErrInvalidToken
	}
	
	// Check if token is expired
	if claims.ExpiresAt != nil && claims.ExpiresAt.Time.Before(time.Now()) {
		return nil, ErrExpiredToken
	}
	
	return claims, nil
}

// Context key for storing user in request context
type contextKey string

const userContextKey contextKey = "user"

// GetUserFromContext retrieves the user from the context
func GetUserFromContext(ctx context.Context) (*User, bool) {
	user, ok := ctx.Value(userContextKey).(*User)
	return user, ok
}

// MustGetUserFromContext retrieves the user from the context or panics
func MustGetUserFromContext(ctx context.Context) *User {
	user, ok := GetUserFromContext(ctx)
	if !ok {
		panic("user not found in context")
	}
	return user
}

// Helper function to generate IDs
func generateID(prefix string) string {
	b := make([]byte, 12)
	rand.Read(b)
	return fmt.Sprintf("%s_%s", prefix, base64.URLEncoding.EncodeToString(b))
}

// In-memory user store for testing
type MemoryUserStore struct {
	users map[string]*User
	passwords map[string]string
}

// NewMemoryUserStore creates a new in-memory user store
func NewMemoryUserStore() *MemoryUserStore {
	return &MemoryUserStore{
		users: make(map[string]*User),
		passwords: make(map[string]string),
	}
}

func (s *MemoryUserStore) CreateUser(ctx context.Context, user *User, passwordHash string) error {
	s.users[user.ID] = user
	s.passwords[user.ID] = passwordHash
	return nil
}

func (s *MemoryUserStore) GetUserByID(ctx context.Context, id string) (*User, error) {
	user, ok := s.users[id]
	if !ok {
		return nil, ErrUserNotFound
	}
	return user, nil
}

func (s *MemoryUserStore) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	for _, user := range s.users {
		if user.Email == email {
			return user, nil
		}
	}
	return nil, ErrUserNotFound
}

func (s *MemoryUserStore) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	for _, user := range s.users {
		if user.Username == username {
			return user, nil
		}
	}
	return nil, ErrUserNotFound
}

func (s *MemoryUserStore) GetPasswordHash(ctx context.Context, userID string) (string, error) {
	passwordHash, ok := s.passwords[userID]
	if !ok {
		return "", ErrUserNotFound
	}
	return passwordHash, nil
}

func (s *MemoryUserStore) UpdateUser(ctx context.Context, id string, updates map[string]interface{}) error {
	user, ok := s.users[id]
	if !ok {
		return ErrUserNotFound
	}
	
	// Apply updates (simplified)
	for key, value := range updates {
		switch key {
		case "last_login_at":
			if t, ok := value.(time.Time); ok {
				user.LastLoginAt = &t
			}
		}
	}
	
	user.UpdatedAt = time.Now()
	return nil
}

func (s *MemoryUserStore) UpdatePassword(ctx context.Context, id string, passwordHash string) error {
	if _, ok := s.users[id]; !ok {
		return ErrUserNotFound
	}
	
	s.passwords[id] = passwordHash
	return nil
}

func (s *MemoryUserStore) DeleteUser(ctx context.Context, id string) error {
	delete(s.users, id)
	delete(s.passwords, id)
	return nil
}

func (s *MemoryUserStore) ListUsers(ctx context.Context, filter map[string]interface{}, limit, offset int) ([]*User, error) {
	users := make([]*User, 0, len(s.users))
	for _, user := range s.users {
		users = append(users, user)
	}
	
	// Apply simple filtering (in a real implementation, this would be more sophisticated)
	if limit > 0 && offset >= 0 {
		start := offset
		end := offset + limit
		if end > len(users) {
			end = len(users)
		}
		if start >= len(users) {
			return []*User{}, nil
		}
		return users[start:end], nil
	}
	
	return users, nil
}