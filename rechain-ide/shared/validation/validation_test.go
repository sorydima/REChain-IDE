package validation

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"rechain-ide/shared/errors"
)

func TestNewValidator(t *testing.T) {
	v := NewValidator()
	if v == nil {
		t.Fatal("NewValidator returned nil")
	}
	if v.schemas == nil {
		t.Error("Validator schemas map not initialized")
	}
}

func TestLoadSchema(t *testing.T) {
	v := NewValidator()

	// Create a temporary schema file
	tempDir := t.TempDir()
	schemaFile := filepath.Join(tempDir, "test_schema.json")
	schemaContent := `{
		"$schema": "http://json-schema.org/draft-07/schema#",
		"type": "object",
		"properties": {
			"name": {"type": "string"},
			"age": {"type": "number", "minimum": 0}
		},
		"required": ["name"]
	}`

	if err := os.WriteFile(schemaFile, []byte(schemaContent), 0644); err != nil {
		t.Fatalf("Failed to write schema file: %v", err)
	}

	// Load the schema
	err := v.LoadSchema("test", schemaFile)
	if err != nil {
		t.Fatalf("LoadSchema failed: %v", err)
	}

	// Verify schema was loaded
	if _, exists := v.schemas["test"]; !exists {
		t.Error("Schema not loaded into validator")
	}
}

func TestLoadSchema_InvalidJSON(t *testing.T) {
	v := NewValidator()

	tempDir := t.TempDir()
	schemaFile := filepath.Join(tempDir, "invalid.json")
	if err := os.WriteFile(schemaFile, []byte("{ invalid json }"), 0644); err != nil {
		t.Fatalf("Failed to write invalid schema file: %v", err)
	}

	err := v.LoadSchema("invalid", schemaFile)
	if err == nil {
		t.Error("Expected error for invalid JSON, got nil")
	}
}

func TestLoadSchemasFromDir(t *testing.T) {
	v := NewValidator()

	tempDir := t.TempDir()

	// Create multiple schema files
	schemas := map[string]string{
		"schema1.json": `{"type": "object", "properties": {"id": {"type": "string"}}}`,
		"schema2.json": `{"type": "object", "properties": {"value": {"type": "number"}}}`,
		"not_json.txt": "not a json file",
	}

	for filename, content := range schemas {
		filePath := filepath.Join(tempDir, filename)
		if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
			t.Fatalf("Failed to write %s: %v", filename, err)
		}
	}

	// Load schemas from directory
	err := v.LoadSchemasFromDir(tempDir)
	if err != nil {
		t.Fatalf("LoadSchemasFromDir failed: %v", err)
	}

	// Verify only JSON files were loaded
	if _, exists := v.schemas["schema1"]; !exists {
		t.Error("schema1 not loaded")
	}
	if _, exists := v.schemas["schema2"]; !exists {
		t.Error("schema2 not loaded")
	}
	if _, exists := v.schemas["not_json"]; exists {
		t.Error("non-JSON file should not be loaded")
	}
}

func TestValidate_RequiredFields(t *testing.T) {
	v := NewValidator()

	// Load a simple schema
	schema := map[string]interface{}{
		"type": "object",
		"required": []interface{}{"id", "name"},
		"properties": map[string]interface{}{
			"id":   map[string]interface{}{"type": "string"},
			"name": map[string]interface{}{"type": "string"},
			"age":  map[string]interface{}{"type": "number"},
		},
	}
	v.schemas["test"] = schema

	// Test missing required field
	data := map[string]interface{}{
		"id": "123",
		// missing "name"
	}
	err := v.Validate("test", data)
	if err == nil {
		t.Error("Expected validation error for missing required field")
	} else if appErr, ok := err.(*errors.AppError); ok {
		if appErr.Type != errors.ErrorTypeValidation {
			t.Errorf("Expected validation error type, got %v", appErr.Type)
		}
	}

	// Test valid data
	data = map[string]interface{}{
		"id":   "123",
		"name": "test",
		"age":  25,
	}
	err = v.Validate("test", data)
	if err != nil {
		t.Errorf("Unexpected validation error: %v", err)
	}
}

func TestValidate_FieldTypes(t *testing.T) {
	v := NewValidator()

	schema := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"name": map[string]interface{}{"type": "string"},
			"age":  map[string]interface{}{"type": "number"},
			"active": map[string]interface{}{
				"type": "boolean",
			},
		},
	}
	v.schemas["test"] = schema

	tests := []struct {
		name     string
		data     map[string]interface{}
		shouldErr bool
	}{
		{
			name: "valid types",
			data: map[string]interface{}{
				"name":   "John",
				"age":    30.0,
				"active": true,
			},
			shouldErr: false,
		},
		{
			name: "invalid string type",
			data: map[string]interface{}{
				"name":   123, // should be string
				"age":    30.0,
				"active": true,
			},
			shouldErr: true,
		},
		{
			name: "invalid number type",
			data: map[string]interface{}{
				"name":   "John",
				"age":    "thirty", // should be number
				"active": true,
			},
			shouldErr: true,
		},
		{
			name: "invalid boolean type",
			data: map[string]interface{}{
				"name":   "John",
				"age":    30.0,
				"active": "yes", // should be boolean
			},
			shouldErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := v.Validate("test", tt.data)
			if tt.shouldErr && err == nil {
				t.Error("Expected validation error, got nil")
			}
			if !tt.shouldErr && err != nil {
				t.Errorf("Unexpected validation error: %v", err)
			}
		})
	}
}

func TestValidateJSON(t *testing.T) {
	v := NewValidator()

	schema := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"id": map[string]interface{}{"type": "string"},
		},
	}
	v.schemas["test"] = schema

	// Valid JSON
	validJSON := []byte(`{"id": "123"}`)
	err := v.ValidateJSON("test", validJSON)
	if err != nil {
		t.Errorf("Unexpected validation error: %v", err)
	}

	// Invalid JSON
	invalidJSON := []byte(`{invalid json}`)
	err = v.ValidateJSON("test", invalidJSON)
	if err == nil {
		t.Error("Expected error for invalid JSON, got nil")
	}

	// Valid JSON but invalid schema
	invalidSchemaJSON := []byte(`{"id": 123}`) // id should be string
	err = v.ValidateJSON("test", invalidSchemaJSON)
	if err == nil {
		t.Error("Expected validation error for type mismatch, got nil")
	}
}

func TestValidateReader(t *testing.T) {
	v := NewValidator()

	schema := map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"value": map[string]interface{}{"type": "string"},
		},
	}
	v.schemas["test"] = schema

	// Valid reader
	reader := bytes.NewReader([]byte(`{"value": "test"}`))
	err := v.ValidateReader("test", reader)
	if err != nil {
		t.Errorf("Unexpected validation error: %v", err)
	}

	// Invalid reader (empty)
	emptyReader := bytes.NewReader([]byte{})
	err = v.ValidateReader("test", emptyReader)
	if err == nil {
		t.Error("Expected error for empty reader, got nil")
	}
}

func TestValidationMiddleware(t *testing.T) {
	v := NewValidator()

	// Create a simple schema
	schema := map[string]interface{}{
		"type": "object",
		"required": []interface{}{"action"},
		"properties": map[string]interface{}{
			"action": map[string]interface{}{"type": "string"},
		},
	}
	v.schemas["test"] = schema

	// Create a test handler
	handlerCalled := false
	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlerCalled = true
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Wrap with validation middleware
	middleware := v.ValidationMiddleware("test", testHandler)

	tests := []struct {
		name       string
		method     string
		body       string
		expectCall bool
		expectCode int
	}{
		{
			name:       "POST with valid JSON",
			method:     "POST",
			body:       `{"action": "test"}`,
			expectCall: true,
			expectCode: http.StatusOK,
		},
		{
			name:       "POST with invalid JSON",
			method:     "POST",
			body:       `{invalid}`,
			expectCall: false,
			expectCode: http.StatusBadRequest,
		},
		{
			name:       "POST missing required field",
			method:     "POST",
			body:       `{"other": "field"}`,
			expectCall: false,
			expectCode: http.StatusBadRequest,
		},
		{
			name:       "GET request (no validation)",
			method:     "GET",
			body:       "",
			expectCall: true,
			expectCode: http.StatusOK,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handlerCalled = false
			req := httptest.NewRequest(tt.method, "/", bytes.NewReader([]byte(tt.body)))
			rr := httptest.NewRecorder()

			middleware.ServeHTTP(rr, req)

			if handlerCalled != tt.expectCall {
				t.Errorf("Handler called = %v, want %v", handlerCalled, tt.expectCall)
			}

			if rr.Code != tt.expectCode {
				t.Errorf("Status code = %v, want %v", rr.Code, tt.expectCode)
			}
		})
	}
}

func TestValidationMiddleware_UnknownSchema(t *testing.T) {
	v := NewValidator()

	testHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("Handler should not be called for unknown schema")
	})

	middleware := v.ValidationMiddleware("unknown", testHandler)

	req := httptest.NewRequest("POST", "/", bytes.NewReader([]byte(`{"test": "data"}`)))
	rr := httptest.NewRecorder()

	middleware.ServeHTTP(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("Expected BadRequest for unknown schema, got %v", rr.Code)
	}
}

func TestCheckType(t *testing.T) {
	v := NewValidator()

	tests := []struct {
		name     string
		value    interface{}
		typeStr  string
		shouldErr bool
	}{
		{"valid string", "test", "string", false},
		{"invalid string", 123, "string", true},
		{"valid number int", 123, "number", false},
		{"valid number float64", 123.45, "number", false},
		{"invalid number", "123", "number", true},
		{"valid integer int", 123, "integer", false},
		{"valid integer int64", int64(123), "integer", false},
		{"invalid integer float", 123.45, "integer", true},
		{"valid boolean true", true, "boolean", false},
		{"valid boolean false", false, "boolean", false},
		{"invalid boolean", "true", "boolean", true},
		{"valid object", map[string]interface{}{"key": "value"}, "object", false},
		{"invalid object", "not object", "object", true},
		{"valid array", []interface{}{"item1", "item2"}, "array", false},
		{"invalid array", "not array", "array", true},
		{"valid null", nil, "null", false},
		{"invalid null", "not null", "null", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := v.checkType("testField", tt.value, tt.typeStr)
			if tt.shouldErr && err == nil {
				t.Error("Expected type error, got nil")
			}
			if !tt.shouldErr && err != nil {
				t.Errorf("Unexpected type error: %v", err)
			}
		})
	}
}

func TestIsInEnum(t *testing.T) {
	v := NewValidator()

	enumValues := []interface{}{"value1", "value2", 123, true}

	tests := []struct {
		name     string
		value    interface{}
		expected bool
	}{
		{"string in enum", "value1", true},
		{"string not in enum", "value3", false},
		{"number in enum", 123, true},
		{"number not in enum", 456, false},
		{"boolean in enum", true, true},
		{"boolean not in enum", false, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := v.isInEnum(tt.value, enumValues)
			if result != tt.expected {
				t.Errorf("isInEnum(%v) = %v, want %v", tt.value, result, tt.expected)
			}
		})
	}
}

func TestWriteHTTPError(t *testing.T) {
	// Test writeHTTPError function
	rr := httptest.NewRecorder()
	httpErr := errors.HTTPBadRequest("test_code", "Test message")

	writeHTTPError(rr, httpErr)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("Status code = %v, want %v", rr.Code, http.StatusBadRequest)
	}

	contentType := rr.Header().Get("Content-Type")
	if contentType != "application/json" {
		t.Errorf("Content-Type = %v, want application/json", contentType)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if errorObj, ok := response["error"].(map[string]interface{}); ok {
		if errorObj["code"] != "test_code" {
			t.Errorf("Error code = %v, want test_code", errorObj["code"])
		}
	} else {
		t.Error("Response missing error object")
	}
}

func TestWriteHTTPErrorWithDetails(t *testing.T) {
	rr := httptest.NewRecorder()
	httpErr := errors.HTTPBadRequest("test_code", "Test message")
	details := map[string]interface{}{
		"field":   "username",
		"reason":  "already exists",
	}

	writeHTTPErrorWithDetails(rr, httpErr, details)

	if rr.Code != http.StatusBadRequest {
		t.Errorf("Status code = %v, want %v", rr.Code, http.StatusBadRequest)
	}

	var response map[string]interface{}
	if err := json.Unmarshal(rr.Body.Bytes(), &response); err != nil {
		t.Fatalf("Failed to unmarshal response: %v", err)
	}

	if detailsObj, ok := response["details"].(map[string]interface{}); ok {
		if detailsObj["field"] != "username" {
			t.Errorf("Details field = %v, want username", detailsObj["field"])
		}
	} else {
		t.Error("Response missing details object")
	}
}