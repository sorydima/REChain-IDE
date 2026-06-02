package auth

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"rechain-ide/shared/logging"
	"rechain-ide/shared/monitoring"
)

// EnhancedAuthConfig holds configuration for enhanced authentication features
type EnhancedAuthConfig struct {
	// Rate limiting
	MaxLoginAttempts    int           `json:"max_login_attempts"`
	LockoutDuration     time.Duration `json:"lockout_duration"`
	FailedAttemptWindow time.Duration `json:"failed_attempt_window"`
	
	// Password policy
	MinPasswordLength    int  `json:"min_password_length"`
	RequireUppercase     bool `json:"require_uppercase"`
	RequireLowercase     bool `json:"require_lowercase"`
	RequireNumbers       bool `json:"require_numbers"`
	RequireSpecialChars  bool `json:"require_special_chars"`
	PasswordHistorySize  int  `json:"password_history_size"`
	PasswordMaxAgeDays   int  `json:"password_max_age_days"`
	
	// Session management
	MaxActiveSessions    int           `json:"max_active_sessions"`
	SessionInactivityTTL time.Duration `json:"session_inactivity_ttl"`
	
	// MFA
	RequireMFA           bool          `json:"require_mfa"`
	MFATimeout           time.Duration `json:"mfa_timeout"`
	
	// Audit logging
	EnableAuditLog       bool          `json:"enable_audit_log"`
	AuditRetentionDays   int           `json:"audit_retention_days"`
}

// DefaultEnhancedAuthConfig returns default enhanced authentication configuration
func DefaultEnhancedAuthConfig() EnhancedAuthConfig {
	return EnhancedAuthConfig{
		MaxLoginAttempts:     5,
		LockoutDuration:      15 * time.Minute,
		FailedAttemptWindow:  5 * time.Minute,
		
		MinPasswordLength:    12,
		RequireUppercase:     true,
		RequireLowercase:     true,
		RequireNumbers:       true,
		RequireSpecialChars:  true,
		PasswordHistorySize:  5,
		PasswordMaxAgeDays:   90,
		
		MaxActiveSessions:    10,
		SessionInactivityTTL: 24 * time.Hour,
		
		RequireMFA:           false,
		MFATimeout:           5 * time.Minute,
		
		EnableAuditLog:       true,
		AuditRetentionDays:   365,
	}
}

// EnhancedAuthService provides enhanced authentication and authorization services
type EnhancedAuthService struct {
	authService    *AuthService
	config         EnhancedAuthConfig
	logger         logging.Logger
	metrics        *monitoring.Metrics
	
	// Rate limiting and lockout tracking
	failedAttempts map[string][]time.Time
	lockouts       map[string]time.Time
	mu             sync.RWMutex
	
	// Session tracking
	sessions       map[string]*UserSession
	sessionMu      sync.RWMutex
	
	// Audit log
	auditLog       []AuditEntry
	auditMu        sync.RWMutex
}

// UserSession represents an active user session
type UserSession struct {
	ID           string                 `json:"id"`
	UserID       string                 `json:"user_id"`
	CreatedAt    time.Time              `json:"created_at"`
	LastActivity time.Time              `json:"last_activity"`
	ExpiresAt    time.Time              `json:"expires_at"`
	UserAgent    string                 `json:"user_agent"`
	IPAddress    string                 `json:"ip_address"`
	IsActive     bool                   `json:"is_active"`
	Metadata     map[string]interface{} `json:"metadata,omitempty"`
}

// AuditEntry represents an audit log entry
type AuditEntry struct {
	ID          string                 `json:"id"`
	Timestamp   time.Time              `json:"timestamp"`
	UserID      string                 `json:"user_id,omitempty"`
	Action      string                 `json:"action"`
	Resource    string                 `json:"resource,omitempty"`
	ResourceID  string                 `json:"resource_id,omitempty"`
	Status      string                 `json:"status"` // success, failure
	IPAddress   string                 `json:"ip_address,omitempty"`
	UserAgent   string                 `json:"user_agent,omitempty"`
	Details     map[string]interface{} `json:"details,omitempty"`
}

// ResourcePermission represents a permission for a specific resource
type ResourcePermission struct {
	ResourceType string   `json:"resource_type"`
	ResourceID   string   `json:"resource_id,omitempty"` // Empty for all resources of type
	Actions      []string `json:"actions"`               // create, read, update, delete, etc.
}

// NewEnhancedAuthService creates a new enhanced authentication service
func NewEnhancedAuthService(authService *AuthService, config EnhancedAuthConfig, logger logging.Logger, metrics *monitoring.Metrics) *EnhancedAuthService {
	return &EnhancedAuthService{
		authService:    authService,
		config:         config,
		logger:         logger,
		metrics:        metrics,
		failedAttempts: make(map[string][]time.Time),
		lockouts:       make(map[string]time.Time),
		sessions:       make(map[string]*UserSession),
		auditLog:       make([]AuditEntry, 0),
	}
}

// EnhancedLogin performs login with rate limiting, lockout, and audit logging
func (s *EnhancedAuthService) EnhancedLogin(ctx context.Context, email, password, userAgent, ipAddress string) (*User, *TokenPair, *UserSession, error) {
	// Check if account is locked
	if s.isAccountLocked(email) {
		s.logAudit(ctx, "", "login", "account_locked", ipAddress, userAgent, map[string]interface{}{
			"email": email,
			"reason": "account_locked",
		})
		return nil, nil, nil, errors.New("account is temporarily locked due to too many failed login attempts")
	}
	
	// Attempt login
	user, tokens, err := s.authService.Login(ctx, email, password)
	if err != nil {
		// Record failed attempt
		s.recordFailedAttempt(email, ipAddress)
		
		s.logAudit(ctx, "", "login", "failure", ipAddress, userAgent, map[string]interface{}{
			"email": email,
			"error": err.Error(),
		})
		
		// Check if account should be locked
		if s.shouldLockAccount(email) {
			s.lockAccount(email)
			s.logAudit(ctx, "", "account_lock", "locked", ipAddress, userAgent, map[string]interface{}{
				"email": email,
				"reason": "too_many_failed_attempts",
			})
		}
		
		return nil, nil, nil, err
	}
	
	// Clear failed attempts on successful login
	s.clearFailedAttempts(email)
	
	// Create session
	session := s.createSession(user, userAgent, ipAddress)
	
	// Log successful login
	s.logAudit(ctx, user.ID, "login", "success", ipAddress, userAgent, map[string]interface{}{
		"email": email,
		"session_id": session.ID,
	})
	
	// Update metrics
	if s.metrics != nil {
		// Use RecordTask or RecordError for auth metrics
		// For now, we'll use RecordError with a custom error type
		s.metrics.RecordError("auth", "login", "success")
	}
	
	return user, tokens, session, nil
}

// EnhancedRegister performs registration with password policy validation
func (s *EnhancedAuthService) EnhancedRegister(ctx context.Context, email, username, password, name, userAgent, ipAddress string) (*User, *TokenPair, error) {
	// Validate password against policy
	if err := s.validatePasswordPolicy(password); err != nil {
		s.logAudit(ctx, "", "register", "failure", ipAddress, userAgent, map[string]interface{}{
			"email": email,
			"username": username,
			"error": err.Error(),
		})
		return nil, nil, fmt.Errorf("password policy violation: %w", err)
	}
	
	// Register user
	user, tokens, err := s.authService.Register(ctx, email, username, password, name)
	if err != nil {
		s.logAudit(ctx, "", "register", "failure", ipAddress, userAgent, map[string]interface{}{
			"email": email,
			"username": username,
			"error": err.Error(),
		})
		return nil, nil, err
	}
	
	// Log successful registration
	s.logAudit(ctx, user.ID, "register", "success", ipAddress, userAgent, map[string]interface{}{
		"email": email,
		"username": username,
	})
	
	// Update metrics
	if s.metrics != nil {
		s.metrics.RecordError("auth", "registration", "success")
	}
	
	return user, tokens, nil
}

// ValidateResourcePermission checks if a user has permission to perform an action on a resource
func (s *EnhancedAuthService) ValidateResourcePermission(ctx context.Context, user *User, resourceType, resourceID, action string) (bool, error) {
	// Check global permissions first
	for _, perm := range user.Permissions {
		if perm == fmt.Sprintf("%s:%s", resourceType, action) {
			return true, nil
		}
		if perm == fmt.Sprintf("%s:*", resourceType) {
			return true, nil
		}
		if perm == "*:*" {
			return true, nil
		}
	}
	
	// Check role-based permissions
	for _, role := range user.Roles {
		// In a real implementation, we would check role permissions from a database
		// For now, we'll use a simple mapping
		switch role {
		case "admin":
			return true, nil
		case "moderator":
			if resourceType == "task" || resourceType == "project" {
				return true, nil
			}
		case "user":
			if action == "read" || action == "create" {
				return true, nil
			}
		}
	}
	
	// Log permission denial
	s.logAudit(ctx, user.ID, "permission_check", "denied", "", "", map[string]interface{}{
		"resource_type": resourceType,
		"resource_id": resourceID,
		"action": action,
		"user_roles": user.Roles,
		"user_permissions": user.Permissions,
	})
	
	return false, ErrInsufficientPermissions
}

// GetActiveSessions returns active sessions for a user
func (s *EnhancedAuthService) GetActiveSessions(userID string) ([]*UserSession, error) {
	s.sessionMu.RLock()
	defer s.sessionMu.RUnlock()
	
	sessions := make([]*UserSession, 0)
	for _, session := range s.sessions {
		if session.UserID == userID && session.IsActive && time.Now().Before(session.ExpiresAt) {
			sessions = append(sessions, session)
		}
	}
	
	return sessions, nil
}

// TerminateSession terminates a specific session
func (s *EnhancedAuthService) TerminateSession(ctx context.Context, sessionID, userID string) error {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	
	session, exists := s.sessions[sessionID]
	if !exists {
		return errors.New("session not found")
	}
	
	if session.UserID != userID {
		return errors.New("session does not belong to user")
	}
	
	session.IsActive = false
	s.sessions[sessionID] = session
	
	s.logAudit(ctx, userID, "session_terminate", "success", "", "", map[string]interface{}{
		"session_id": sessionID,
	})
	
	return nil
}

// TerminateAllOtherSessions terminates all sessions except the current one
func (s *EnhancedAuthService) TerminateAllOtherSessions(ctx context.Context, currentSessionID, userID string) (int, error) {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	
	terminated := 0
	for id, session := range s.sessions {
		if session.UserID == userID && session.IsActive && id != currentSessionID {
			session.IsActive = false
			s.sessions[id] = session
			terminated++
		}
	}
	
	s.logAudit(ctx, userID, "session_terminate_all", "success", "", "", map[string]interface{}{
		"terminated_count": terminated,
		"current_session_id": currentSessionID,
	})
	
	return terminated, nil
}

// GetAuditLog retrieves audit log entries with optional filtering
func (s *EnhancedAuthService) GetAuditLog(userID, action, status string, startTime, endTime time.Time, limit int) ([]AuditEntry, error) {
	s.auditMu.RLock()
	defer s.auditMu.RUnlock()
	
	entries := make([]AuditEntry, 0)
	count := 0
	
	// Iterate in reverse chronological order (newest first)
	for i := len(s.auditLog) - 1; i >= 0 && count < limit; i-- {
		entry := s.auditLog[i]
		
		// Apply filters
		if userID != "" && entry.UserID != userID {
			continue
		}
		if action != "" && entry.Action != action {
			continue
		}
		if status != "" && entry.Status != status {
			continue
		}
		if !startTime.IsZero() && entry.Timestamp.Before(startTime) {
			continue
		}
		if !endTime.IsZero() && entry.Timestamp.After(endTime) {
			continue
		}
		
		entries = append(entries, entry)
		count++
	}
	
	return entries, nil
}

// Helper methods

func (s *EnhancedAuthService) isAccountLocked(identifier string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	lockoutTime, exists := s.lockouts[identifier]
	if !exists {
		return false
	}
	
	if time.Now().After(lockoutTime) {
		// Lockout has expired
		delete(s.lockouts, identifier)
		return false
	}
	
	return true
}

func (s *EnhancedAuthService) recordFailedAttempt(identifier, ipAddress string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	now := time.Now()
	windowStart := now.Add(-s.config.FailedAttemptWindow)
	
	// Clean old attempts
	attempts := s.failedAttempts[identifier]
	validAttempts := make([]time.Time, 0)
	for _, attempt := range attempts {
		if attempt.After(windowStart) {
			validAttempts = append(validAttempts, attempt)
		}
	}
	
	// Add new attempt
	validAttempts = append(validAttempts, now)
	s.failedAttempts[identifier] = validAttempts
	
	// Update metrics
	if s.metrics != nil {
		s.metrics.RecordError("auth", "login", "failed_attempt")
	}
}

func (s *EnhancedAuthService) shouldLockAccount(identifier string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	
	attempts := s.failedAttempts[identifier]
	return len(attempts) >= s.config.MaxLoginAttempts
}

func (s *EnhancedAuthService) lockAccount(identifier string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	s.lockouts[identifier] = time.Now().Add(s.config.LockoutDuration)
}

func (s *EnhancedAuthService) clearFailedAttempts(identifier string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	
	delete(s.failedAttempts, identifier)
	delete(s.lockouts, identifier)
}

func (s *EnhancedAuthService) validatePasswordPolicy(password string) error {
	if len(password) < s.config.MinPasswordLength {
		return fmt.Errorf("password must be at least %d characters long", s.config.MinPasswordLength)
	}
	
	if s.config.RequireUppercase && !regexp.MustCompile(`[A-Z]`).MatchString(password) {
		return errors.New("password must contain at least one uppercase letter")
	}
	
	if s.config.RequireLowercase && !regexp.MustCompile(`[a-z]`).MatchString(password) {
		return errors.New("password must contain at least one lowercase letter")
	}
	
	if s.config.RequireNumbers && !regexp.MustCompile(`[0-9]`).MatchString(password) {
		return errors.New("password must contain at least one number")
	}
	
	if s.config.RequireSpecialChars && !regexp.MustCompile(`[!@#$%^&*()_+\-=\[\]{};':"\\|,.<>\/?]`).MatchString(password) {
		return errors.New("password must contain at least one special character")
	}
	
	// Check for common passwords (simplified)
	commonPasswords := []string{"password", "123456", "qwerty", "admin", "letmein"}
	lowerPassword := strings.ToLower(password)
	for _, common := range commonPasswords {
		if strings.Contains(lowerPassword, common) {
			return errors.New("password is too common or weak")
		}
	}
	
	return nil
}

func (s *EnhancedAuthService) createSession(user *User, userAgent, ipAddress string) *UserSession {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()
	
	sessionID := generateID("sess")
	now := time.Now()
	
	session := &UserSession{
		ID:           sessionID,
		UserID:       user.ID,
		CreatedAt:    now,
		LastActivity: now,
		ExpiresAt:    now.Add(s.config.SessionInactivityTTL),
		UserAgent:    userAgent,
		IPAddress:    ipAddress,
		IsActive:     true,
		Metadata: map[string]interface{}{
			"created_via": "login",
		},
	}
	
	s.sessions[sessionID] = session
	
	// Clean up old sessions for this user
	s.cleanupUserSessions(user.ID)
	
	return session
}

func (s *EnhancedAuthService) cleanupUserSessions(userID string) {
	activeSessions := 0
	now := time.Now()
	
	// Count active sessions and remove expired ones
	for id, session := range s.sessions {
		if session.UserID == userID {
			if !session.IsActive || now.After(session.ExpiresAt) {
				delete(s.sessions, id)
			} else {
				activeSessions++
			}
		}
	}
	
	// If user has too many active sessions, remove the oldest ones
	if activeSessions > s.config.MaxActiveSessions {
		sessionsToRemove := activeSessions - s.config.MaxActiveSessions
		removed := 0
		
		// Find oldest sessions
		for id, session := range s.sessions {
			if session.UserID == userID && session.IsActive && removed < sessionsToRemove {
				session.IsActive = false
				s.sessions[id] = session
				removed++
			}
		}
	}
}

func (s *EnhancedAuthService) logAudit(ctx context.Context, userID, action, status, ipAddress, userAgent string, details map[string]interface{}) {
	if !s.config.EnableAuditLog {
		return
	}
	
	entry := AuditEntry{
		ID:         generateID("audit"),
		Timestamp:  time.Now(),
		UserID:     userID,
		Action:     action,
		Status:     status,
		IPAddress:  ipAddress,
		UserAgent:  userAgent,
		Details:    details,
	}
	
	s.auditMu.Lock()
	defer s.auditMu.Unlock()
	
	s.auditLog = append(s.auditLog, entry)
	
	// Clean up old audit entries
	s.cleanupAuditLog()
	
	// Log to structured logger
	s.logger.Info("Audit log entry",
		logging.String("action", action),
		logging.String("status", status),
		logging.String("user_id", userID),
		logging.String("ip_address", ipAddress),
		logging.Any("details", details),
	)
}

func (s *EnhancedAuthService) cleanupAuditLog() {
	if s.config.AuditRetentionDays <= 0 {
		return
	}
	
	retentionCutoff := time.Now().AddDate(0, 0, -s.config.AuditRetentionDays)
	validEntries := make([]AuditEntry, 0)
	
	for _, entry := range s.auditLog {
		if entry.Timestamp.After(retentionCutoff) {
			validEntries = append(validEntries, entry)
		}
	}
	
	s.auditLog = validEntries
}

// Helper function to generate random strings
func randomString(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[time.Now().UnixNano()%int64(len(letters))]
	}
	return string(b)
}