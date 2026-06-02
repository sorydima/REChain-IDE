# Schemas

This directory contains JSON Schema definitions and canonical JSON payload examples used across REChain IDE services.

## JSON Schema Definitions

The following JSON Schema files (Draft-07) define the structure of API payloads:

- `task_spec.schema.json` - Task submission payload schema
- `task_status.schema.json` - Task lifecycle status payload schema  
- `model_result.schema.json` - Raw model output payload schema
- `merge_result.schema.json` - Merge decision payload schema
- `artifact.schema.json` - Artifact metadata payload schema

## Example Payloads

The following files contain example payloads (legacy format):
- `task_spec.json` - Example task specification
- `task_status.json` - Example task status
- `model_result.json` - Example model result
- `merge_result.json` - Example merge result
- `artifact.json` - Example artifact

## Usage

### Validation with Go Package

Use the `validation` package from `rechain-ide/shared/validation`:

```go
import "rechain-ide/shared/validation"

// Create validator and load schemas
validator := validation.NewValidator()
err := validator.LoadSchemasFromDir("./schemas")

// Validate a task spec
taskSpec := map[string]interface{}{
    "schema_version": "0.1.0",
    "id": "task_123",
    "type": "patch",
    "input": "Fix the bug",
}
err = validator.Validate("task_spec", taskSpec)

// Use HTTP middleware
http.Handle("/tasks", validator.ValidationMiddleware("task_spec", taskHandler))
```

### Schema Features

Each JSON Schema includes:
- Full Draft-07 compliance with `$schema` and `$id`
- Required fields validation
- Type checking (string, number, boolean, object, array)
- Enum constraints for allowed values
- Pattern validation with regex
- Minimum/maximum values for numbers
- Minimum/maximum length for strings
- Examples for each schema
- Definitions for reusable types

## Versioning

See [schema_versioning.md](schema_versioning.md) for schema versioning policies.

## Validation Script

Use the validation script to test schemas:

```bash
# PowerShell
.\validate.ps1

# Or manually validate
go run rechain-ide/shared/validation/cmd/validate/main.go --schema task_spec --file example.json
```

## Adding New Schemas

1. Create a new `.schema.json` file with Draft-07 schema
2. Add `$schema`, `$id`, `title`, `description` properties
3. Define all required fields and constraints
4. Include examples in the `examples` array
5. Update this README.md
6. Test with the validation package
