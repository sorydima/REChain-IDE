package performance

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"rechain-ide/shared/logging"
)

// MockLogger is a mock logger for testing
type MockLogger struct{}

func (m *MockLogger) Debug(msg string, fields ...logging.Field) {}
func (m *MockLogger) Info(msg string, fields ...logging.Field)  {}
func (m *MockLogger) Warn(msg string, fields ...logging.Field)  {}
func (m *MockLogger) Error(msg string, fields ...logging.Field) {}
func (m *MockLogger) Fatal(msg string, fields ...logging.Field) {}
func (m *MockLogger) Panic(msg string, fields ...logging.Field) {}
func (m *MockLogger) With(fields ...logging.Field) logging.Logger { return m }
func (m *MockLogger) SetLevel(level logging.LogLevel)           {}

func TestNewBenchmarkSuite(t *testing.T) {
	logger := &MockLogger{}
	suite := NewBenchmarkSuite("test-suite", logger, nil)
	
	if suite == nil {
		t.Fatal("Expected BenchmarkSuite to be created")
	}
	
	if suite.name != "test-suite" {
		t.Errorf("Expected suite name 'test-suite', got %s", suite.name)
	}
	
	if len(suite.benchmarks) != 0 {
		t.Errorf("Expected 0 benchmarks initially, got %d", len(suite.benchmarks))
	}
}

func TestBenchmarkSuite_AddBenchmark(t *testing.T) {
	logger := &MockLogger{}
	suite := NewBenchmarkSuite("test-suite", logger, nil)
	
	benchmark := NewSleepBenchmark("sleep-test", 1*time.Millisecond)
	suite.AddBenchmark(benchmark)
	
	if len(suite.benchmarks) != 1 {
		t.Errorf("Expected 1 benchmark after adding, got %d", len(suite.benchmarks))
	}
	
	if suite.benchmarks[0].Name() != "sleep-test" {
		t.Errorf("Expected benchmark name 'sleep-test', got %s", suite.benchmarks[0].Name())
	}
}

func TestSleepBenchmark(t *testing.T) {
	benchmark := NewSleepBenchmark("sleep-test", 1*time.Millisecond)
	
	if benchmark.Name() != "sleep-test" {
		t.Errorf("Expected benchmark name 'sleep-test', got %s", benchmark.Name())
	}
	
	// Test setup
	ctx := context.Background()
	if err := benchmark.Setup(ctx); err != nil {
		t.Fatalf("Setup failed: %v", err)
	}
	
	// Test run with small number of iterations
	iterations := 5
	durations, errors := benchmark.Run(ctx, iterations)
	
	if len(durations) != iterations {
		t.Errorf("Expected %d durations, got %d", iterations, len(durations))
	}
	
	if len(errors) != iterations {
		t.Errorf("Expected %d errors, got %d", iterations, len(errors))
	}
	
	// All durations should be approximately 1ms (or more due to scheduling)
	for i, d := range durations {
		if d < 1*time.Millisecond {
			t.Errorf("Duration %d too short: %v", i, d)
		}
		if errors[i] != nil {
			t.Errorf("Unexpected error at iteration %d: %v", i, errors[i])
		}
	}
	
	// Test teardown
	if err := benchmark.Teardown(ctx); err != nil {
		t.Fatalf("Teardown failed: %v", err)
	}
}

func TestCalculateStatistics(t *testing.T) {
	logger := &MockLogger{}
	suite := NewBenchmarkSuite("test-suite", logger, nil)
	
	// Create test durations
	durations := []time.Duration{
		10 * time.Millisecond,
		20 * time.Millisecond,
		30 * time.Millisecond,
		40 * time.Millisecond,
		50 * time.Millisecond,
	}
	
	errors := []error{}
	totalDuration := 150 * time.Millisecond
	
	result := suite.calculateStatistics("test-benchmark", durations, errors, totalDuration, 0, 0)
	
	if result.Name != "test-benchmark" {
		t.Errorf("Expected name 'test-benchmark', got %s", result.Name)
	}
	
	if result.Iterations != 5 {
		t.Errorf("Expected 5 iterations, got %d", result.Iterations)
	}
	
	if result.TotalDuration != totalDuration {
		t.Errorf("Expected total duration %v, got %v", totalDuration, result.TotalDuration)
	}
	
	// Average should be 30ms (sum 150ms / 5)
	expectedAvg := 30 * time.Millisecond
	if result.AvgDuration != expectedAvg {
		t.Errorf("Expected avg duration %v, got %v", expectedAvg, result.AvgDuration)
	}
	
	// Min should be 10ms
	expectedMin := 10 * time.Millisecond
	if result.MinDuration != expectedMin {
		t.Errorf("Expected min duration %v, got %v", expectedMin, result.MinDuration)
	}
	
	// Max should be 50ms
	expectedMax := 50 * time.Millisecond
	if result.MaxDuration != expectedMax {
		t.Errorf("Expected max duration %v, got %v", expectedMax, result.MaxDuration)
	}
	
	// P50 should be 30ms (median)
	expectedP50 := 30 * time.Millisecond
	if result.P50Duration != expectedP50 {
		t.Errorf("Expected P50 duration %v, got %v", expectedP50, result.P50Duration)
	}
	
	// Throughput should be 5 / 0.15 = 33.33 ops/sec
	expectedThroughput := 5 / 0.15
	if result.Throughput < expectedThroughput-0.1 || result.Throughput > expectedThroughput+0.1 {
		t.Errorf("Expected throughput ~%.2f, got %.2f", expectedThroughput, result.Throughput)
	}
	
	if result.SuccessCount != 5 {
		t.Errorf("Expected 5 successes, got %d", result.SuccessCount)
	}
	
	if result.ErrorCount != 0 {
		t.Errorf("Expected 0 errors, got %d", result.ErrorCount)
	}
}

func TestDefaultPerformanceTestConfig(t *testing.T) {
	config := DefaultPerformanceTestConfig()
	
	if config.Iterations != 1000 {
		t.Errorf("Expected 1000 iterations, got %d", config.Iterations)
	}
	
	if config.WarmupIterations != 100 {
		t.Errorf("Expected 100 warmup iterations, got %d", config.WarmupIterations)
	}
	
	if config.Concurrency != 10 {
		t.Errorf("Expected concurrency 10, got %d", config.Concurrency)
	}
	
	if config.Duration != 30*time.Second {
		t.Errorf("Expected duration 30s, got %v", config.Duration)
	}
	
	if config.OutputFormat != "json" {
		t.Errorf("Expected output format 'json', got %s", config.OutputFormat)
	}
	
	if config.OutputDir != "./performance-results" {
		t.Errorf("Expected output dir './performance-results', got %s", config.OutputDir)
	}
}

func TestGenerateJSONReport(t *testing.T) {
	// Create temp directory
	tempDir := t.TempDir()
	
	logger := &MockLogger{}
	suite := NewBenchmarkSuite("test-suite", logger, nil)
	suite.outputDir = tempDir
	
	// Create test result
	result := BenchmarkResult{
		Name:          "test-benchmark",
		Iterations:    100,
		TotalDuration: 1 * time.Second,
		AvgDuration:   10 * time.Millisecond,
		MinDuration:   5 * time.Millisecond,
		MaxDuration:   20 * time.Millisecond,
		P50Duration:   10 * time.Millisecond,
		P90Duration:   15 * time.Millisecond,
		P95Duration:   18 * time.Millisecond,
		P99Duration:   20 * time.Millisecond,
		Throughput:    100.0,
		SuccessCount:  95,
		ErrorCount:    5,
		Timestamp:     time.Now(),
	}
	
	results := []BenchmarkResult{result}
	
	// Generate report
	filename := filepath.Join(tempDir, "test_report.json")
	if err := suite.generateJSONReport(results, filename); err != nil {
		t.Fatalf("Failed to generate JSON report: %v", err)
	}
	
	// Verify file exists
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		t.Fatal("JSON report file was not created")
	}
	
	// Load and verify
	loadedResults, err := LoadResults(filename)
	if err != nil {
		t.Fatalf("Failed to load results: %v", err)
	}
	
	if len(loadedResults) != 1 {
		t.Errorf("Expected 1 result, got %d", len(loadedResults))
	}
	
	if loadedResults[0].Name != "test-benchmark" {
		t.Errorf("Expected benchmark name 'test-benchmark', got %s", loadedResults[0].Name)
	}
}

func TestGenerateCSVReport(t *testing.T) {
	// Create temp directory
	tempDir := t.TempDir()
	
	logger := &MockLogger{}
	suite := NewBenchmarkSuite("test-suite", logger, nil)
	suite.outputDir = tempDir
	
	// Create test result
	result := BenchmarkResult{
		Name:          "test-benchmark",
		Iterations:    100,
		TotalDuration: 1 * time.Second,
		AvgDuration:   10 * time.Millisecond,
		Timestamp:     time.Now(),
	}
	
	results := []BenchmarkResult{result}
	
	// Generate report
	filename := filepath.Join(tempDir, "test_report.csv")
	if err := suite.generateCSVReport(results, filename); err != nil {
		t.Fatalf("Failed to generate CSV report: %v", err)
	}
	
	// Verify file exists
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		t.Fatal("CSV report file was not created")
	}
	
	// Check file size
	info, err := os.Stat(filename)
	if err != nil {
		t.Fatalf("Failed to stat file: %v", err)
	}
	
	if info.Size() == 0 {
		t.Error("CSV report file is empty")
	}
}

func TestGenerateHTMLReport(t *testing.T) {
	// Create temp directory
	tempDir := t.TempDir()
	
	logger := &MockLogger{}
	suite := NewBenchmarkSuite("test-suite", logger, nil)
	suite.outputDir = tempDir
	
	// Create test result
	result := BenchmarkResult{
		Name:          "test-benchmark",
		Iterations:    100,
		TotalDuration: 1 * time.Second,
		AvgDuration:   10 * time.Millisecond,
		SuccessCount:  95,
		ErrorCount:    5,
		Timestamp:     time.Now(),
	}
	
	results := []BenchmarkResult{result}
	
	// Generate report
	filename := filepath.Join(tempDir, "test_report.html")
	if err := suite.generateHTMLReport(results, filename); err != nil {
		t.Fatalf("Failed to generate HTML report: %v", err)
	}
	
	// Verify file exists
	if _, err := os.Stat(filename); os.IsNotExist(err) {
		t.Fatal("HTML report file was not created")
	}
	
	// Check file size
	info, err := os.Stat(filename)
	if err != nil {
		t.Fatalf("Failed to stat file: %v", err)
	}
	
	if info.Size() == 0 {
		t.Error("HTML report file is empty")
	}
}

func TestCheckThresholds(t *testing.T) {
	logger := &MockLogger{}
	suite := NewBenchmarkSuite("test-suite", logger, nil)
	
	config := DefaultPerformanceTestConfig()
	config.Thresholds["test-benchmark"] = Threshold{
		MaxAvgDuration: 20 * time.Millisecond,
		MinThroughput:  50.0,
		MaxErrorRate:   0.1, // 10%
	}
	
	// Test 1: Result within thresholds
	result1 := BenchmarkResult{
		Name:        "test-benchmark",
		AvgDuration: 15 * time.Millisecond,
		Throughput:  100.0,
		SuccessCount: 90,
		ErrorCount:   10, // 10% error rate
	}
	
	// This should not log any warnings
	suite.checkThresholds(result1, config)
	
	// Test 2: Result exceeds duration threshold
	result2 := BenchmarkResult{
		Name:        "test-benchmark",
		AvgDuration: 25 * time.Millisecond, // Exceeds 20ms
		Throughput:  100.0,
		SuccessCount: 100,
		ErrorCount:   0,
	}
	
	// This should log a warning (we can't easily test the log output)
	suite.checkThresholds(result2, config)
	
	// Test 3: Result below throughput threshold
	result3 := BenchmarkResult{
		Name:        "test-benchmark",
		AvgDuration: 15 * time.Millisecond,
		Throughput:  40.0, // Below 50
		SuccessCount: 100,
		ErrorCount:   0,
	}
	
	suite.checkThresholds(result3, config)
	
	// Test 4: Result exceeds error rate threshold
	result4 := BenchmarkResult{
		Name:        "test-benchmark",
		AvgDuration: 15 * time.Millisecond,
		Throughput:  100.0,
		SuccessCount: 80,
		ErrorCount:   20, // 20% error rate, exceeds 10%
	}
	
	suite.checkThresholds(result4, config)
}

func TestBenchmarkSuite_RunSimple(t *testing.T) {
	// Skip in short mode to avoid long-running test
	if testing.Short() {
		t.Skip("Skipping benchmark test in short mode")
	}
	
	// Create temp directory
	tempDir := t.TempDir()
	
	logger := &MockLogger{}
	suite := NewBenchmarkSuite("test-suite", logger, nil)
	
	// Add a simple benchmark
	benchmark := NewSleepBenchmark("sleep-test", 1*time.Millisecond)
	suite.AddBenchmark(benchmark)
	
	// Configure with small iterations for test
	config := DefaultPerformanceTestConfig()
	config.Iterations = 10
	config.WarmupIterations = 2
	config.Concurrency = 1
	config.OutputDir = tempDir
	
	// Run benchmark suite
	ctx := context.Background()
	results, err := suite.Run(ctx, config)
	
	if err != nil {
		t.Fatalf("Failed to run benchmark suite: %v", err)
	}
	
	if len(results) != 1 {
		t.Errorf("Expected 1 benchmark result, got %d", len(results))
	}
	
	result := results[0]
	if result.Name != "sleep-test" {
		t.Errorf("Expected benchmark name 'sleep-test', got %s", result.Name)
	}
	
	if result.Iterations != 10 {
		t.Errorf("Expected 10 iterations, got %d", result.Iterations)
	}
	
	if result.SuccessCount != 10 {
		t.Errorf("Expected 10 successes, got %d", result.SuccessCount)
	}
	
	if result.ErrorCount != 0 {
		t.Errorf("Expected 0 errors, got %d", result.ErrorCount)
	}
	
	// Average duration should be approximately 1ms (or more due to scheduling)
	if result.AvgDuration < 1*time.Millisecond {
		t.Errorf("Expected avg duration >= 1ms, got %v", result.AvgDuration)
	}
}