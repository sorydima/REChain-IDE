package errors

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
)

// ErrorType represents the category of an error
type ErrorType string

const (
	// ErrorTypeInternal represents internal server errors
	ErrorTypeInternal ErrorType = "internal"
	// ErrorTypeClient represents client errors (bad request, validation, etc.)
	ErrorTypeClient ErrorType = "client"
	// ErrorTypeNotFound represents resource not found errors
	ErrorTypeNotFound ErrorType = "not_found"
	// ErrorTypeUnauthorized represents authentication/authorization errors
	ErrorTypeUnauthorized ErrorType = "unauthorized"
	// ErrorTypeConflict represents conflict errors (duplicate resources, etc.)
	ErrorTypeConflict ErrorType = "conflict"
	// ErrorTypeTimeout represents timeout errors
	ErrorTypeTimeout ErrorType = "timeout"
	// ErrorTypeUnavailable represents service unavailable errors
	ErrorTypeUnavailable ErrorType = "unavailable"
	// ErrorTypeValidation represents validation errors
	ErrorTypeValidation ErrorType = "validation"
)

// AppError represents an application error with additional context
type AppError struct {
	// Type categorizes the error
	Type ErrorType
	// Code is a machine-readable error code
	Code string
	// Message is a human-readable error message
	Message string
	// Op is the operation that caused the error (e.g., "user.Create")
	Op string
	// Err is the underlying error (if any)
	Err error
	// Stack trace (optional)
	stack []uintptr
	// Metadata contains additional context about the error
	Metadata map[string]interface{}
}

// Error implements the error interface
func (e *AppError) Error() string {
	var sb strings.Builder
	
	if e.Op != "" {
		sb.WriteString(e.Op)
		sb.WriteString(": ")
	}
	
	if e.Code != "" {
		sb.WriteString("[")
		sb.WriteString(e.Code)
		sb.WriteString("] ")
	}
	
	sb.WriteString(e.Message)
	
	if e.Err != nil {
		sb.WriteString(": ")
		sb.WriteString(e.Err.Error())
	}
	
	return sb.String()
}

// Unwrap returns the underlying error for compatibility with errors.Is/As
func (e *AppError) Unwrap() error {
	return e.Err
}

// Stack returns the stack trace as a formatted string
func (e *AppError) Stack() string {
	if len(e.stack) == 0 {
		return ""
	}
	
	var sb strings.Builder
	frames := runtime.CallersFrames(e.stack)
	
	for {
		frame, more := frames.Next()
		sb.WriteString(fmt.Sprintf("%s\n\t%s:%d\n", frame.Function, frame.File, frame.Line))
		if !more {
			break
		}
	}
	
	return sb.String()
}

// WithMetadata adds metadata to the error
func (e *AppError) WithMetadata(key string, value interface{}) *AppError {
	if e.Metadata == nil {
		e.Metadata = make(map[string]interface{})
	}
	e.Metadata[key] = value
	return e
}

// New creates a new AppError
func New(typ ErrorType, code, message string) *AppError {
	return &AppError{
		Type:    typ,
		Code:    code,
		Message: message,
		stack:   captureStack(2), // Skip New and the caller
	}
}

// Newf creates a new AppError with formatted message
func Newf(typ ErrorType, code, format string, args ...interface{}) *AppError {
	return New(typ, code, fmt.Sprintf(format, args...))
}

// Wrap wraps an existing error with additional context
func Wrap(err error, typ ErrorType, code, message string) *AppError {
	if err == nil {
		return nil
	}
	
	appErr, ok := err.(*AppError)
	if ok {
		// If it's already an AppError, update its fields
		if typ != "" {
			appErr.Type = typ
		}
		if code != "" {
			appErr.Code = code
		}
		if message != "" {
			// Prepend the new message
			appErr.Message = message + ": " + appErr.Message
		}
		return appErr
	}
	
	return &AppError{
		Type:    typ,
		Code:    code,
		Message: message,
		Err:     err,
		stack:   captureStack(2),
	}
}

// Wrapf wraps an existing error with formatted message
func Wrapf(err error, typ ErrorType, code, format string, args ...interface{}) *AppError {
	return Wrap(err, typ, code, fmt.Sprintf(format, args...))
}

// WithOp adds operation context to an error
func WithOp(err error, op string) error {
	if err == nil {
		return nil
	}
	
	appErr, ok := err.(*AppError)
	if ok {
		appErr.Op = op
		return appErr
	}
	
	return &AppError{
		Type:    ErrorTypeInternal,
		Message: err.Error(),
		Err:     err,
		Op:      op,
		stack:   captureStack(2),
	}
}

// IsType checks if an error is of a specific type
func IsType(err error, typ ErrorType) bool {
	if err == nil {
		return false
	}
	
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr.Type == typ
	}
	
	return false
}

// GetType returns the error type if it's an AppError, otherwise returns ErrorTypeInternal
func GetType(err error) ErrorType {
	if err == nil {
		return ""
	}
	
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr.Type
	}
	
	return ErrorTypeInternal
}

// GetCode returns the error code if it's an AppError, otherwise returns empty string
func GetCode(err error) string {
	if err == nil {
		return ""
	}
	
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr.Code
	}
	
	return ""
}

// GetMetadata returns the error metadata if it's an AppError, otherwise returns nil
func GetMetadata(err error) map[string]interface{} {
	if err == nil {
		return nil
	}
	
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr.Metadata
	}
	
	return nil
}

// captureStack captures the stack trace, skipping the given number of frames
func captureStack(skip int) []uintptr {
	const depth = 32
	var pcs [depth]uintptr
	n := runtime.Callers(skip+1, pcs[:])
	return pcs[:n]
}

// Convenience functions for common error types

// Internal creates an internal server error
func Internal(code, message string) *AppError {
	return New(ErrorTypeInternal, code, message)
}

// Internalf creates an internal server error with formatted message
func Internalf(code, format string, args ...interface{}) *AppError {
	return Newf(ErrorTypeInternal, code, format, args...)
}

// Client creates a client error
func Client(code, message string) *AppError {
	return New(ErrorTypeClient, code, message)
}

// Clientf creates a client error with formatted message
func Clientf(code, format string, args ...interface{}) *AppError {
	return Newf(ErrorTypeClient, code, format, args...)
}

// NotFound creates a not found error
func NotFound(code, message string) *AppError {
	return New(ErrorTypeNotFound, code, message)
}

// NotFoundf creates a not found error with formatted message
func NotFoundf(code, format string, args ...interface{}) *AppError {
	return Newf(ErrorTypeNotFound, code, format, args...)
}

// Unauthorized creates an unauthorized error
func Unauthorized(code, message string) *AppError {
	return New(ErrorTypeUnauthorized, code, message)
}

// Unauthorizedf creates an unauthorized error with formatted message
func Unauthorizedf(code, format string, args ...interface{}) *AppError {
	return Newf(ErrorTypeUnauthorized, code, format, args...)
}

// Conflict creates a conflict error
func Conflict(code, message string) *AppError {
	return New(ErrorTypeConflict, code, message)
}

// Conflictf creates a conflict error with formatted message
func Conflictf(code, format string, args ...interface{}) *AppError {
	return Newf(ErrorTypeConflict, code, format, args...)
}

// Validation creates a validation error
func Validation(code, message string) *AppError {
	return New(ErrorTypeValidation, code, message)
}

// Validationf creates a validation error with formatted message
func Validationf(code, format string, args ...interface{}) *AppError {
	return Newf(ErrorTypeValidation, code, format, args...)
}

// Timeout creates a timeout error
func Timeout(code, message string) *AppError {
	return New(ErrorTypeTimeout, code, message)
}

// Timeoutf creates a timeout error with formatted message
func Timeoutf(code, format string, args ...interface{}) *AppError {
	return Newf(ErrorTypeTimeout, code, format, args...)
}

// Unavailable creates a service unavailable error
func Unavailable(code, message string) *AppError {
	return New(ErrorTypeUnavailable, code, message)
}

// Unavailablef creates a service unavailable error with formatted message
func Unavailablef(code, format string, args ...interface{}) *AppError {
	return Newf(ErrorTypeUnavailable, code, format, args...)
}