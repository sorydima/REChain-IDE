package auth

import (
	"context"
	"testing"
	"time"

	"rechain-ide/shared/logging"
	"rechain-ide/shared/monitoring"
)

func TestEnhancedAuthService_EnhancedLogin(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	config.JWTSecretKey = "test-secret-key"
	
	authService := NewAuthService(config, store)
	logger := logging.New()
	metrics := monitoring.NewMetrics("test", "auth")
	enhancedConfig := DefaultEnhancedAuthConfig()
	
	enhancedAuth := NewEnhancedAuthService(authService, enhancedConfig, logger, metrics)
	
	ctx := context.Background()
	
	// First register a user
	_, _, err := authService.Register(ctx, "test@example.com", "testuser", "Password123!", "Test User")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	
	// Test successful login
	user, tokens, session, err := enhancedAuth.EnhancedLogin(ctx, "test@example.com", "Password123!", "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("EnhancedLogin failed: %v", err)
	}
	
	if user == nil {
		t.Fatal("Expected user, got nil")
	}
	
	if tokens == nil {
		t.Fatal("Expected tokens, got nil")
	}
	
	if session == nil {
		t.Fatal("Expected session, got nil")
	}
	
	if session.UserID != user.ID {
		t.Errorf("Expected session user ID %s, got %s", user.ID, session.UserID)
	}
	
	// Test failed login
	_, _, _, err = enhancedAuth.EnhancedLogin(ctx, "test@example.com", "wrongpassword", "test-agent", "127.0.0.1")
	if err == nil {
		t.Fatal("Expected error for wrong password")
	}
	
	// Test account lockout after multiple failed attempts
	for i := 0; i < 5; i++ {
		enhancedAuth.EnhancedLogin(ctx, "test@example.com", "wrongpassword", "test-agent", "127.0.0.1")
	}
	
	// Should be locked now
	_, _, _, err = enhancedAuth.EnhancedLogin(ctx, "test@example.com", "Password123!", "test-agent", "127.0.0.1")
	if err == nil {
		t.Fatal("Expected error for locked account")
	}
	
	if err.Error() != "account is temporarily locked due to too many failed login attempts" {
		t.Errorf("Expected lockout error, got: %v", err)
	}
}

func TestEnhancedAuthService_EnhancedRegister(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	config.JWTSecretKey = "test-secret-key"
	
	authService := NewAuthService(config, store)
	logger := logging.New()
	metrics := monitoring.NewMetrics("test", "auth")
	enhancedConfig := DefaultEnhancedAuthConfig()
	
	enhancedAuth := NewEnhancedAuthService(authService, enhancedConfig, logger, metrics)
	
	ctx := context.Background()
	
	// Test successful registration with strong password
	user, tokens, err := enhancedAuth.EnhancedRegister(ctx, "test@example.com", "testuser", "StrongPassword123!", "Test User", "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("EnhancedRegister failed: %v", err)
	}
	
	if user == nil {
		t.Fatal("Expected user, got nil")
	}
	
	if tokens == nil {
		t.Fatal("Expected tokens, got nil")
	}
	
	// Test registration with weak password
	_, _, err = enhancedAuth.EnhancedRegister(ctx, "test2@example.com", "testuser2", "weak", "Test User 2", "test-agent", "127.0.0.1")
	if err == nil {
		t.Fatal("Expected error for weak password")
	}
	
	// Test registration with common password
	_, _, err = enhancedAuth.EnhancedRegister(ctx, "test3@example.com", "testuser3", "password123", "Test User 3", "test-agent", "127.0.0.1")
	if err == nil {
		t.Fatal("Expected error for common password")
	}
}

func TestEnhancedAuthService_ValidateResourcePermission(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	config.JWTSecretKey = "test-secret-key"
	
	authService := NewAuthService(config, store)
	logger := logging.New()
	metrics := monitoring.NewMetrics("test", "auth")
	enhancedConfig := DefaultEnhancedAuthConfig()
	
	enhancedAuth := NewEnhancedAuthService(authService, enhancedConfig, logger, metrics)
	
	ctx := context.Background()
	
	// Create test users with different roles
	adminUser := &User{
		ID:       "admin_1",
		Email:    "admin@example.com",
		Username: "admin",
		Roles:    []string{"admin"},
		Permissions: []string{"*:*"},
		IsActive: true,
	}
	
	moderatorUser := &User{
		ID:       "moderator_1",
		Email:    "moderator@example.com",
		Username: "moderator",
		Roles:    []string{"moderator"},
		Permissions: []string{"task:*", "project:*"},
		IsActive: true,
	}
	
	regularUser := &User{
		ID:       "user_1",
		Email:    "user@example.com",
		Username: "user",
		Roles:    []string{"user"},
		Permissions: []string{"task:read", "task:create", "project:read", "project:create"},
		IsActive: true,
	}
	
	// Test admin permissions (should have access to everything)
	hasPerm, err := enhancedAuth.ValidateResourcePermission(ctx, adminUser, "task", "task_1", "delete")
	if err != nil {
		t.Fatalf("ValidateResourcePermission failed: %v", err)
	}
	if !hasPerm {
		t.Error("Admin should have permission to delete task")
	}
	
	// Test moderator permissions
	hasPerm, err = enhancedAuth.ValidateResourcePermission(ctx, moderatorUser, "task", "task_1", "update")
	if err != nil {
		t.Fatalf("ValidateResourcePermission failed: %v", err)
	}
	if !hasPerm {
		t.Error("Moderator should have permission to update task")
	}
	
	// Test regular user permissions
	hasPerm, err = enhancedAuth.ValidateResourcePermission(ctx, regularUser, "task", "task_1", "read")
	if err != nil {
		t.Fatalf("ValidateResourcePermission failed: %v", err)
	}
	if !hasPerm {
		t.Error("Regular user should have permission to read task")
	}
	
	// Test regular user without permission
	hasPerm, err = enhancedAuth.ValidateResourcePermission(ctx, regularUser, "task", "task_1", "delete")
	if err != nil {
		t.Fatalf("ValidateResourcePermission failed: %v", err)
	}
	if hasPerm {
		t.Error("Regular user should not have permission to delete task")
	}
}

func TestEnhancedAuthService_SessionManagement(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	config.JWTSecretKey = "test-secret-key"
	
	authService := NewAuthService(config, store)
	logger := logging.New()
	metrics := monitoring.NewMetrics("test", "auth")
	enhancedConfig := DefaultEnhancedAuthConfig()
	enhancedConfig.MaxActiveSessions = 3
	
	enhancedAuth := NewEnhancedAuthService(authService, enhancedConfig, logger, metrics)
	
	ctx := context.Background()
	
	// Register a user
	user, _, err := authService.Register(ctx, "test@example.com", "testuser", "Password123!", "Test User")
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	
	// Create multiple sessions
	sessions := make([]*UserSession, 0)
	for i := 0; i < 5; i++ {
		// Simulate login to create session
		_, _, session, err := enhancedAuth.EnhancedLogin(ctx, "test@example.com", "Password123!", "test-agent", "127.0.0.1")
		if err != nil {
			t.Fatalf("EnhancedLogin failed: %v", err)
		}
		sessions = append(sessions, session)
	}
	
	// Get active sessions
	activeSessions, err := enhancedAuth.GetActiveSessions(user.ID)
	if err != nil {
		t.Fatalf("GetActiveSessions failed: %v", err)
	}
	
	// Should be limited to MaxActiveSessions (3)
	if len(activeSessions) > enhancedConfig.MaxActiveSessions {
		t.Errorf("Expected at most %d active sessions, got %d", enhancedConfig.MaxActiveSessions, len(activeSessions))
	}
	
	// Terminate a session
	if len(activeSessions) > 0 {
		err = enhancedAuth.TerminateSession(ctx, activeSessions[0].ID, user.ID)
		if err != nil {
			t.Fatalf("TerminateSession failed: %v", err)
		}
		
		// Verify session is terminated
		activeSessionsAfter, _ := enhancedAuth.GetActiveSessions(user.ID)
		terminatedSessionStillActive := false
		for _, s := range activeSessionsAfter {
			if s.ID == activeSessions[0].ID && s.IsActive {
				terminatedSessionStillActive = true
				break
			}
		}
		if terminatedSessionStillActive {
			t.Error("Terminated session should not be active")
		}
	}
	
	// Terminate all other sessions
	if len(sessions) > 1 {
		currentSessionID := sessions[1].ID
		terminatedCount, err := enhancedAuth.TerminateAllOtherSessions(ctx, currentSessionID, user.ID)
		if err != nil {
			t.Fatalf("TerminateAllOtherSessions failed: %v", err)
		}
		
		if terminatedCount < 1 {
			t.Error("Expected at least one session to be terminated")
		}
	}
}

func TestEnhancedAuthService_AuditLog(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	config.JWTSecretKey = "test-secret-key"
	
	authService := NewAuthService(config, store)
	logger := logging.New()
	metrics := monitoring.NewMetrics("test", "auth")
	enhancedConfig := DefaultEnhancedAuthConfig()
	
	enhancedAuth := NewEnhancedAuthService(authService, enhancedConfig, logger, metrics)
	
	ctx := context.Background()
	
	// Perform some actions to generate audit logs
	_, _, err := enhancedAuth.EnhancedRegister(ctx, "test@example.com", "testuser", "Password123!", "Test User", "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("EnhancedRegister failed: %v", err)
	}
	
	_, _, _, err = enhancedAuth.EnhancedLogin(ctx, "test@example.com", "Password123!", "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("EnhancedLogin failed: %v", err)
	}
	
	// Try failed login
	enhancedAuth.EnhancedLogin(ctx, "test@example.com", "wrongpassword", "test-agent", "127.0.0.1")
	
	// Get audit log
	auditLog, err := enhancedAuth.GetAuditLog("", "", "", time.Time{}, time.Time{}, 10)
	if err != nil {
		t.Fatalf("GetAuditLog failed: %v", err)
	}
	
	// Should have at least 3 entries (register, successful login, failed login)
	if len(auditLog) < 3 {
		t.Errorf("Expected at least 3 audit log entries, got %d", len(auditLog))
	}
	
	// Check that entries are in reverse chronological order (newest first)
	for i := 0; i < len(auditLog)-1; i++ {
		if auditLog[i].Timestamp.Before(auditLog[i+1].Timestamp) {
			t.Error("Audit log entries should be in reverse chronological order")
			break
		}
	}
	
	// Filter by action
	loginAudit, err := enhancedAuth.GetAuditLog("", "login", "", time.Time{}, time.Time{}, 10)
	if err != nil {
		t.Fatalf("GetAuditLog with filter failed: %v", err)
	}
	
	hasSuccessLogin := false
	hasFailedLogin := false
	for _, entry := range loginAudit {
		if entry.Action == "login" {
			if entry.Status == "success" {
				hasSuccessLogin = true
			} else if entry.Status == "failure" {
				hasFailedLogin = true
			}
		}
	}
	
	if !hasSuccessLogin {
		t.Error("Expected at least one successful login in audit log")
	}
	if !hasFailedLogin {
		t.Error("Expected at least one failed login in audit log")
	}
}

func TestEnhancedAuthService_PasswordPolicy(t *testing.T) {
	store := NewMemoryUserStore()
	config := DefaultConfig()
	config.JWTSecretKey = "test-secret-key"
	
	authService := NewAuthService(config, store)
	logger := logging.New()
	metrics := monitoring.NewMetrics("test", "auth")
	enhancedConfig := DefaultEnhancedAuthConfig()
	
	enhancedAuth := NewEnhancedAuthService(authService, enhancedConfig, logger, metrics)
	
	// Test various passwords against policy
	testCases := []struct {
		password string
		shouldPass bool
		description string
	}{
		// Too short
		{"Short1!", false, "password too short"},
		// No uppercase
		{"lowercase123!", false, "no uppercase"},
		// No lowercase
		{"UPPERCASE123!", false, "no lowercase"},
		// No numbers
		{"NoNumbers!", false, "no numbers"},
		// No special chars
		{"NoSpecial123", false, "no special characters"},
		// Common password
		{"password123!", false, "common password"},
		// Valid password
		{"ValidPassword123!", true, "valid password"},
		// Another valid password
		{"Another@Strong1", true, "another valid password"},
	}
	
	for _, tc := range testCases {
		err := enhancedAuth.validatePasswordPolicy(tc.password)
		passed := err == nil
		
		if passed != tc.shouldPass {
			t.Errorf("%s: expected pass=%v, got pass=%v (error: %v)", tc.description, tc.shouldPass, passed, err)
		}
	}
}