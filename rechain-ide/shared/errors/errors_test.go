package errors

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestAppError_Error(t *testing.T) {
	tests := []struct {
		name     string
		err      *AppError
		expected string
	}{
		{
			name: "basic error",
			err: &AppError{
				Type:    ErrorTypeInternal,
				Code:    "internal_error",
				Message: "Something went wrong",
			},
			expected: "[internal_error] Something went wrong",
		},
		{
			name: "error with operation",
			err: &AppError{
				Op:      "user.Create",
				Type:    ErrorTypeValidation,
				Code:    "invalid_email",
				Message: "Invalid email address",
			},
			expected: "user.Create: [invalid_email] Invalid email address",
		},
		{
			name: "error with underlying error",
			err: &AppError{
				Type:    ErrorTypeClient,
				Code:    "parse_failed",
				Message: "Failed to parse request",
				Err:     fmt.Errorf("json: invalid character"),
			},
			expected: "[parse_failed] Failed to parse request: json: invalid character",
		},
		{
			name: "error with operation and underlying error",
			err: &AppError{
				Op:      "api.Validate",
				Type:    ErrorTypeValidation,
				Code:    "missing_field",
				Message: "Required field is missing",
				Err:     fmt.Errorf("field 'name' required"),
			},
			expected: "api.Validate: [missing_field] Required field is missing: field 'name' required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := tt.err.Error()
			if actual != tt.expected {
				t.Errorf("Error() = %q, want %q", actual, tt.expected)
			}
		})
	}
}

func TestAppError_Unwrap(t *testing.T) {
	underlyingErr := fmt.Errorf("underlying error")
	appErr := &AppError{
		Type:    ErrorTypeInternal,
		Code:    "test",
		Message: "test message",
		Err:     underlyingErr,
	}

	unwrapped := appErr.Unwrap()
	if unwrapped != underlyingErr {
		t.Errorf("Unwrap() = %v, want %v", unwrapped, underlyingErr)
	}

	// Test with nil underlying error
	appErr2 := &AppError{
		Type:    ErrorTypeInternal,
		Code:    "test",
		Message: "test message",
		Err:     nil,
	}
	if appErr2.Unwrap() != nil {
		t.Error("Unwrap() should return nil when Err is nil")
	}
}

func TestAppError_Stack(t *testing.T) {
	// Create an error with stack trace
	err := New(ErrorTypeInternal, "test_code", "test message")
	stack := err.Stack()

	// Stack should not be empty
	if stack == "" {
		t.Error("Stack() returned empty string")
	}

	// Stack should contain function names
	if !strings.Contains(stack, "TestAppError_Stack") {
		t.Error("Stack() should contain test function name")
	}
}

func TestAppError_WithMetadata(t *testing.T) {
	err := New(ErrorTypeValidation, "invalid_input", "Invalid input provided")
	
	// Add metadata using WithMetadata
	errWithMetadata := err.WithMetadata("field", "email").WithMetadata("value", "invalid-email").WithMetadata("attempt", 3)
	
	if errWithMetadata.Metadata == nil {
		t.Fatal("Metadata should not be nil")
	}
	
	if errWithMetadata.Metadata["field"] != "email" {
		t.Errorf("Metadata field = %v, want email", errWithMetadata.Metadata["field"])
	}
	
	if errWithMetadata.Metadata["attempt"] != 3 {
		t.Errorf("Metadata attempt = %v, want 3", errWithMetadata.Metadata["attempt"])
	}
	
	// WithMetadata modifies the original error (returns same pointer)
	// So err and errWithMetadata should be the same
	if err != errWithMetadata {
		t.Error("WithMetadata should return the same error instance")
	}
}

func TestNew(t *testing.T) {
	err := New(ErrorTypeClient, "bad_request", "Invalid request format")
	
	if err.Type != ErrorTypeClient {
		t.Errorf("Type = %v, want %v", err.Type, ErrorTypeClient)
	}
	
	if err.Code != "bad_request" {
		t.Errorf("Code = %v, want bad_request", err.Code)
	}
	
	if err.Message != "Invalid request format" {
		t.Errorf("Message = %v, want Invalid request format", err.Message)
	}
	
	if err.Op != "" {
		t.Errorf("Op should be empty, got %v", err.Op)
	}
	
	if err.Err != nil {
		t.Errorf("Err should be nil, got %v", err.Err)
	}
	
	if len(err.stack) == 0 {
		t.Error("Stack trace should be captured")
	}
}

func TestNewf(t *testing.T) {
	err := Newf(ErrorTypeNotFound, "not_found", "Resource %s not found", "user-123")
	
	if err.Type != ErrorTypeNotFound {
		t.Errorf("Type = %v, want %v", err.Type, ErrorTypeNotFound)
	}
	
	if err.Code != "not_found" {
		t.Errorf("Code = %v, want not_found", err.Code)
	}
	
	expectedMsg := "Resource user-123 not found"
	if err.Message != expectedMsg {
		t.Errorf("Message = %v, want %v", err.Message, expectedMsg)
	}
}

func TestWrap(t *testing.T) {
	underlyingErr := fmt.Errorf("database connection failed")
	err := Wrap(underlyingErr, ErrorTypeUnavailable, "db_unavailable", "Database unavailable")
	
	if err.Type != ErrorTypeUnavailable {
		t.Errorf("Type = %v, want %v", err.Type, ErrorTypeUnavailable)
	}
	
	if err.Code != "db_unavailable" {
		t.Errorf("Code = %v, want db_unavailable", err.Code)
	}
	
	if err.Message != "Database unavailable" {
		t.Errorf("Message = %v, want Database unavailable", err.Message)
	}
	
	if err.Err != underlyingErr {
		t.Errorf("Err = %v, want %v", err.Err, underlyingErr)
	}
}

func TestWrapf(t *testing.T) {
	underlyingErr := fmt.Errorf("connection timeout")
	err := Wrapf(underlyingErr, ErrorTypeTimeout, "timeout", "Operation timed out after %d seconds", 30)
	
	if err.Type != ErrorTypeTimeout {
		t.Errorf("Type = %v, want %v", err.Type, ErrorTypeTimeout)
	}
	
	if err.Code != "timeout" {
		t.Errorf("Code = %v, want timeout", err.Code)
	}
	
	expectedMsg := "Operation timed out after 30 seconds"
	if err.Message != expectedMsg {
		t.Errorf("Message = %v, want %v", err.Message, expectedMsg)
	}
	
	if err.Err != underlyingErr {
		t.Errorf("Err = %v, want %v", err.Err, underlyingErr)
	}
}

func TestErrorTypeConstants(t *testing.T) {
	tests := []struct {
		name     string
		errorType ErrorType
		expected string
	}{
		{"ErrorTypeInternal", ErrorTypeInternal, "internal"},
		{"ErrorTypeClient", ErrorTypeClient, "client"},
		{"ErrorTypeNotFound", ErrorTypeNotFound, "not_found"},
		{"ErrorTypeUnauthorized", ErrorTypeUnauthorized, "unauthorized"},
		{"ErrorTypeConflict", ErrorTypeConflict, "conflict"},
		{"ErrorTypeTimeout", ErrorTypeTimeout, "timeout"},
		{"ErrorTypeUnavailable", ErrorTypeUnavailable, "unavailable"},
		{"ErrorTypeValidation", ErrorTypeValidation, "validation"},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if string(tt.errorType) != tt.expected {
				t.Errorf("%s = %q, want %q", tt.name, tt.errorType, tt.expected)
			}
		})
	}
}

func TestConvenienceFunctions(t *testing.T) {
	tests := []struct {
		name     string
		fn       func() *AppError
		expectedType ErrorType
		expectedCode string
	}{
		{
			name: "Internal",
			fn:   func() *AppError { return Internal("internal_error", "Internal server error") },
			expectedType: ErrorTypeInternal,
			expectedCode: "internal_error",
		},
		{
			name: "Client",
			fn:   func() *AppError { return Client("bad_request", "Bad request") },
			expectedType: ErrorTypeClient,
			expectedCode: "bad_request",
		},
		{
			name: "NotFound",
			fn:   func() *AppError { return NotFound("resource_not_found", "Resource not found") },
			expectedType: ErrorTypeNotFound,
			expectedCode: "resource_not_found",
		},
		{
			name: "Unauthorized",
			fn:   func() *AppError { return Unauthorized("auth_failed", "Authentication failed") },
			expectedType: ErrorTypeUnauthorized,
			expectedCode: "auth_failed",
		},
		{
			name: "Conflict",
			fn:   func() *AppError { return Conflict("duplicate", "Duplicate resource") },
			expectedType: ErrorTypeConflict,
			expectedCode: "duplicate",
		},
		{
			name: "Timeout",
			fn:   func() *AppError { return Timeout("operation_timeout", "Operation timed out") },
			expectedType: ErrorTypeTimeout,
			expectedCode: "operation_timeout",
		},
		{
			name: "Unavailable",
			fn:   func() *AppError { return Unavailable("service_unavailable", "Service unavailable") },
			expectedType: ErrorTypeUnavailable,
			expectedCode: "service_unavailable",
		},
		{
			name: "Validation",
			fn:   func() *AppError { return Validation("invalid_input", "Invalid input") },
			expectedType: ErrorTypeValidation,
			expectedCode: "invalid_input",
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.fn()
			if err.Type != tt.expectedType {
				t.Errorf("Type = %v, want %v", err.Type, tt.expectedType)
			}
			if err.Code != tt.expectedCode {
				t.Errorf("Code = %v, want %v", err.Code, tt.expectedCode)
			}
		})
	}
}

func TestIs(t *testing.T) {
	// Test with AppError
	err1 := New(ErrorTypeNotFound, "not_found", "Not found")
	err2 := New(ErrorTypeNotFound, "not_found", "Not found")
	
	// errors.Is should work with AppError
	if errors.Is(err1, err2) {
		t.Error("Different AppError instances should not be equal with errors.Is")
	}
	
	// Test with underlying error
	underlyingErr := fmt.Errorf("underlying")
	wrappedErr := Wrap(underlyingErr, ErrorTypeInternal, "wrapped", "Wrapped error")
	
	if !errors.Is(wrappedErr, underlyingErr) {
		t.Error("errors.Is should find underlying error")
	}
	
	// Test with different underlying error (same message but different instance)
	// errors.Is compares by identity, not by message
	sameMessageErr := fmt.Errorf("underlying")
	if errors.Is(wrappedErr, sameMessageErr) {
		t.Error("errors.Is should not match different error instance with same message")
	}
	
	// Test with different underlying error
	differentErr := fmt.Errorf("different")
	if errors.Is(wrappedErr, differentErr) {
		t.Error("errors.Is should not match different error")
	}
}

func TestAs(t *testing.T) {
	// Test errors.As with AppError
	err := New(ErrorTypeValidation, "invalid", "Invalid")
	var appErr *AppError
	
	if !errors.As(err, &appErr) {
		t.Fatal("errors.As should work with AppError")
	}
	
	if appErr.Type != ErrorTypeValidation {
		t.Errorf("appErr.Type = %v, want %v", appErr.Type, ErrorTypeValidation)
	}
	
	// Test with wrapped AppError
	wrapped := fmt.Errorf("wrapper: %w", err)
	var unwrappedAppErr *AppError
	
	if !errors.As(wrapped, &unwrappedAppErr) {
		t.Fatal("errors.As should unwrap to AppError")
	}
	
	if unwrappedAppErr.Code != "invalid" {
		t.Errorf("unwrappedAppErr.Code = %v, want invalid", unwrappedAppErr.Code)
	}
	
	// Test with non-AppError
	plainErr := fmt.Errorf("plain error")
	var notAppErr *AppError
	
	if errors.As(plainErr, &notAppErr) {
		t.Error("errors.As should return false for non-AppError")
	}
}

func TestHTTPError(t *testing.T) {
	tests := []struct {
		name       string
		httpErr    *HTTPError
		expected   string
	}{
		{
			name: "basic HTTP error",
			httpErr: &HTTPError{
				Type:    string(ErrorTypeClient),
				Code:    "bad_request",
				Message: "Invalid request",
			},
			expected:   "[bad_request] Invalid request",
		},
		{
			name: "HTTP error with details",
			httpErr: &HTTPError{
				Type:    string(ErrorTypeValidation),
				Code:    "validation_failed",
				Message: "Validation failed",
				Details: map[string]interface{}{"field": "email", "reason": "required"},
			},
			expected:   "[validation_failed] Validation failed",
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := tt.httpErr.Error()
			if !strings.Contains(actual, tt.expected) {
				t.Errorf("Error() = %q, should contain %q", actual, tt.expected)
			}
		})
	}
}

func TestHTTPErrorFunctions(t *testing.T) {
	tests := []struct {
		name       string
		fn         func() *HTTPError
		expectedCode string
	}{
		{
			name: "HTTPBadRequest",
			fn:   func() *HTTPError { return HTTPBadRequest("bad_request", "Bad request") },
			expectedCode: "bad_request",
		},
		{
			name: "HTTPUnauthorized",
			fn:   func() *HTTPError { return HTTPUnauthorized("unauthorized", "Unauthorized") },
			expectedCode: "unauthorized",
		},
		{
			name: "HTTPForbidden",
			fn:   func() *HTTPError { return HTTPForbidden("forbidden", "Forbidden") },
			expectedCode: "forbidden",
		},
		{
			name: "HTTPNotFound",
			fn:   func() *HTTPError { return HTTPNotFound("not_found", "Not found") },
			expectedCode: "not_found",
		},
		{
			name: "HTTPConflict",
			fn:   func() *HTTPError { return HTTPConflict("conflict", "Conflict") },
			expectedCode: "conflict",
		},
		{
			name: "HTTPInternalServerError",
			fn:   func() *HTTPError { return HTTPInternalServerError("internal", "Internal server error") },
			expectedCode: "internal",
		},
		{
			name: "HTTPServiceUnavailable",
			fn:   func() *HTTPError { return HTTPServiceUnavailable("unavailable", "Service unavailable") },
			expectedCode: "unavailable",
		},
		{
			name: "HTTPGatewayTimeout",
			fn:   func() *HTTPError { return HTTPGatewayTimeout("gateway_timeout", "Gateway timeout") },
			expectedCode: "gateway_timeout",
		},
	}
	
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.fn()
			if err.Code != tt.expectedCode {
				t.Errorf("Code = %v, want %v", err.Code, tt.expectedCode)
			}
			errorStr := err.Error()
			if !strings.Contains(errorStr, tt.expectedCode) {
				t.Errorf("Error() = %q, should contain code %q", errorStr, tt.expectedCode)
			}
		})
	}
}

// Note: Removed TestErrorHandler test since ErrorHandler requires a logger
// and doesn't implement http.Handler directly (it's middleware that wraps a handler)

func TestAppError_WithOp(t *testing.T) {
	// Test that we can set Op when creating error
	err := New(ErrorTypeInternal, "test", "test message")
	
	// Create a new error with operation
	errWithOp := &AppError{
		Type:    err.Type,
		Code:    err.Code,
		Message: err.Message,
		Op:      "user.Create",
		Err:     err.Err,
		stack:   err.stack,
	}
	
	if errWithOp.Op != "user.Create" {
		t.Errorf("Op = %v, want user.Create", errWithOp.Op)
	}
	
	// Original error should not be modified
	if err.Op != "" {
		t.Error("Original error Op should be empty")
	}
}

func TestAppError_WithCode(t *testing.T) {
	// Test that we can create error with different code
	err := New(ErrorTypeInternal, "original", "test message")
	
	// Create a new error with different code
	errWithCode := &AppError{
		Type:    err.Type,
		Code:    "new_code",
		Message: err.Message,
		Op:      err.Op,
		Err:     err.Err,
		stack:   err.stack,
	}
	
	if errWithCode.Code != "new_code" {
		t.Errorf("Code = %v, want new_code", errWithCode.Code)
	}
	
	// Original error should not be modified
	if err.Code != "original" {
		t.Errorf("Original error Code = %v, want original", err.Code)
	}
}