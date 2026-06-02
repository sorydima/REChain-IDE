package errors

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"runtime/debug"

	"rechain-ide/shared/logging"
)

// HTTPError represents an HTTP error response
type HTTPError struct {
	Type    string                 `json:"type,omitempty"`
	Code    string                 `json:"code,omitempty"`
	Message string                 `json:"message"`
	Details map[string]interface{} `json:"details,omitempty"`
	// Internal fields (not serialized)
	statusCode int
}

// Error implements the error interface
func (e *HTTPError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("[%s] %s (HTTP %d)", e.Code, e.Message, e.statusCode)
	}
	return fmt.Sprintf("%s (HTTP %d)", e.Message, e.statusCode)
}

// ErrorHandler is an HTTP middleware that handles errors
type ErrorHandler struct {
	// Logger for error logging
	Logger logging.Logger
	// ShowInternalErrors controls whether internal error details are exposed to clients
	ShowInternalErrors bool
	// DevelopmentMode enables additional debugging information
	DevelopmentMode bool
}

// NewErrorHandler creates a new error handler
func NewErrorHandler(logger logging.Logger) *ErrorHandler {
	return &ErrorHandler{
		Logger:             logger,
		ShowInternalErrors: false,
		DevelopmentMode:    false,
	}
}

// Middleware returns an HTTP middleware that catches and handles panics
func (h *ErrorHandler) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				h.handlePanic(rec, w, r)
			}
		}()

		next.ServeHTTP(w, r)
	})
}

// HandleError writes an error response to the HTTP response writer
func (h *ErrorHandler) HandleError(w http.ResponseWriter, r *http.Request, err error) {
	httpErr := h.errorToHTTP(err)
	
	// Log the error
	h.logError(r, err, httpErr.statusCode)
	
	// Write the response
	h.writeErrorResponse(w, httpErr)
}

// errorToHTTP converts an error to an HTTPError
func (h *ErrorHandler) errorToHTTP(err error) *HTTPError {
	if err == nil {
		return &HTTPError{
			Message:    "Internal Server Error",
			statusCode: http.StatusInternalServerError,
		}
	}

	// Check if it's already an HTTPError
	if httpErr, ok := err.(*HTTPError); ok {
		return httpErr
	}

	// Check if it's an AppError
	var appErr *AppError
	if errors.As(err, &appErr) {
		statusCode := h.appErrorToStatusCode(appErr)
		httpErr := &HTTPError{
			Type:       string(appErr.Type),
			Code:       appErr.Code,
			Message:    appErr.Message,
			Details:    appErr.Metadata,
			statusCode: statusCode,
		}
		
		// In development mode, add stack trace
		if h.DevelopmentMode && appErr.stack != nil {
			if httpErr.Details == nil {
				httpErr.Details = make(map[string]interface{})
			}
			httpErr.Details["stack"] = appErr.Stack()
		}
		
		return httpErr
	}

	// Generic error
	return &HTTPError{
		Type:       string(ErrorTypeInternal),
		Message:    "Internal Server Error",
		statusCode: http.StatusInternalServerError,
	}
}

// appErrorToStatusCode maps AppError types to HTTP status codes
func (h *ErrorHandler) appErrorToStatusCode(err *AppError) int {
	switch err.Type {
	case ErrorTypeClient:
		return http.StatusBadRequest
	case ErrorTypeValidation:
		return http.StatusBadRequest
	case ErrorTypeUnauthorized:
		return http.StatusUnauthorized
	case ErrorTypeNotFound:
		return http.StatusNotFound
	case ErrorTypeConflict:
		return http.StatusConflict
	case ErrorTypeTimeout:
		return http.StatusGatewayTimeout
	case ErrorTypeUnavailable:
		return http.StatusServiceUnavailable
	case ErrorTypeInternal:
		fallthrough
	default:
		return http.StatusInternalServerError
	}
}

// handlePanic handles panics in HTTP handlers
func (h *ErrorHandler) handlePanic(rec interface{}, w http.ResponseWriter, r *http.Request) {
	// Convert panic to error
	var err error
	switch v := rec.(type) {
	case error:
		err = v
	default:
		err = fmt.Errorf("panic: %v", v)
	}

	// Create internal error with stack trace
	stack := debug.Stack()
	appErr := Internal("panic", err.Error()).
		WithMetadata("stack", string(stack))
	
	// Log the panic
	h.Logger.Error("HTTP handler panic",
		logging.String("method", r.Method),
		logging.String("path", r.URL.Path),
		logging.String("panic", fmt.Sprintf("%v", rec)),
		logging.String("stack", string(stack)),
	)
	
	// Convert to HTTP error
	httpErr := h.errorToHTTP(appErr)
	
	// Write response
	h.writeErrorResponse(w, httpErr)
}

// logError logs an error with context
func (h *ErrorHandler) logError(r *http.Request, err error, statusCode int) {
	if h.Logger == nil {
		return
	}
	
	fields := []logging.Field{
		logging.String("method", r.Method),
		logging.String("path", r.URL.Path),
		logging.Int("status", statusCode),
	}
	
	// Add error details if it's an AppError
	var appErr *AppError
	if errors.As(err, &appErr) {
		fields = append(fields,
			logging.String("error_type", string(appErr.Type)),
			logging.String("error_code", appErr.Code),
		)
		
		if appErr.Op != "" {
			fields = append(fields, logging.String("operation", appErr.Op))
		}
		
		// Add metadata as fields
		for k, v := range appErr.Metadata {
			fields = append(fields, logging.Any(k, v))
		}
	}
	
	// Log based on status code
	if statusCode >= 500 {
		h.Logger.Error("HTTP server error", fields...)
	} else if statusCode >= 400 {
		h.Logger.Warn("HTTP client error", fields...)
	} else {
		h.Logger.Info("HTTP error", fields...)
	}
}

// writeErrorResponse writes an error response in JSON format
func (h *ErrorHandler) writeErrorResponse(w http.ResponseWriter, httpErr *HTTPError) {
	// Set content type
	w.Header().Set("Content-Type", "application/json")
	
	// Set status code
	w.WriteHeader(httpErr.statusCode)
	
	// Prepare response
	resp := map[string]interface{}{
		"error": httpErr,
	}
	
	// Marshal and write response
	jsonBytes, err := json.Marshal(resp)
	if err != nil {
		// Fallback to plain text if JSON marshaling fails
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprintf(w, "Internal Server Error: failed to marshal error response")
		return
	}
	
	w.Write(jsonBytes)
}

// HTTPError convenience functions

// HTTPBadRequest creates a 400 Bad Request error
func HTTPBadRequest(code, message string) *HTTPError {
	return &HTTPError{
		Type:       string(ErrorTypeClient),
		Code:       code,
		Message:    message,
		statusCode: http.StatusBadRequest,
	}
}

// HTTPBadRequestf creates a 400 Bad Request error with formatted message
func HTTPBadRequestf(code, format string, args ...interface{}) *HTTPError {
	return HTTPBadRequest(code, fmt.Sprintf(format, args...))
}

// HTTPUnauthorized creates a 401 Unauthorized error
func HTTPUnauthorized(code, message string) *HTTPError {
	return &HTTPError{
		Type:       string(ErrorTypeUnauthorized),
		Code:       code,
		Message:    message,
		statusCode: http.StatusUnauthorized,
	}
}

// HTTPUnauthorizedf creates a 401 Unauthorized error with formatted message
func HTTPUnauthorizedf(code, format string, args ...interface{}) *HTTPError {
	return HTTPUnauthorized(code, fmt.Sprintf(format, args...))
}

// HTTPForbidden creates a 403 Forbidden error
func HTTPForbidden(code, message string) *HTTPError {
	return &HTTPError{
		Type:       string(ErrorTypeUnauthorized),
		Code:       code,
		Message:    message,
		statusCode: http.StatusForbidden,
	}
}

// HTTPForbiddenf creates a 403 Forbidden error with formatted message
func HTTPForbiddenf(code, format string, args ...interface{}) *HTTPError {
	return HTTPForbidden(code, fmt.Sprintf(format, args...))
}

// HTTPNotFound creates a 404 Not Found error
func HTTPNotFound(code, message string) *HTTPError {
	return &HTTPError{
		Type:       string(ErrorTypeNotFound),
		Code:       code,
		Message:    message,
		statusCode: http.StatusNotFound,
	}
}

// HTTPNotFoundf creates a 404 Not Found error with formatted message
func HTTPNotFoundf(code, format string, args ...interface{}) *HTTPError {
	return HTTPNotFound(code, fmt.Sprintf(format, args...))
}

// HTTPConflict creates a 409 Conflict error
func HTTPConflict(code, message string) *HTTPError {
	return &HTTPError{
		Type:       string(ErrorTypeConflict),
		Code:       code,
		Message:    message,
		statusCode: http.StatusConflict,
	}
}

// HTTPConflictf creates a 409 Conflict error with formatted message
func HTTPConflictf(code, format string, args ...interface{}) *HTTPError {
	return HTTPConflict(code, fmt.Sprintf(format, args...))
}

// HTTPInternalServerError creates a 500 Internal Server Error
func HTTPInternalServerError(code, message string) *HTTPError {
	return &HTTPError{
		Type:       string(ErrorTypeInternal),
		Code:       code,
		Message:    message,
		statusCode: http.StatusInternalServerError,
	}
}

// HTTPInternalServerErrorf creates a 500 Internal Server Error with formatted message
func HTTPInternalServerErrorf(code, format string, args ...interface{}) *HTTPError {
	return HTTPInternalServerError(code, fmt.Sprintf(format, args...))
}

// HTTPServiceUnavailable creates a 503 Service Unavailable error
func HTTPServiceUnavailable(code, message string) *HTTPError {
	return &HTTPError{
		Type:       string(ErrorTypeUnavailable),
		Code:       code,
		Message:    message,
		statusCode: http.StatusServiceUnavailable,
	}
}

// HTTPServiceUnavailablef creates a 503 Service Unavailable error with formatted message
func HTTPServiceUnavailablef(code, format string, args ...interface{}) *HTTPError {
	return HTTPServiceUnavailable(code, fmt.Sprintf(format, args...))
}

// HTTPGatewayTimeout creates a 504 Gateway Timeout error
func HTTPGatewayTimeout(code, message string) *HTTPError {
	return &HTTPError{
		Type:       string(ErrorTypeTimeout),
		Code:       code,
		Message:    message,
		statusCode: http.StatusGatewayTimeout,
	}
}

// HTTPGatewayTimeoutf creates a 504 Gateway Timeout error with formatted message
func HTTPGatewayTimeoutf(code, format string, args ...interface{}) *HTTPError {
	return HTTPGatewayTimeout(code, fmt.Sprintf(format, args...))
}