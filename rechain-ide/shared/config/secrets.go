package config

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// SecretManager manages encrypted secrets
type SecretManager struct {
	mu            sync.RWMutex
	encryptionKey []byte
	secrets       map[string]string
	secretsFile   string
}

// NewSecretManager creates a new secret manager
func NewSecretManager(encryptionKey string) (*SecretManager, error) {
	// Validate encryption key length (AES-256 requires 32 bytes)
	key := []byte(encryptionKey)
	if len(key) != 32 {
		// Pad or truncate key to 32 bytes
		paddedKey := make([]byte, 32)
		copy(paddedKey, key)
		if len(key) < 32 {
			// Pad with zeros
			for i := len(key); i < 32; i++ {
				paddedKey[i] = 0
			}
		}
		key = paddedKey[:32]
	}

	return &SecretManager{
		encryptionKey: key,
		secrets:       make(map[string]string),
		secretsFile:   "",
	}, nil
}

// SetSecretsFile sets the file path for persistent secret storage
func (sm *SecretManager) SetSecretsFile(path string) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.secretsFile = path
}

// LoadSecrets loads secrets from the configured file
func (sm *SecretManager) LoadSecrets() error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	if sm.secretsFile == "" {
		return nil // No file configured, use in-memory only
	}

	// Check if file exists
	if _, err := os.Stat(sm.secretsFile); os.IsNotExist(err) {
		return nil // File doesn't exist, start with empty secrets
	}

	// Read file
	data, err := os.ReadFile(sm.secretsFile)
	if err != nil {
		return fmt.Errorf("failed to read secrets file: %w", err)
	}

	// Decrypt data
	decrypted, err := sm.decrypt(data)
	if err != nil {
		return fmt.Errorf("failed to decrypt secrets: %w", err)
	}

	// Parse secrets (simple key=value format, one per line)
	lines := strings.Split(string(decrypted), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			value := strings.TrimSpace(parts[1])
			sm.secrets[key] = value
		}
	}

	return nil
}

// SaveSecrets saves secrets to the configured file
func (sm *SecretManager) SaveSecrets() error {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	if sm.secretsFile == "" {
		return errors.New("no secrets file configured")
	}

	// Build secrets content
	var content strings.Builder
	for key, value := range sm.secrets {
		content.WriteString(fmt.Sprintf("%s=%s\n", key, value))
	}

	// Encrypt content
	encrypted, err := sm.encrypt([]byte(content.String()))
	if err != nil {
		return fmt.Errorf("failed to encrypt secrets: %w", err)
	}

	// Ensure directory exists
	dir := filepath.Dir(sm.secretsFile)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("failed to create secrets directory: %w", err)
	}

	// Write to file
	if err := os.WriteFile(sm.secretsFile, encrypted, 0600); err != nil {
		return fmt.Errorf("failed to write secrets file: %w", err)
	}

	return nil
}

// SetSecret sets a secret value
func (sm *SecretManager) SetSecret(key, value string) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	sm.secrets[key] = value
	return nil
}

// GetSecret retrieves a secret value
func (sm *SecretManager) GetSecret(key string) (string, bool) {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	value, exists := sm.secrets[key]
	return value, exists
}

// DeleteSecret removes a secret
func (sm *SecretManager) DeleteSecret(key string) error {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	delete(sm.secrets, key)
	return nil
}

// ListSecrets returns all secret keys
func (sm *SecretManager) ListSecrets() []string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	keys := make([]string, 0, len(sm.secrets))
	for key := range sm.secrets {
		keys = append(keys, key)
	}
	return keys
}

// EncryptString encrypts a string and returns base64-encoded result
func (sm *SecretManager) EncryptString(plaintext string) (string, error) {
	encrypted, err := sm.encrypt([]byte(plaintext))
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(encrypted), nil
}

// DecryptString decrypts a base64-encoded encrypted string
func (sm *SecretManager) DecryptString(ciphertext string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", err
	}
	
	decrypted, err := sm.decrypt(data)
	if err != nil {
		return "", err
	}
	
	return string(decrypted), nil
}

// encrypt encrypts data using AES-GCM
func (sm *SecretManager) encrypt(plaintext []byte) ([]byte, error) {
	block, err := aes.NewCipher(sm.encryptionKey)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}

	ciphertext := gcm.Seal(nonce, nonce, plaintext, nil)
	return ciphertext, nil
}

// decrypt decrypts data using AES-GCM
func (sm *SecretManager) decrypt(ciphertext []byte) ([]byte, error) {
	block, err := aes.NewCipher(sm.encryptionKey)
	if err != nil {
		return nil, err
	}

	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	nonceSize := gcm.NonceSize()
	if len(ciphertext) < nonceSize {
		return nil, errors.New("ciphertext too short")
	}

	nonce, ciphertext := ciphertext[:nonceSize], ciphertext[nonceSize:]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, err
	}

	return plaintext, nil
}

// SecretProvider integrates with the Config system
type SecretProvider struct {
	manager *SecretManager
	prefix  string
}

// NewSecretProvider creates a new secret provider
func NewSecretProvider(manager *SecretManager, prefix string) *SecretProvider {
	return &SecretProvider{
		manager: manager,
		prefix:  prefix,
	}
}

// Get retrieves a secret, first checking environment variables, then the secret manager
func (sp *SecretProvider) Get(key string) (string, error) {
	// Check environment variable first
	envKey := strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
	if value, exists := os.LookupEnv(envKey); exists {
		return value, nil
	}

	// Check with prefix
	prefixedKey := sp.prefix + "_" + envKey
	if value, exists := os.LookupEnv(prefixedKey); exists {
		return value, nil
	}

	// Check secret manager
	fullKey := sp.prefix + "." + key
	if value, exists := sp.manager.GetSecret(fullKey); exists {
		return value, nil
	}

	// Check without prefix
	if value, exists := sp.manager.GetSecret(key); exists {
		return value, nil
	}

	return "", fmt.Errorf("secret not found: %s", key)
}

// MustGet retrieves a secret or panics if not found
func (sp *SecretProvider) MustGet(key string) string {
	value, err := sp.Get(key)
	if err != nil {
		panic(err)
	}
	return value
}

// Set sets a secret in the manager
func (sp *SecretProvider) Set(key, value string) error {
	fullKey := sp.prefix + "." + key
	return sp.manager.SetSecret(fullKey, value)
}

// LoadFromEnvironment loads secrets from environment variables with prefix
func (sp *SecretProvider) LoadFromEnvironment() error {
	prefix := sp.prefix + "_"
	for _, env := range os.Environ() {
		if strings.HasPrefix(env, prefix) {
			parts := strings.SplitN(env, "=", 2)
			if len(parts) == 2 {
				key := strings.TrimPrefix(parts[0], prefix)
				key = strings.ToLower(strings.ReplaceAll(key, "_", "."))
				value := parts[1]
				
				if err := sp.Set(key, value); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// DefaultSecretManager is the global secret manager instance
var (
	defaultSecretManager *SecretManager
	secretManagerOnce    sync.Once
)

// InitDefaultSecretManager initializes the default secret manager
func InitDefaultSecretManager(encryptionKey string) error {
	var initErr error
	secretManagerOnce.Do(func() {
		manager, err := NewSecretManager(encryptionKey)
		if err != nil {
			initErr = err
			return
		}
		defaultSecretManager = manager
	})
	return initErr
}

// GetDefaultSecretManager returns the default secret manager
func GetDefaultSecretManager() *SecretManager {
	if defaultSecretManager == nil {
		// Initialize with a default key (in production, this should come from environment)
		InitDefaultSecretManager("default-encryption-key-32-bytes-long!")
	}
	return defaultSecretManager
}

// GetSecret retrieves a secret using the default secret manager
func GetSecret(key string) (string, bool) {
	return GetDefaultSecretManager().GetSecret(key)
}

// SetSecret sets a secret using the default secret manager
func SetSecret(key, value string) error {
	return GetDefaultSecretManager().SetSecret(key, value)
}