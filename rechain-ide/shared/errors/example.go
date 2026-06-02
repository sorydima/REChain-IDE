package errors

import (
	"fmt"
	"net/http"
	"net/http/httptest"

	"rechain-ide/shared/logging"
)

// Example demonstrates how to use the error handling system
func Example() {
	// Create a logger
	logger := logging.New()
	
	// Create an error handler
	errorHandler := NewErrorHandler(logger)
	
	// Example 1: Creating and using AppError
	fmt.Println("=== Example 1: AppError ===")
	
	// Create a validation error
	validationErr := Validation("invalid_email", "Email address is invalid").
		WithMetadata("email", "user@example").
		WithMetadata("field", "email")
	
	fmt.Printf("Error: %v\n", validationErr)
	fmt.Printf("Type: %v\n", validationErr.Type)
	fmt.Printf("Code: %v\n", validationErr.Code)
	fmt.Printf("Metadata: %v\n", validationErr.Metadata)
	
	// Wrap an existing error
	underlyingErr := fmt.Errorf("database connection failed")
	wrappedErr := Wrap(underlyingErr, ErrorTypeInternal, "db_connection", "Failed to connect to database")
	
	fmt.Printf("\nWrapped error: %v\n", wrappedErr)
	fmt.Printf("Unwrapped: %v\n", wrappedErr.Unwrap())
	
	// Example 2: HTTP error handling
	fmt.Println("\n=== Example 2: HTTP Error Handling ===")
	
	// Create a test HTTP handler that returns an error
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simulate an error
		err := NotFound("user_not_found", "User not found").
			WithMetadata("user_id", "12345")
		
		// Handle the error
		errorHandler.HandleError(w, r, err)
	})
	
	// Wrap with error handler middleware
	wrappedHandler := errorHandler.Middleware(handler)
	
	// Test the handler
	req := httptest.NewRequest("GET", "/users/12345", nil)
	rr := httptest.NewRecorder()
	wrappedHandler.ServeHTTP(rr, req)
	
	fmt.Printf("Status Code: %d\n", rr.Code)
	fmt.Printf("Response Body: %s\n", rr.Body.String())
	
	// Example 3: Error classification
	fmt.Println("\n=== Example 3: Error Classification ===")
	
	errors := []error{
		Validation("invalid_input", "Input is invalid"),
		Unauthorized("invalid_token", "Invalid authentication token"),
		NotFound("resource_not_found", "Resource not found"),
		Internal("internal_error", "Internal server error"),
	}
	
	for _, err := range errors {
		typ := GetType(err)
		code := GetCode(err)
		fmt.Printf("Error: %v -> Type: %v, Code: %v\n", err, typ, code)
	}
	
	// Example 4: Logging with errors
	fmt.Println("\n=== Example 4: Logging with Errors ===")
	
	// Create an error with operation context
	opErr := WithOp(validationErr, "user.Create")
	fmt.Printf("Error with operation: %v\n", opErr)
	
	// Log the error using the logging package
	logger.Error("Failed to create user",
		logging.ErrorField(opErr),
		logging.String("user_id", "12345"),
	)
}

// ExampleMiddleware shows how to integrate error handling in HTTP middleware
func ExampleMiddleware() http.Handler {
	logger := logging.New()
	errorHandler := NewErrorHandler(logger)
	
	// Your actual handler
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Your business logic here
		// If an error occurs, use errorHandler.HandleError(w, r, err)
		
		// Example: Successful response
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status": "ok"}`))
	})
	
	// Wrap with error handling middleware
	return errorHandler.Middleware(handler)
}