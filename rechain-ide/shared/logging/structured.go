package logging

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"time"
)

// LogLevel represents the severity level of a log entry
type LogLevel int

const (
	LevelDebug LogLevel = iota
	LevelInfo
	LevelWarn
	LevelError
	LevelFatal
	LevelPanic
)

var (
	levelStrings = map[LogLevel]string{
		LevelDebug: "DEBUG",
		LevelInfo:  "INFO",
		LevelWarn:  "WARN",
		LevelError: "ERROR",
		LevelFatal: "FATAL",
		LevelPanic: "PANIC",
	}
)

// Logger is a structured logger interface
type Logger interface {
	Debug(msg string, fields ...Field)
	Info(msg string, fields ...Field)
	Warn(msg string, fields ...Field)
	Error(msg string, fields ...Field)
	Fatal(msg string, fields ...Field)
	Panic(msg string, fields ...Field)
	With(fields ...Field) Logger
	SetLevel(level LogLevel)
}

// Field represents a key-value pair in structured logging
type Field struct {
	Key   string
	Value interface{}
}

// Config holds logger configuration
type Config struct {
	Level      LogLevel
	Output     io.Writer
	JSONFormat bool
	Caller     bool
	Timestamp  bool
}

// defaultConfig returns the default logger configuration
func defaultConfig() Config {
	return Config{
		Level:      LevelInfo,
		Output:     os.Stdout,
		JSONFormat: true,
		Caller:     false,
		Timestamp:  true,
	}
}

// structuredLogger implements the Logger interface
type structuredLogger struct {
	config Config
	fields []Field
	mu     sync.Mutex
}

// New creates a new structured logger
func New(config ...Config) Logger {
	var cfg Config
	if len(config) > 0 {
		cfg = config[0]
	} else {
		cfg = defaultConfig()
	}

	return &structuredLogger{
		config: cfg,
		fields: make([]Field, 0),
	}
}

// Debug logs a debug message
func (l *structuredLogger) Debug(msg string, fields ...Field) {
	l.log(LevelDebug, msg, fields)
}

// Info logs an info message
func (l *structuredLogger) Info(msg string, fields ...Field) {
	l.log(LevelInfo, msg, fields)
}

// Warn logs a warning message
func (l *structuredLogger) Warn(msg string, fields ...Field) {
	l.log(LevelWarn, msg, fields)
}

// Error logs an error message
func (l *structuredLogger) Error(msg string, fields ...Field) {
	l.log(LevelError, msg, fields)
}

// Fatal logs a fatal message and exits
func (l *structuredLogger) Fatal(msg string, fields ...Field) {
	l.log(LevelFatal, msg, fields)
	os.Exit(1)
}

// Panic logs a panic message and panics
func (l *structuredLogger) Panic(msg string, fields ...Field) {
	l.log(LevelPanic, msg, fields)
	panic(msg)
}

// With returns a new logger with additional fields
func (l *structuredLogger) With(fields ...Field) Logger {
	newFields := make([]Field, len(l.fields)+len(fields))
	copy(newFields, l.fields)
	copy(newFields[len(l.fields):], fields)

	return &structuredLogger{
		config: l.config,
		fields: newFields,
	}
}

// SetLevel sets the log level
func (l *structuredLogger) SetLevel(level LogLevel) {
	l.config.Level = level
}

// log is the internal logging method
func (l *structuredLogger) log(level LogLevel, msg string, fields []Field) {
	if level < l.config.Level {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	entry := l.createLogEntry(level, msg, fields)

	if l.config.JSONFormat {
		l.writeJSON(entry)
	} else {
		l.writeText(entry)
	}
}

// createLogEntry creates a log entry with all fields
func (l *structuredLogger) createLogEntry(level LogLevel, msg string, fields []Field) map[string]interface{} {
	entry := make(map[string]interface{})

	// Add timestamp
	if l.config.Timestamp {
		entry["timestamp"] = time.Now().UTC().Format(time.RFC3339)
	}

	// Add level
	entry["level"] = levelStrings[level]

	// Add message
	entry["message"] = msg

	// Add caller information
	if l.config.Caller {
		if pc, file, line, ok := runtime.Caller(3); ok {
			funcName := runtime.FuncForPC(pc).Name()
			entry["caller"] = fmt.Sprintf("%s:%d %s", file, line, funcName)
		}
	}

	// Add logger fields
	for _, field := range l.fields {
		entry[field.Key] = field.Value
	}

	// Add message fields
	for _, field := range fields {
		entry[field.Key] = field.Value
	}

	return entry
}

// writeJSON writes a log entry in JSON format
func (l *structuredLogger) writeJSON(entry map[string]interface{}) {
	data, err := json.Marshal(entry)
	if err != nil {
		// Fallback to text logging if JSON marshaling fails
		l.config.JSONFormat = false
		l.writeText(entry)
		return
	}

	fmt.Fprintln(l.config.Output, string(data))
}

// writeText writes a log entry in text format
func (l *structuredLogger) writeText(entry map[string]interface{}) {
	var parts []string

	if timestamp, ok := entry["timestamp"].(string); ok && l.config.Timestamp {
		parts = append(parts, timestamp)
	}

	if level, ok := entry["level"].(string); ok {
		parts = append(parts, level)
	}

	if msg, ok := entry["message"].(string); ok {
		parts = append(parts, msg)
	}

	// Add additional fields
	for key, value := range entry {
		if key == "timestamp" || key == "level" || key == "message" || key == "caller" {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s=%v", key, value))
	}

	// Add caller at the end
	if caller, ok := entry["caller"].(string); ok && l.config.Caller {
		parts = append(parts, fmt.Sprintf("caller=%s", caller))
	}

	fmt.Fprintln(l.config.Output, strings.Join(parts, " "))
}

// Helper functions for creating fields

// String creates a string field
func String(key, value string) Field {
	return Field{Key: key, Value: value}
}

// Int creates an integer field
func Int(key string, value int) Field {
	return Field{Key: key, Value: value}
}

// Int64 creates an int64 field
func Int64(key string, value int64) Field {
	return Field{Key: key, Value: value}
}

// Uint64 creates a uint64 field
func Uint64(key string, value uint64) Field {
	return Field{Key: key, Value: value}
}

// Float64 creates a float64 field
func Float64(key string, value float64) Field {
	return Field{Key: key, Value: value}
}

// Bool creates a boolean field
func Bool(key string, value bool) Field {
	return Field{Key: key, Value: value}
}

// ErrorField creates an error field
func ErrorField(err error) Field {
	if err == nil {
		return String("error", "<nil>")
	}
	return String("error", err.Error())
}

// Any creates a field with any value
func Any(key string, value interface{}) Field {
	return Field{Key: key, Value: value}
}

// Duration creates a duration field
func Duration(key string, value time.Duration) Field {
	return Field{Key: key, Value: value.String()}
}

// Context logger

type contextKey string

const loggerKey contextKey = "logger"

// WithContext returns a new context with the logger
func WithContext(ctx context.Context, logger Logger) context.Context {
	return context.WithValue(ctx, loggerKey, logger)
}

// FromContext returns the logger from the context
func FromContext(ctx context.Context) Logger {
	if logger, ok := ctx.Value(loggerKey).(Logger); ok {
		return logger
	}
	return New()
}

// Request-scoped logging

// RequestLogger creates a logger with request-specific fields
func RequestLogger(r *http.Request) Logger {
	requestID := r.Header.Get("X-Request-Id")
	if requestID == "" {
		requestID = NewRequestID()
	}

	logger := New().With(
		String("request_id", requestID),
		String("method", r.Method),
		String("path", r.URL.Path),
		String("remote_addr", r.RemoteAddr),
	)

	return logger
}

// Global logger instance

var (
	globalLogger Logger
	globalOnce   sync.Once
)

// GetGlobal returns the global logger instance
func GetGlobal() Logger {
	globalOnce.Do(func() {
		globalLogger = New()
	})
	return globalLogger
}

// SetGlobal sets the global logger instance
func SetGlobal(logger Logger) {
	globalLogger = logger
}

// Convenience functions using global logger

// Debug logs a debug message using the global logger
func Debug(msg string, fields ...Field) {
	GetGlobal().Debug(msg, fields...)
}

// Info logs an info message using the global logger
func Info(msg string, fields ...Field) {
	GetGlobal().Info(msg, fields...)
}

// Warn logs a warning message using the global logger
func Warn(msg string, fields ...Field) {
	GetGlobal().Warn(msg, fields...)
}

// Error logs an error message using the global logger
func Error(msg string, fields ...Field) {
	GetGlobal().Error(msg, fields...)
}

// Fatal logs a fatal message using the global logger
func Fatal(msg string, fields ...Field) {
	GetGlobal().Fatal(msg, fields...)
}

// Panic logs a panic message using the global logger
func Panic(msg string, fields ...Field) {
	GetGlobal().Panic(msg, fields...)
}

// ErrorWithErr logs an error message with an error object
func ErrorWithErr(msg string, err error, fields ...Field) {
	allFields := append(fields, ErrorField(err))
	GetGlobal().Error(msg, allFields...)
}

// WarnWithErr logs a warning message with an error object
func WarnWithErr(msg string, err error, fields ...Field) {
	allFields := append(fields, ErrorField(err))
	GetGlobal().Warn(msg, allFields...)
}

// ErrorFields creates fields from an AppError (from errors package)
func ErrorFields(err error) []Field {
	if err == nil {
		return []Field{String("error", "<nil>")}
	}
	
	// Try to cast to AppError from errors package
	// We use reflection to avoid direct dependency
	errType := reflect.TypeOf(err)
	if errType != nil && errType.String() == "*errors.AppError" {
		// Use reflection to extract fields
		v := reflect.ValueOf(err).Elem()
		
		fields := []Field{
			String("error", err.Error()),
		}
		
		// Try to get Type field
		typeField := v.FieldByName("Type")
		if typeField.IsValid() && typeField.CanInterface() {
			if typ, ok := typeField.Interface().(string); ok {
				fields = append(fields, String("error_type", typ))
			}
		}
		
		// Try to get Code field
		codeField := v.FieldByName("Code")
		if codeField.IsValid() && codeField.CanInterface() {
			if code, ok := codeField.Interface().(string); ok {
				fields = append(fields, String("error_code", code))
			}
		}
		
		// Try to get Op field
		opField := v.FieldByName("Op")
		if opField.IsValid() && opField.CanInterface() {
			if op, ok := opField.Interface().(string); ok {
				fields = append(fields, String("error_op", op))
			}
		}
		
		// Try to get Metadata field
		metaField := v.FieldByName("Metadata")
		if metaField.IsValid() && metaField.CanInterface() {
			if metadata, ok := metaField.Interface().(map[string]interface{}); ok {
				for k, v := range metadata {
					fields = append(fields, Any("error_"+k, v))
				}
			}
		}
		
		return fields
	}
	
	// For regular errors, just return the error field
	return []Field{String("error", err.Error())}
}