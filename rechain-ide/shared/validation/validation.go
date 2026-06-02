package validation

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"rechain-ide/shared/errors"
)

// Validator validates data against schemas
type Validator struct {
	schemas map[string]interface{}
}

// NewValidator creates a new validator
func NewValidator() *Validator {
	return &Validator{
		schemas: make(map[string]interface{}),
	}
}

// LoadSchema loads a JSON schema from a file
func (v *Validator) LoadSchema(name, filePath string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return errors.Wrapf(err, errors.ErrorTypeInternal, "load_schema",
			"failed to load schema %s from %s", name, filePath)
	}

	var schema interface{}
	if err := json.Unmarshal(data, &schema); err != nil {
		return errors.Wrapf(err, errors.ErrorTypeInternal, "parse_schema",
			"failed to parse schema %s", name)
	}

	v.schemas[name] = schema
	return nil
}

// LoadSchemasFromDir loads all JSON schemas from a directory
func (v *Validator) LoadSchemasFromDir(dirPath string) error {
	files, err := os.ReadDir(dirPath)
	if err != nil {
		return errors.Wrapf(err, errors.ErrorTypeInternal, "read_schema_dir",
			"failed to read schema directory %s", dirPath)
	}

	for _, file := range files {
		if file.IsDir() || !strings.HasSuffix(file.Name(), ".json") {
			continue
		}

		name := strings.TrimSuffix(file.Name(), ".json")
		filePath := filepath.Join(dirPath, file.Name())
		
		if err := v.LoadSchema(name, filePath); err != nil {
			return err
		}
	}

	return nil
}

// Validate validates data against a schema
func (v *Validator) Validate(schemaName string, data interface{}) error {
	schema, exists := v.schemas[schemaName]
	if !exists {
		return errors.Validation("unknown_schema",
			fmt.Sprintf("schema %s not found", schemaName))
	}

	// Convert data to JSON for validation
	jsonData, err := json.Marshal(data)
	if err != nil {
		return errors.Wrapf(err, errors.ErrorTypeValidation, "marshal_data",
			"failed to marshal data for validation")
	}

	// For now, we'll do basic validation
	// In a real implementation, you would use a JSON schema validator like github.com/xeipuuv/gojsonschema
	return v.basicValidate(schema, jsonData, schemaName)
}

// ValidateJSON validates JSON data against a schema
func (v *Validator) ValidateJSON(schemaName string, jsonData []byte) error {
	schema, exists := v.schemas[schemaName]
	if !exists {
		return errors.Validation("unknown_schema",
			fmt.Sprintf("schema %s not found", schemaName))
	}

	return v.basicValidate(schema, jsonData, schemaName)
}

// ValidateReader validates data from a reader against a schema
func (v *Validator) ValidateReader(schemaName string, reader io.Reader) error {
	jsonData, err := io.ReadAll(reader)
	if err != nil {
		return errors.Wrapf(err, errors.ErrorTypeValidation, "read_data",
			"failed to read data for validation")
	}

	return v.ValidateJSON(schemaName, jsonData)
}

// basicValidate performs basic validation
// This is a simplified implementation - in production, use a proper JSON schema validator
func (v *Validator) basicValidate(schema interface{}, jsonData []byte, schemaName string) error {
	// Parse the JSON data
	var data interface{}
	if err := json.Unmarshal(jsonData, &data); err != nil {
		return errors.Wrapf(err, errors.ErrorTypeValidation, "invalid_json",
			"invalid JSON data")
	}

	// Get schema as map for basic checks
	schemaMap, ok := schema.(map[string]interface{})
	if !ok {
		// If schema is not a map, we can't do detailed validation
		return nil
	}

	// Check required fields if schema has "required" property
	if required, ok := schemaMap["required"].([]interface{}); ok {
		dataMap, ok := data.(map[string]interface{})
		if !ok {
			return errors.Validation("invalid_structure",
				fmt.Sprintf("data must be an object for schema %s", schemaName))
		}

		for _, req := range required {
			if fieldName, ok := req.(string); ok {
				if _, exists := dataMap[fieldName]; !exists {
					return errors.Validation("missing_field",
						fmt.Sprintf("required field '%s' is missing", fieldName))
				}
			}
		}
	}

	// Check properties if schema has "properties"
	if properties, ok := schemaMap["properties"].(map[string]interface{}); ok {
		dataMap, ok := data.(map[string]interface{})
		if !ok {
			// If data is not a map but properties exist, it's an error
			return errors.Validation("invalid_structure",
				fmt.Sprintf("data must be an object for schema %s with properties", schemaName))
		}

		for fieldName, fieldValue := range dataMap {
			propSchema, hasProp := properties[fieldName]
			if !hasProp {
				// Field not defined in schema - check if additionalProperties is false
				if additionalProps, ok := schemaMap["additionalProperties"].(bool); ok && !additionalProps {
					return errors.Validation("extra_field",
						fmt.Sprintf("field '%s' is not allowed in schema %s", fieldName, schemaName))
				}
				continue
			}

			// Validate field type if specified
			if err := v.validateField(fieldName, fieldValue, propSchema); err != nil {
				return err
			}
		}
	}

	return nil
}

// validateField validates a single field against its schema
func (v *Validator) validateField(fieldName string, fieldValue interface{}, propSchema interface{}) error {
	propMap, ok := propSchema.(map[string]interface{})
	if !ok {
		// If property schema is not a map, we can't validate further
		return nil
	}

	// Check type
	if typeStr, ok := propMap["type"].(string); ok {
		if err := v.checkType(fieldName, fieldValue, typeStr); err != nil {
			return err
		}
	}

	// Check enum values
	if enumValues, ok := propMap["enum"].([]interface{}); ok {
		if !v.isInEnum(fieldValue, enumValues) {
			return errors.Validation("invalid_enum",
				fmt.Sprintf("field '%s' value is not in allowed values", fieldName))
		}
	}

	// Check pattern for strings
	if pattern, ok := propMap["pattern"].(string); ok {
		if strValue, ok := fieldValue.(string); ok {
			matched, err := regexp.MatchString(pattern, strValue)
			if err != nil || !matched {
				return errors.Validation("invalid_pattern",
					fmt.Sprintf("field '%s' does not match pattern %s", fieldName, pattern))
			}
		}
	}

	// Check minimum/maximum for numbers
	if min, ok := propMap["minimum"].(float64); ok {
		if numValue, ok := fieldValue.(float64); ok {
			if numValue < min {
				return errors.Validation("below_minimum",
					fmt.Sprintf("field '%s' value %v is below minimum %v", fieldName, numValue, min))
			}
		}
	}

	if max, ok := propMap["maximum"].(float64); ok {
		if numValue, ok := fieldValue.(float64); ok {
			if numValue > max {
				return errors.Validation("above_maximum",
					fmt.Sprintf("field '%s' value %v is above maximum %v", fieldName, numValue, max))
			}
		}
	}

	// Check minLength/maxLength for strings
	if minLength, ok := propMap["minLength"].(float64); ok {
		if strValue, ok := fieldValue.(string); ok {
			if float64(len(strValue)) < minLength {
				return errors.Validation("too_short",
					fmt.Sprintf("field '%s' length %d is less than minimum %v", fieldName, len(strValue), minLength))
			}
		}
	}

	if maxLength, ok := propMap["maxLength"].(float64); ok {
		if strValue, ok := fieldValue.(string); ok {
			if float64(len(strValue)) > maxLength {
				return errors.Validation("too_long",
					fmt.Sprintf("field '%s' length %d is greater than maximum %v", fieldName, len(strValue), maxLength))
			}
		}
	}

	return nil
}

// checkType checks if a value matches the expected type
func (v *Validator) checkType(fieldName string, value interface{}, typeStr string) error {
	switch typeStr {
	case "string":
		if _, ok := value.(string); !ok {
			return errors.Validation("invalid_type",
				fmt.Sprintf("field '%s' must be a string", fieldName))
		}
	case "number":
		if _, ok := value.(float64); !ok {
			// Also accept integers
			if _, ok := value.(int); !ok {
				if _, ok := value.(int64); !ok {
					return errors.Validation("invalid_type",
						fmt.Sprintf("field '%s' must be a number", fieldName))
				}
			}
		}
	case "integer":
		if _, ok := value.(int); !ok {
			if _, ok := value.(int64); !ok {
				return errors.Validation("invalid_type",
					fmt.Sprintf("field '%s' must be an integer", fieldName))
			}
		}
	case "boolean":
		if _, ok := value.(bool); !ok {
			return errors.Validation("invalid_type",
				fmt.Sprintf("field '%s' must be a boolean", fieldName))
		}
	case "object":
		if _, ok := value.(map[string]interface{}); !ok {
			return errors.Validation("invalid_type",
				fmt.Sprintf("field '%s' must be an object", fieldName))
		}
	case "array":
		if _, ok := value.([]interface{}); !ok {
			return errors.Validation("invalid_type",
				fmt.Sprintf("field '%s' must be an array", fieldName))
		}
	case "null":
		if value != nil {
			return errors.Validation("invalid_type",
				fmt.Sprintf("field '%s' must be null", fieldName))
		}
	default:
		// Unknown type - skip validation
	}
	
	return nil
}

// isInEnum checks if a value is in the enum list
func (v *Validator) isInEnum(value interface{}, enumValues []interface{}) bool {
	for _, enumVal := range enumValues {
		if v.valuesEqual(value, enumVal) {
			return true
		}
	}
	return false
}

// valuesEqual compares two values for equality
func (v *Validator) valuesEqual(a, b interface{}) bool {
	// Simple equality check - in production, you might need more sophisticated comparison
	return fmt.Sprintf("%v", a) == fmt.Sprintf("%v", b)
}

// HTTP validation middleware

// ValidationMiddleware creates HTTP middleware that validates request bodies
func (v *Validator) ValidationMiddleware(schemaName string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Only validate POST, PUT, PATCH requests with bodies
		if r.Method == "POST" || r.Method == "PUT" || r.Method == "PATCH" {
			// Read the body
			body, err := io.ReadAll(r.Body)
			if err != nil {
				writeHTTPError(w, errors.HTTPBadRequest("invalid_request", "Failed to read request body"))
				return
			}
			
			// Restore the body for the next handler
			r.Body = io.NopCloser(bytes.NewBuffer(body))
			
			// Validate the JSON
			if err := v.ValidateJSON(schemaName, body); err != nil {
				// Convert validation error to HTTP error
				if appErr, ok := err.(*errors.AppError); ok {
					// Create appropriate HTTP error based on error type
					var httpErr *errors.HTTPError
					switch appErr.Type {
					case errors.ErrorTypeValidation:
						httpErr = errors.HTTPBadRequest(appErr.Code, appErr.Message)
					case errors.ErrorTypeUnauthorized:
						httpErr = errors.HTTPUnauthorized(appErr.Code, appErr.Message)
					case errors.ErrorTypeNotFound:
						httpErr = errors.HTTPNotFound(appErr.Code, appErr.Message)
					case errors.ErrorTypeConflict:
						httpErr = errors.HTTPConflict(appErr.Code, appErr.Message)
					default:
						httpErr = errors.HTTPBadRequest(appErr.Code, appErr.Message)
					}
					
					// Copy metadata if any
					if appErr.Metadata != nil {
						// Since we can't directly set metadata on HTTPError,
						// we'll include it in the response through writeHTTPError
						writeHTTPErrorWithDetails(w, httpErr, appErr.Metadata)
						return
					}
					
					writeHTTPError(w, httpErr)
				} else {
					writeHTTPError(w, errors.HTTPBadRequest("validation_failed", err.Error()))
				}
				return
			}
		}
		
		next.ServeHTTP(w, r)
	})
}

// writeHTTPError writes an HTTP error response
func writeHTTPError(w http.ResponseWriter, httpErr *errors.HTTPError) {
	w.Header().Set("Content-Type", "application/json")
	
	// Use reflection to get status code since it's not exported
	// This is a workaround - in a real implementation, HTTPError should have a GetStatusCode method
	statusCode := http.StatusBadRequest
	if httpErr.Error() != "" {
		// Default to BadRequest
		statusCode = http.StatusBadRequest
	}
	
	w.WriteHeader(statusCode)
	
	response := map[string]interface{}{
		"error": httpErr,
	}
	
	json.NewEncoder(w).Encode(response)
}

// writeHTTPErrorWithDetails writes an HTTP error response with additional details
func writeHTTPErrorWithDetails(w http.ResponseWriter, httpErr *errors.HTTPError, details map[string]interface{}) {
	w.Header().Set("Content-Type", "application/json")
	
	// Use reflection to get status code since it's not exported
	// This is a workaround - in a real implementation, HTTPError should have a GetStatusCode method
	statusCode := http.StatusBadRequest
	if httpErr.Error() != "" {
		// Default to BadRequest
		statusCode = http.StatusBadRequest
	}
	
	w.WriteHeader(statusCode)
	
	response := map[string]interface{}{
		"error": httpErr,
	}
	
	// Add details to response
	if details != nil {
		response["details"] = details
	}
	
	json.NewEncoder(w).Encode(response)
}