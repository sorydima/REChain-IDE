package performance

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"rechain-ide/shared/logging"
	"rechain-ide/shared/monitoring"
)

// BenchmarkResult represents the result of a single benchmark
type BenchmarkResult struct {
	Name           string        `json:"name"`
	Iterations     int           `json:"iterations"`
	TotalDuration  time.Duration `json:"total_duration"`
	AvgDuration    time.Duration `json:"avg_duration"`
	MinDuration    time.Duration `json:"min_duration"`
	MaxDuration    time.Duration `json:"max_duration"`
	P50Duration    time.Duration `json:"p50_duration"`
	P90Duration    time.Duration `json:"p90_duration"`
	P95Duration    time.Duration `json:"p95_duration"`
	P99Duration    time.Duration `json:"p99_duration"`
	Throughput     float64       `json:"throughput"` // operations per second
	SuccessCount   int           `json:"success_count"`
	ErrorCount     int           `json:"error_count"`
	MemoryUsage    uint64        `json:"memory_usage"` // in bytes
	CPUUsage       float64       `json:"cpu_usage"`    // percentage
	Timestamp      time.Time     `json:"timestamp"`
	Tags           map[string]string `json:"tags"`
}

// Benchmark defines a performance benchmark
type Benchmark interface {
	Name() string
	Setup(ctx context.Context) error
	Run(ctx context.Context, iterations int) ([]time.Duration, []error)
	Teardown(ctx context.Context) error
}

// BenchmarkSuite represents a collection of benchmarks
type BenchmarkSuite struct {
	name       string
	benchmarks []Benchmark
	logger     logging.Logger
	metrics    *monitoring.Metrics
	results    []BenchmarkResult
	outputDir  string
}

// PerformanceTestConfig holds performance test configuration
type PerformanceTestConfig struct {
	Iterations      int           `json:"iterations"`
	WarmupIterations int         `json:"warmup_iterations"`
	Concurrency     int           `json:"concurrency"`
	Duration        time.Duration `json:"duration"`
	OutputFormat    string        `json:"output_format"` // json, csv, html
	OutputDir       string        `json:"output_dir"`
	CompareWith     string        `json:"compare_with"` // Previous results file
	Thresholds      map[string]Threshold `json:"thresholds"`
}

// Threshold defines performance thresholds
type Threshold struct {
	MaxAvgDuration time.Duration `json:"max_avg_duration"`
	MinThroughput  float64       `json:"min_throughput"`
	MaxErrorRate   float64       `json:"max_error_rate"` // 0.0 to 1.0
}

// DefaultPerformanceTestConfig returns default performance test configuration
func DefaultPerformanceTestConfig() PerformanceTestConfig {
	return PerformanceTestConfig{
		Iterations:      1000,
		WarmupIterations: 100,
		Concurrency:     10,
		Duration:        30 * time.Second,
		OutputFormat:    "json",
		OutputDir:       "./performance-results",
		Thresholds:      make(map[string]Threshold),
	}
}

// NewBenchmarkSuite creates a new benchmark suite
func NewBenchmarkSuite(name string, logger logging.Logger, metrics *monitoring.Metrics) *BenchmarkSuite {
	return &BenchmarkSuite{
		name:       name,
		benchmarks: []Benchmark{},
		logger:     logger,
		metrics:    metrics,
		results:    []BenchmarkResult{},
		outputDir:  "./performance-results",
	}
}

// AddBenchmark adds a benchmark to the suite
func (bs *BenchmarkSuite) AddBenchmark(benchmark Benchmark) {
	bs.benchmarks = append(bs.benchmarks, benchmark)
}

// Run runs all benchmarks in the suite
func (bs *BenchmarkSuite) Run(ctx context.Context, config PerformanceTestConfig) ([]BenchmarkResult, error) {
	bs.logger.Info("Starting performance test suite",
		logging.String("suite", bs.name),
		logging.Int("benchmarks", len(bs.benchmarks)),
		logging.Int("iterations", config.Iterations),
		logging.Int("concurrency", config.Concurrency),
	)
	
	// Create output directory
	if err := os.MkdirAll(config.OutputDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create output directory: %w", err)
	}
	
	bs.outputDir = config.OutputDir
	
	var results []BenchmarkResult
	var mu sync.Mutex
	
	// Run benchmarks sequentially for now (could be parallelized)
	for _, benchmark := range bs.benchmarks {
		select {
		case <-ctx.Done():
			return results, ctx.Err()
		default:
			result, err := bs.runBenchmark(ctx, benchmark, config)
			if err != nil {
				bs.logger.Error("Benchmark failed",
					logging.String("benchmark", benchmark.Name()),
					logging.String("error", err.Error()),
				)
				continue
			}
			
			mu.Lock()
			results = append(results, result)
			bs.results = append(bs.results, result)
			mu.Unlock()
			
			// Check thresholds
			bs.checkThresholds(result, config)
		}
	}
	
	// Generate report
	if err := bs.generateReport(results, config); err != nil {
		bs.logger.Error("Failed to generate report", logging.String("error", err.Error()))
	}
	
	// Compare with previous results if specified
	if config.CompareWith != "" {
		if err := bs.compareWithPrevious(results, config.CompareWith); err != nil {
			bs.logger.Error("Failed to compare with previous results", logging.String("error", err.Error()))
		}
	}
	
	return results, nil
}

// runBenchmark runs a single benchmark
func (bs *BenchmarkSuite) runBenchmark(ctx context.Context, benchmark Benchmark, config PerformanceTestConfig) (BenchmarkResult, error) {
	bs.logger.Info("Running benchmark",
		logging.String("benchmark", benchmark.Name()),
	)
	
	// Setup
	if err := benchmark.Setup(ctx); err != nil {
		return BenchmarkResult{}, fmt.Errorf("setup failed: %w", err)
	}
	defer benchmark.Teardown(ctx)
	
	// Warmup
	if config.WarmupIterations > 0 {
		bs.logger.Debug("Running warmup",
			logging.String("benchmark", benchmark.Name()),
			logging.Int("iterations", config.WarmupIterations),
		)
		
		_, errs := benchmark.Run(ctx, config.WarmupIterations)
		if len(errs) > 0 && len(errs) == config.WarmupIterations {
			bs.logger.Warn("Warmup had errors",
				logging.String("benchmark", benchmark.Name()),
				logging.Int("error_count", len(errs)),
			)
		}
	}
	
	// Record memory before
	var memoryBefore uint64
	// TODO: Implement memory measurement
	
	// Run benchmark
	startTime := time.Now()
	
	var durations []time.Duration
	var errors []error
	
	if config.Concurrency > 1 {
		durations, errors = bs.runConcurrent(ctx, benchmark, config)
	} else {
		durations, errors = benchmark.Run(ctx, config.Iterations)
	}
	
	totalDuration := time.Since(startTime)
	
	// Record memory after
	var memoryAfter uint64
	// TODO: Implement memory measurement
	
	// Calculate statistics
	result := bs.calculateStatistics(benchmark.Name(), durations, errors, totalDuration, memoryBefore, memoryAfter)
	
	bs.logger.Info("Benchmark completed",
		logging.String("benchmark", benchmark.Name()),
		logging.Duration("avg_duration", result.AvgDuration),
		logging.Float64("throughput", result.Throughput),
		logging.Int("success_count", result.SuccessCount),
		logging.Int("error_count", result.ErrorCount),
	)
	
	return result, nil
}

// runConcurrent runs benchmark with concurrency
func (bs *BenchmarkSuite) runConcurrent(ctx context.Context, benchmark Benchmark, config PerformanceTestConfig) ([]time.Duration, []error) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	
	var allDurations []time.Duration
	var allErrors []error
	
	iterationsPerWorker := config.Iterations / config.Concurrency
	remaining := config.Iterations % config.Concurrency
	
	for i := 0; i < config.Concurrency; i++ {
		wg.Add(1)
		
		go func(workerID, workerIterations int) {
			defer wg.Done()
			
			durations, errors := benchmark.Run(ctx, workerIterations)
			
			mu.Lock()
			allDurations = append(allDurations, durations...)
			allErrors = append(allErrors, errors...)
			mu.Unlock()
		}(i, iterationsPerWorker)
	}
	
	// Run remaining iterations
	if remaining > 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			
			durations, errors := benchmark.Run(ctx, remaining)
			
			mu.Lock()
			allDurations = append(allDurations, durations...)
			allErrors = append(allErrors, errors...)
			mu.Unlock()
		}()
	}
	
	wg.Wait()
	
	return allDurations, allErrors
}

// calculateStatistics calculates benchmark statistics
func (bs *BenchmarkSuite) calculateStatistics(name string, durations []time.Duration, errors []error, totalDuration time.Duration, memoryBefore, memoryAfter uint64) BenchmarkResult {
	// Count non-nil errors
	errorCount := 0
	for _, err := range errors {
		if err != nil {
			errorCount++
		}
	}
	
	// Total iterations is the number of durations (each iteration produces a duration)
	iterations := len(durations)
	
	if iterations == 0 {
		return BenchmarkResult{
			Name:          name,
			Iterations:    len(errors), // If no durations, use errors length
			TotalDuration: totalDuration,
			ErrorCount:    errorCount,
			Timestamp:     time.Now(),
		}
	}
	
	// Sort durations for percentile calculation
	sortedDurations := make([]time.Duration, iterations)
	copy(sortedDurations, durations)
	sort.Slice(sortedDurations, func(i, j int) bool {
		return sortedDurations[i] < sortedDurations[j]
	})
	
	// Calculate statistics
	var total time.Duration
	min := sortedDurations[0]
	max := sortedDurations[0]
	
	for _, d := range sortedDurations {
		total += d
		if d < min {
			min = d
		}
		if d > max {
			max = d
		}
	}
	
	avg := total / time.Duration(iterations)
	
	// Calculate percentiles
	p50 := sortedDurations[int(float64(iterations)*0.5)]
	p90 := sortedDurations[int(float64(iterations)*0.9)]
	p95 := sortedDurations[int(float64(iterations)*0.95)]
	p99 := sortedDurations[int(float64(iterations)*0.99)]
	
	// Calculate throughput (operations per second)
	throughput := float64(iterations) / totalDuration.Seconds()
	
	return BenchmarkResult{
		Name:          name,
		Iterations:    iterations,
		TotalDuration: totalDuration,
		AvgDuration:   avg,
		MinDuration:   min,
		MaxDuration:   max,
		P50Duration:   p50,
		P90Duration:   p90,
		P95Duration:   p95,
		P99Duration:   p99,
		Throughput:    throughput,
		SuccessCount:  iterations - errorCount,
		ErrorCount:    errorCount,
		MemoryUsage:   memoryAfter - memoryBefore,
		Timestamp:     time.Now(),
	}
}

// checkThresholds checks if benchmark results meet thresholds
func (bs *BenchmarkSuite) checkThresholds(result BenchmarkResult, config PerformanceTestConfig) {
	if threshold, ok := config.Thresholds[result.Name]; ok {
		// Check average duration
		if threshold.MaxAvgDuration > 0 && result.AvgDuration > threshold.MaxAvgDuration {
			bs.logger.Warn("Benchmark failed duration threshold",
				logging.String("benchmark", result.Name),
				logging.Duration("avg_duration", result.AvgDuration),
				logging.Duration("max_allowed", threshold.MaxAvgDuration),
			)
		}
		
		// Check throughput
		if threshold.MinThroughput > 0 && result.Throughput < threshold.MinThroughput {
			bs.logger.Warn("Benchmark failed throughput threshold",
				logging.String("benchmark", result.Name),
				logging.Float64("throughput", result.Throughput),
				logging.Float64("min_required", threshold.MinThroughput),
			)
		}
		
		// Check error rate
		total := result.SuccessCount + result.ErrorCount
		if total > 0 {
			errorRate := float64(result.ErrorCount) / float64(total)
			if threshold.MaxErrorRate > 0 && errorRate > threshold.MaxErrorRate {
				bs.logger.Warn("Benchmark failed error rate threshold",
					logging.String("benchmark", result.Name),
					logging.Float64("error_rate", errorRate),
					logging.Float64("max_allowed", threshold.MaxErrorRate),
				)
			}
		}
	}
}

// generateReport generates performance report
func (bs *BenchmarkSuite) generateReport(results []BenchmarkResult, config PerformanceTestConfig) error {
	timestamp := time.Now().Format("2006-01-02_15-04-05")
	baseFilename := filepath.Join(bs.outputDir, fmt.Sprintf("performance_report_%s", timestamp))
	
	switch config.OutputFormat {
	case "json":
		return bs.generateJSONReport(results, baseFilename+".json")
	case "csv":
		return bs.generateCSVReport(results, baseFilename+".csv")
	case "html":
		return bs.generateHTMLReport(results, baseFilename+".html")
	default:
		return bs.generateJSONReport(results, baseFilename+".json")
	}
}

// generateJSONReport generates JSON report
func (bs *BenchmarkSuite) generateJSONReport(results []BenchmarkResult, filename string) error {
	file, err := os.Create(filename)
	if err != nil {
		return fmt.Errorf("failed to create JSON file: %w", err)
	}
	defer file.Close()
	
	encoder := json.NewEncoder(file)
	encoder.SetIndent("", "  ")
	
	if err := encoder.Encode(results); err != nil {
		return fmt.Errorf("failed to encode JSON: %w", err)
	}
	
	bs.logger.Info("JSON report generated", logging.String("filename", filename))
	return nil
}

// generateCSVReport generates CSV report
func (bs *BenchmarkSuite) generateCSVReport(results []BenchmarkResult, filename string) error {
	file, err := os.Create(filename)
	if err != nil {
		return fmt.Errorf("failed to create CSV file: %w", err)
	}
	defer file.Close()
	
	writer := csv.NewWriter(file)
	defer writer.Flush()
	
	// Write header
	header := []string{
		"Name", "Iterations", "TotalDuration", "AvgDuration", "MinDuration", "MaxDuration",
		"P50Duration", "P90Duration", "P95Duration", "P99Duration", "Throughput",
		"SuccessCount", "ErrorCount", "MemoryUsage", "Timestamp",
	}
	
	if err := writer.Write(header); err != nil {
		return fmt.Errorf("failed to write CSV header: %w", err)
	}
	
	// Write data
	for _, result := range results {
		row := []string{
			result.Name,
			fmt.Sprintf("%d", result.Iterations),
			result.TotalDuration.String(),
			result.AvgDuration.String(),
			result.MinDuration.String(),
			result.MaxDuration.String(),
			result.P50Duration.String(),
			result.P90Duration.String(),
			result.P95Duration.String(),
			result.P99Duration.String(),
			fmt.Sprintf("%.2f", result.Throughput),
			fmt.Sprintf("%d", result.SuccessCount),
			fmt.Sprintf("%d", result.ErrorCount),
			fmt.Sprintf("%d", result.MemoryUsage),
			result.Timestamp.Format(time.RFC3339),
		}
		
		if err := writer.Write(row); err != nil {
			return fmt.Errorf("failed to write CSV row: %w", err)
		}
	}
	
	bs.logger.Info("CSV report generated", logging.String("filename", filename))
	return nil
}

// generateHTMLReport generates HTML report (simplified)
func (bs *BenchmarkSuite) generateHTMLReport(results []BenchmarkResult, filename string) error {
	// Simplified HTML report - in a real implementation, this would be more comprehensive
	html := `<!DOCTYPE html>
<html>
<head>
    <title>Performance Test Report</title>
    <style>
        body { font-family: Arial, sans-serif; margin: 20px; }
        table { border-collapse: collapse; width: 100%; }
        th, td { border: 1px solid #ddd; padding: 8px; text-align: left; }
        th { background-color: #f2f2f2; }
        tr:nth-child(even) { background-color: #f9f9f9; }
        .pass { color: green; }
        .fail { color: red; }
    </style>
</head>
<body>
    <h1>Performance Test Report</h1>
    <p>Generated: ` + time.Now().Format("2006-01-02 15:04:05") + `</p>
    
    <h2>Benchmark Results</h2>
    <table>
        <tr>
            <th>Benchmark</th>
            <th>Iterations</th>
            <th>Avg Duration</th>
            <th>Throughput (ops/sec)</th>
            <th>Success</th>
            <th>Errors</th>
            <th>Status</th>
        </tr>`
	
	for _, result := range results {
		status := "PASS"
		if result.ErrorCount > 0 {
			status = "FAIL"
		}
		
		statusClass := "pass"
		if status == "FAIL" {
			statusClass = "fail"
		}
		
		html += fmt.Sprintf(`
        <tr>
            <td>%s</td>
            <td>%d</td>
            <td>%s</td>
            <td>%.2f</td>
            <td>%d</td>
            <td>%d</td>
            <td class="%s">%s</td>
        </tr>`,
			result.Name, result.Iterations, result.AvgDuration, result.Throughput,
			result.SuccessCount, result.ErrorCount, statusClass, status)
	}
	
	html += `
    </table>
</body>
</html>`
	
	if err := os.WriteFile(filename, []byte(html), 0644); err != nil {
		return fmt.Errorf("failed to write HTML file: %w", err)
	}
	
	bs.logger.Info("HTML report generated", logging.String("filename", filename))
	return nil
}

// compareWithPrevious compares current results with previous results
func (bs *BenchmarkSuite) compareWithPrevious(currentResults []BenchmarkResult, previousFile string) error {
	// Read previous results
	file, err := os.Open(previousFile)
	if err != nil {
		return fmt.Errorf("failed to open previous results file: %w", err)
	}
	defer file.Close()
	
	var previousResults []BenchmarkResult
	if err := json.NewDecoder(file).Decode(&previousResults); err != nil {
		return fmt.Errorf("failed to decode previous results: %w", err)
	}
	
	// Create comparison map
	previousMap := make(map[string]BenchmarkResult)
	for _, result := range previousResults {
		previousMap[result.Name] = result
	}
	
	// Compare
	bs.logger.Info("Comparing with previous results")
	
	for _, current := range currentResults {
		if prev, ok := previousMap[current.Name]; ok {
			// Calculate differences
			durationDiff := float64(current.AvgDuration-prev.AvgDuration) / float64(prev.AvgDuration) * 100
			throughputDiff := (current.Throughput - prev.Throughput) / prev.Throughput * 100
			
			bs.logger.Info("Benchmark comparison",
				logging.String("benchmark", current.Name),
				logging.Float64("duration_change_percent", durationDiff),
				logging.Float64("throughput_change_percent", throughputDiff),
			)
			
			// Log significant changes
			if durationDiff > 10 {
				bs.logger.Warn("Significant performance regression",
					logging.String("benchmark", current.Name),
					logging.Float64("duration_increase_percent", durationDiff),
				)
			} else if durationDiff < -10 {
				bs.logger.Info("Significant performance improvement",
					logging.String("benchmark", current.Name),
					logging.Float64("duration_decrease_percent", -durationDiff),
				)
			}
		}
	}
	
	return nil
}

// GetResults returns all benchmark results
func (bs *BenchmarkSuite) GetResults() []BenchmarkResult {
	return bs.results
}

// SaveResults saves results to file
func (bs *BenchmarkSuite) SaveResults(filename string) error {
	return bs.generateJSONReport(bs.results, filename)
}

// LoadResults loads results from file
func LoadResults(filename string) ([]BenchmarkResult, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to open results file: %w", err)
	}
	defer file.Close()
	
	var results []BenchmarkResult
	if err := json.NewDecoder(file).Decode(&results); err != nil {
		return nil, fmt.Errorf("failed to decode results: %w", err)
	}
	
	return results, nil
}