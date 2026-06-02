package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"rechain-ide/shared/logging"
)

func TestAuthService_Register(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	config.JWTSecretKey = "test-secret-key"
	
	service := NewAuthService(config, store)
	
	ctx := context.Background()
	
	// Test successful registration
	user, tokens, err := service.Register(ctx, "test@example.com", "testuser", "password123", "Test User")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	
	if user == nil {
		t.Fatal("Expected user, got nil")
	}
	
	if tokens == nil {
		t.Fatal("Expected tokens, got nil")
	}
	
	if user.Email != "test@example.com" {
		t.Errorf("Expected email test@example.com, got %s", user.Email)
	}
	
	if user.Username != "testuser" {
		t.Errorf("Expected username testuser, got %s", user.Username)
	}
	
	// Test duplicate email registration
	_, _, err = service.Register(ctx, "test@example.com", "anotheruser", "password123", "Another User")
	if err != ErrUserAlreadyExists {
		t.Errorf("Expected ErrUserAlreadyExists, got %v", err)
	}
	
	// Test duplicate username registration
	_, _, err = service.Register(ctx, "another@example.com", "testuser", "password123", "Another User")
	if err != ErrUserAlreadyExists {
		t.Errorf("Expected ErrUserAlreadyExists, got %v", err)
	}
}

func TestAuthService_Login(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	config.JWTSecretKey = "test-secret-key"
	
	service := NewAuthService(config, store)
	
	ctx := context.Background()
	
	// First register a user
	_, _, err := service.Register(ctx, "test@example.com", "testuser", "password123", "Test User")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	
	// Test successful login with email
	user, tokens, err := service.Login(ctx, "test@example.com", "password123")
	if err != nil {
		t.Fatalf("Login with email failed: %v", err)
	}
	
	if user == nil {
		t.Fatal("Expected user, got nil")
	}
	
	if tokens == nil {
		t.Fatal("Expected tokens, got nil")
	}
	
	// Test successful login with username
	user2, _, err := service.Login(ctx, "testuser", "password123")
	if err != nil {
		t.Fatalf("Login with username failed: %v", err)
	}
	
	if user2.ID != user.ID {
		t.Errorf("Expected same user ID, got %s != %s", user2.ID, user.ID)
	}
	
	// Test invalid password
	_, _, err = service.Login(ctx, "test@example.com", "wrongpassword")
	if err != ErrInvalidCredentials {
		t.Errorf("Expected ErrInvalidCredentials, got %v", err)
	}
	
	// Test non-existent user
	_, _, err = service.Login(ctx, "nonexistent@example.com", "password123")
	if err != ErrInvalidCredentials {
		t.Errorf("Expected ErrInvalidCredentials, got %v", err)
	}
}

func TestAuthService_ValidateToken(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	config.JWTSecretKey = "test-secret-key"
	
	service := NewAuthService(config, store)
	
	ctx := context.Background()
	
	// Register and login to get tokens
	_, tokens, err := service.Register(ctx, "test@example.com", "testuser", "password123", "Test User")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	
	// Test valid token
	user, err := service.ValidateToken(ctx, tokens.AccessToken)
	if err != nil {
		t.Fatalf("ValidateToken failed: %v", err)
	}
	
	if user.Email != "test@example.com" {
		t.Errorf("Expected email test@example.com, got %s", user.Email)
	}
	
	// Test invalid token
	_, err = service.ValidateToken(ctx, "invalid.token.here")
	if err != ErrInvalidToken {
		t.Errorf("Expected ErrInvalidToken, got %v", err)
	}
	
	// Test expired token (simulate by creating old token)
	config.JWTExpiration = -time.Hour // Negative expiration for testing
	service2 := NewAuthService(config, store)
	_, tokens2, _ := service2.Register(ctx, "test2@example.com", "testuser2", "password123", "Test User 2")
	
	_, err = service2.ValidateToken(ctx, tokens2.AccessToken)
	if err != ErrExpiredToken {
		t.Errorf("Expected ErrExpiredToken, got %v", err)
	}
}

func TestAuthService_RefreshToken(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	config.JWTSecretKey = "test-secret-key"
	
	service := NewAuthService(config, store)
	
	ctx := context.Background()
	
	// Register to get tokens
	_, tokens, err := service.Register(ctx, "test@example.com", "testuser", "password123", "Test User")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	
	// Test successful token refresh
	newTokens, err := service.RefreshToken(ctx, tokens.RefreshToken)
	if err != nil {
		t.Fatalf("RefreshToken failed: %v", err)
	}
	
	if newTokens.AccessToken == tokens.AccessToken {
		t.Error("Expected new access token, got same token")
	}
	
	// Validate new token
	user, err := service.ValidateToken(ctx, newTokens.AccessToken)
	if err != nil {
		t.Fatalf("Validate new token failed: %v", err)
	}
	
	if user.Email != "test@example.com" {
		t.Errorf("Expected email test@example.com, got %s", user.Email)
	}
	
	// Test invalid refresh token
	_, err = service.RefreshToken(ctx, "invalid.refresh.token")
	if err == nil {
		t.Error("Expected error for invalid refresh token")
	}
}

func TestAuthService_HasPermission(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	service := NewAuthService(config, store)
	
	user := &User{
		ID:       "test-user",
		Email:    "test@example.com",
		Username: "testuser",
		Permissions: []string{
			"task:create",
			"task:read:own",
			"project:*",
			"user:read",
		},
	}
	
	// Test exact permission match
	if !service.HasPermission(user, "task:create") {
		t.Error("Expected HasPermission(task:create) to return true")
	}
	
	// Test wildcard permission
	if !service.HasPermission(user, "project:create") {
		t.Error("Expected HasPermission(project:create) to return true (wildcard)")
	}
	
	if !service.HasPermission(user, "project:delete") {
		t.Error("Expected HasPermission(project:delete) to return true (wildcard)")
	}
	
	// Test permission not found
	if service.HasPermission(user, "admin:all") {
		t.Error("Expected HasPermission(admin:all) to return false")
	}
	
	// Test super wildcard
	user2 := &User{
		Permissions: []string{"*"},
	}
	
	if !service.HasPermission(user2, "any:permission") {
		t.Error("Expected HasPermission(any:permission) to return true with super wildcard")
	}
}

func TestAuthService_HasRole(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	service := NewAuthService(config, store)
	
	user := &User{
		ID:    "test-user",
		Email: "test@example.com",
		Roles: []string{"user", "editor", "admin"},
	}
	
	// Test role exists
	if !service.HasRole(user, "user") {
		t.Error("Expected HasRole(user) to return true")
	}
	
	if !service.HasRole(user, "admin") {
		t.Error("Expected HasRole(admin) to return true")
	}
	
	// Test role not found
	if service.HasRole(user, "superadmin") {
		t.Error("Expected HasRole(superadmin) to return false")
	}
}

func TestAuthHandlers_RegisterHandler(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	config.JWTSecretKey = "test-secret-key"
	
	service := NewAuthService(config, store)
	logger := logging.New()
	handlers := NewAuthHandlers(service, logger)
	
	// Test successful registration
	reqBody := `{
		"email": "test@example.com",
		"username": "testuser",
		"password": "password123",
		"name": "Test User"
	}`
	
	req := httptest.NewRequest("POST", "/api/v1/auth/register", strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	
	rr := httptest.NewRecorder()
	handlers.RegisterHandler(rr, req)
	
	if rr.Code != http.StatusCreated {
		t.Errorf("Expected status 201, got %d", rr.Code)
	}
	
	// Test duplicate registration
	req2 := httptest.NewRequest("POST", "/api/v1/auth/register", strings.NewReader(reqBody))
	req2.Header.Set("Content-Type", "application/json")
	
	rr2 := httptest.NewRecorder()
	handlers.RegisterHandler(rr2, req2)
	
	if rr2.Code != http.StatusConflict {
		t.Errorf("Expected status 409 for duplicate registration, got %d", rr2.Code)
	}
	
	// Test invalid request body
	req3 := httptest.NewRequest("POST", "/api/v1/auth/register", strings.NewReader("invalid json"))
	req3.Header.Set("Content-Type", "application/json")
	
	rr3 := httptest.NewRecorder()
	handlers.RegisterHandler(rr3, req3)
	
	if rr3.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for invalid JSON, got %d", rr3.Code)
	}
	
	// Test validation error (missing email)
	reqBody4 := `{
		"username": "testuser2",
		"password": "password123"
	}`
	
	req4 := httptest.NewRequest("POST", "/api/v1/auth/register", strings.NewReader(reqBody4))
	req4.Header.Set("Content-Type", "application/json")
	
	rr4 := httptest.NewRecorder()
	handlers.RegisterHandler(rr4, req4)
	
	if rr4.Code != http.StatusBadRequest {
		t.Errorf("Expected status 400 for validation error, got %d", rr4.Code)
	}
}

func TestAuthHandlers_LoginHandler(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	config.JWTSecretKey = "test-secret-key"
	
	service := NewAuthService(config, store)
	logger := logging.New()
	handlers := NewAuthHandlers(service, logger)
	
	// First register a user
	ctx := context.Background()
	_, _, _ = service.Register(ctx, "test@example.com", "testuser", "password123", "Test User")
	
	// Test successful login
	reqBody := `{
		"email": "test@example.com",
		"password": "password123"
	}`
	
	req := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	
	rr := httptest.NewRecorder()
	handlers.LoginHandler(rr, req)
	
	if rr.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", rr.Code)
	}
	
	// Test login with username
	reqBody2 := `{
		"email": "testuser",
		"password": "password123"
	}`
	
	req2 := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(reqBody2))
	req2.Header.Set("Content-Type", "application/json")
	
	rr2 := httptest.NewRecorder()
	handlers.LoginHandler(rr2, req2)
	
	if rr2.Code != http.StatusOK {
		t.Errorf("Expected status 200 for login with username, got %d", rr2.Code)
	}
	
	// Test invalid credentials
	reqBody3 := `{
		"email": "test@example.com",
		"password": "wrongpassword"
	}`
	
	req3 := httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(reqBody3))
	req3.Header.Set("Content-Type", "application/json")
	
	rr3 := httptest.NewRecorder()
	handlers.LoginHandler(rr3, req3)
	
	if rr3.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401 for invalid credentials, got %d", rr3.Code)
	}
}

func TestAuthHandlers_MeHandler(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	config.JWTSecretKey = "test-secret-key"
	
	service := NewAuthService(config, store)
	logger := logging.New()
	handlers := NewAuthHandlers(service, logger)
	
	// Register and login to get token
	ctx := context.Background()
	user, tokens, _ := service.Register(ctx, "test@example.com", "testuser", "password123", "Test User")
	
	// Test successful me endpoint
	req := httptest.NewRequest("GET", "/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
	
	// Create a context with user
	ctxWithUser := context.WithValue(context.Background(), userContextKey, user)
	req = req.WithContext(ctxWithUser)
	
	rr := httptest.NewRecorder()
	handlers.MeHandler(rr, req)
	
	if rr.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", rr.Code)
	}
	
	// Test without authentication
	req2 := httptest.NewRequest("GET", "/api/v1/auth/me", nil)
	rr2 := httptest.NewRecorder()
	handlers.MeHandler(rr2, req2)
	
	if rr2.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401 without authentication, got %d", rr2.Code)
	}
}

func TestAuthMiddleware(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	config.JWTSecretKey = "test-secret-key"
	
	service := NewAuthService(config, store)
	
	// Register to get token
	ctx := context.Background()
	_, tokens, _ := service.Register(ctx, "test@example.com", "testuser", "password123", "Test User")
	
	// Create a test handler that checks for user in context
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := GetUserFromContext(r.Context())
		if !ok {
			http.Error(w, "User not found in context", http.StatusInternalServerError)
			return
		}
		
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(user.Email))
	})
	
	// Test with valid token
	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
	
	rr := httptest.NewRecorder()
	service.Middleware(testHandler).ServeHTTP(rr, req)
	
	if rr.Code != http.StatusOK {
		t.Errorf("Expected status 200 with valid token, got %d", rr.Code)
	}
	
	if rr.Body.String() != "test@example.com" {
		t.Errorf("Expected body 'test@example.com', got %s", rr.Body.String())
	}
	
	// Test without token
	req2 := httptest.NewRequest("GET", "/test", nil)
	rr2 := httptest.NewRecorder()
	service.Middleware(testHandler).ServeHTTP(rr2, req2)
	
	if rr2.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401 without token, got %d", rr2.Code)
	}
	
	// Test with invalid token
	req3 := httptest.NewRequest("GET", "/test", nil)
	req3.Header.Set("Authorization", "Bearer invalid.token.here")
	rr3 := httptest.NewRecorder()
	service.Middleware(testHandler).ServeHTTP(rr3, req3)
	
	if rr3.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401 with invalid token, got %d", rr3.Code)
	}
}

func TestOptionalMiddleware(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	config.JWTSecretKey = "test-secret-key"
	
	service := NewAuthService(config, store)
	
	// Register to get token
	ctx := context.Background()
	_, tokens, _ := service.Register(ctx, "test@example.com", "testuser", "password123", "Test User")
	
	// Create a test handler that checks for user in context
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, ok := GetUserFromContext(r.Context())
		if ok {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("authenticated:" + user.Email))
		} else {
			w.WriteHeader(http.StatusOK)
			w.Write([]byte("anonymous"))
		}
	})
	
	// Test with valid token
	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer "+tokens.AccessToken)
	
	rr := httptest.NewRecorder()
	service.OptionalMiddleware(testHandler).ServeHTTP(rr, req)
	
	if rr.Code != http.StatusOK {
		t.Errorf("Expected status 200, got %d", rr.Code)
	}
	
	if !strings.Contains(rr.Body.String(), "authenticated:test@example.com") {
		t.Errorf("Expected authenticated response, got %s", rr.Body.String())
	}
	
	// Test without token (should work)
	req2 := httptest.NewRequest("GET", "/test", nil)
	rr2 := httptest.NewRecorder()
	service.OptionalMiddleware(testHandler).ServeHTTP(rr2, req2)
	
	if rr2.Code != http.StatusOK {
		t.Errorf("Expected status 200 without token, got %d", rr2.Code)
	}
	
	if rr2.Body.String() != "anonymous" {
		t.Errorf("Expected anonymous response, got %s", rr2.Body.String())
	}
}

func TestRequirePermissionMiddleware(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	service := NewAuthService(config, store)
	
	user := &User{
		ID:       "test-user",
		Email:    "test@example.com",
		Permissions: []string{"task:create", "project:read"},
	}
	
	// Create a test handler
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("success"))
	})
	
	// Test with required permission
	req := httptest.NewRequest("GET", "/test", nil)
	ctx := context.WithValue(context.Background(), userContextKey, user)
	req = req.WithContext(ctx)
	
	rr := httptest.NewRecorder()
	service.RequirePermission("task:create")(testHandler).ServeHTTP(rr, req)
	
	if rr.Code != http.StatusOK {
		t.Errorf("Expected status 200 with required permission, got %d", rr.Code)
	}
	
	// Test without required permission
	req2 := httptest.NewRequest("GET", "/test", nil)
	ctx2 := context.WithValue(context.Background(), userContextKey, user)
	req2 = req2.WithContext(ctx2)
	
	rr2 := httptest.NewRecorder()
	service.RequirePermission("admin:all")(testHandler).ServeHTTP(rr2, req2)
	
	if rr2.Code != http.StatusForbidden {
		t.Errorf("Expected status 403 without required permission, got %d", rr2.Code)
	}
	
	// Test without user in context
	req3 := httptest.NewRequest("GET", "/test", nil)
	rr3 := httptest.NewRecorder()
	service.RequirePermission("task:create")(testHandler).ServeHTTP(rr3, req3)
	
	if rr3.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401 without user in context, got %d", rr3.Code)
	}
}

func TestGenerateID(t *testing.T) {
	id1 := generateID("usr")
	id2 := generateID("usr")
	
	if id1 == id2 {
		t.Error("Expected different IDs, got same")
	}
	
	if !strings.HasPrefix(id1, "usr_") {
		t.Errorf("Expected ID to start with 'usr_', got %s", id1)
	}
	
	if len(id1) < 20 {
		t.Errorf("Expected ID length >= 20, got %d", len(id1))
	}
}

func TestMemoryUserStore(t *testing.T) {
	store := NewMemoryUserStore()
	ctx := context.Background()
	
	user := &User{
		ID:       "test-id",
		Email:    "test@example.com",
		Username: "testuser",
		Name:     "Test User",
	}
	
	// Test CreateUser
	err := store.CreateUser(ctx, user, "password-hash")
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}
	
	// Test GetUserByID
	retrievedUser, err := store.GetUserByID(ctx, "test-id")
	if err != nil {
		t.Fatalf("GetUserByID failed: %v", err)
	}
	
	if retrievedUser.Email != user.Email {
		t.Errorf("Expected email %s, got %s", user.Email, retrievedUser.Email)
	}
	
	// Test GetUserByEmail
	emailUser, err := store.GetUserByEmail(ctx, "test@example.com")
	if err != nil {
		t.Fatalf("GetUserByEmail failed: %v", err)
	}
	
	if emailUser.ID != user.ID {
		t.Errorf("Expected user ID %s, got %s", user.ID, emailUser.ID)
	}
	
	// Test GetUserByUsername
	usernameUser, err := store.GetUserByUsername(ctx, "testuser")
	if err != nil {
		t.Fatalf("GetUserByUsername failed: %v", err)
	}
	
	if usernameUser.ID != user.ID {
		t.Errorf("Expected user ID %s, got %s", user.ID, usernameUser.ID)
	}
	
	// Test UpdateUser
	now := time.Now()
	err = store.UpdateUser(ctx, "test-id", map[string]interface{}{
		"last_login_at": now,
	})
	if err != nil {
		t.Fatalf("UpdateUser failed: %v", err)
	}
	
	updatedUser, _ := store.GetUserByID(ctx, "test-id")
	if updatedUser.LastLoginAt == nil || !updatedUser.LastLoginAt.Equal(now) {
		t.Error("LastLoginAt not updated correctly")
	}
	
	// Test ListUsers
	users, err := store.ListUsers(ctx, nil, 10, 0)
	if err != nil {
		t.Fatalf("ListUsers failed: %v", err)
	}
	
	if len(users) != 1 {
		t.Errorf("Expected 1 user, got %d", len(users))
	}
	
	// Test DeleteUser
	err = store.DeleteUser(ctx, "test-id")
	if err != nil {
		t.Fatalf("DeleteUser failed: %v", err)
	}
	
	_, err = store.GetUserByID(ctx, "test-id")
	if err != ErrUserNotFound {
		t.Errorf("Expected ErrUserNotFound after delete, got %v", err)
	}
}