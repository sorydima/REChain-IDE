package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"rechain-ide/quantum/internal"
	"rechain-ide/shared/logging"
	"rechain-ide/shared/monitoring"
)

const schemaVersion = "0.2.0"

type OptimizeRequest struct {
	SchemaVersion string      `json:"schema_version"`
	Candidates    []Candidate `json:"candidates"`
	Objective     string      `json:"objective"`
	Algorithm     string      `json:"algorithm"` // "classic", "annealing", "quantum"
}

type Candidate struct {
	ID        string    `json:"id"`
	CostUSD   float64   `json:"cost_usd"`
	LatencyMs float64   `json:"latency_ms"`
	Quality   float64   `json:"quality"`
	Position  []float64 `json:"position,omitempty"` // For quantum algorithms
}

type OptimizeResponse struct {
	SchemaVersion string  `json:"schema_version"`
	SelectedID    string  `json:"selected_id"`
	Score         float64 `json:"score"`
	Rationale     string  `json:"rationale"`
	Evaluated     int     `json:"evaluated"`
	Algorithm     string  `json:"algorithm"`
	QuantumScore  float64 `json:"quantum_score,omitempty"`
	Convergence   float64 `json:"convergence,omitempty"`
	Iterations    int     `json:"iterations,omitempty"`
}

type EmbeddingRequest struct {
	SchemaVersion string `json:"schema_version"`
	Text          string `json:"text"`
	Dimensions    int    `json:"dimensions,omitempty"`
}

type EmbeddingResponse struct {
	SchemaVersion string    `json:"schema_version"`
	Embedding     []float64 `json:"embedding"`
	Dimensions    int       `json:"dimensions"`
	TextHash      string    `json:"text_hash"`
}

type SimilarityRequest struct {
	SchemaVersion string    `json:"schema_version"`
	Embedding1    []float64 `json:"embedding1"`
	Embedding2    []float64 `json:"embedding2"`
}

type SimilarityResponse struct {
	SchemaVersion   string  `json:"schema_version"`
	Similarity      float64 `json:"similarity"`
	QuantumBoost    float64 `json:"quantum_boost"`
	Interpretation  string  `json:"interpretation"`
}

type Metrics struct {
	mu          sync.Mutex
	optimize    int
	embedding   int
	similarity  int
	health      int
	latencyMs   []int64
}

func (m *Metrics) IncOptimize()    { m.mu.Lock(); m.optimize++; m.mu.Unlock() }
func (m *Metrics) IncEmbedding()   { m.mu.Lock(); m.embedding++; m.mu.Unlock() }
func (m *Metrics) IncSimilarity()  { m.mu.Lock(); m.similarity++; m.mu.Unlock() }
func (m *Metrics) IncHealth()      { m.mu.Lock(); m.health++; m.mu.Unlock() }

func (m *Metrics) Observe(ms int64) {
	m.mu.Lock()
	m.latencyMs = append(m.latencyMs, ms)
	if len(m.latencyMs) > 100 {
		m.latencyMs = m.latencyMs[len(m.latencyMs)-100:]
	}
	m.mu.Unlock()
}

func (m *Metrics) Snapshot() map[string]int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return map[string]int{
		"optimize":   m.optimize,
		"embedding":  m.embedding,
		"similarity": m.similarity,
		"health":     m.health,
	}
}

func main() {
	mux := http.NewServeMux()
	metrics := &Metrics{}
	quantumOptimizer := internal.NewQuantumOptimizer()
	
	// Initialize monitoring
	monitor, err := monitoring.NewMetrics("quantum")
	if err != nil {
		log.Printf("Warning: Failed to initialize monitoring: %v", err)
	}

	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		metrics.IncHealth()
		if monitor != nil {
			monitor.IncCounter("health_checks_total", nil)
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("ok"))
	})

	mux.HandleFunc("/optimize", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		start := time.Now()
		metrics.IncOptimize()

		var req OptimizeRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		if req.SchemaVersion == "" {
			req.SchemaVersion = schemaVersion
		}
		if len(req.Candidates) == 0 {
			http.Error(w, "no candidates", http.StatusBadRequest)
			return
		}

		// Convert to internal candidates
		internalCands := make([]internal.Candidate, len(req.Candidates))
		for i, cand := range req.Candidates {
			internalCands[i] = internal.Candidate{
				ID:        cand.ID,
				CostUSD:   cand.CostUSD,
				LatencyMs: cand.LatencyMs,
				Quality:   cand.Quality,
				Position:  cand.Position,
			}
		}

		var result internal.OptimizationResult
		algorithm := strings.ToLower(req.Algorithm)
		
		switch algorithm {
		case "annealing":
			result = quantumOptimizer.SimulatedAnnealing(
				internalCands,
				req.Objective,
				1000.0,  // initial temperature
				0.95,    // cooling rate
				1000,    // iterations
			)
		case "quantum":
			result = quantumOptimizer.QuantumAnnealingSimulation(
				internalCands,
				req.Objective,
				0.5,     // tunneling strength
				500,     // annealing steps
			)
		default: // "classic" or empty
			selected, score, rationale := selectCandidate(req.Candidates, req.Objective)
			result = internal.OptimizationResult{
				SelectedID: selected,
				Score:      score,
				Rationale:  rationale,
				Iterations: len(req.Candidates),
			}
		}

		resp := OptimizeResponse{
			SchemaVersion: req.SchemaVersion,
			SelectedID:    result.SelectedID,
			Score:         result.Score,
			Rationale:     result.Rationale,
			Evaluated:     len(req.Candidates),
			Algorithm:     algorithm,
			QuantumScore:  result.QuantumScore,
			Convergence:   result.Convergence,
			Iterations:    result.Iterations,
		}
		
		metrics.Observe(time.Since(start).Milliseconds())
		if monitor != nil {
			monitor.ObserveHistogram("optimize_latency_seconds", time.Since(start).Seconds(), nil)
			monitor.IncCounter("optimize_requests_total", map[string]string{"algorithm": algorithm})
		}
		
		writeJSON(w, resp)
	})

	mux.HandleFunc("/embedding", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		start := time.Now()
		metrics.IncEmbedding()

		var req EmbeddingRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		if req.SchemaVersion == "" {
			req.SchemaVersion = schemaVersion
		}
		if req.Text == "" {
			http.Error(w, "text is required", http.StatusBadRequest)
			return
		}
		if req.Dimensions <= 0 {
			req.Dimensions = 256 // Default dimension
		}

		embedding := quantumOptimizer.GenerateEmbedding(req.Text, req.Dimensions)
		
		// Simple text hash for identification
		textHash := strconv.FormatUint(uint64(hashString(req.Text)), 16)
		
		resp := EmbeddingResponse{
			SchemaVersion: req.SchemaVersion,
			Embedding:     embedding,
			Dimensions:    req.Dimensions,
			TextHash:      textHash,
		}
		
		metrics.Observe(time.Since(start).Milliseconds())
		if monitor != nil {
			monitor.ObserveHistogram("embedding_latency_seconds", time.Since(start).Seconds(), nil)
			monitor.IncCounter("embedding_requests_total", nil)
		}
		
		writeJSON(w, resp)
	})

	mux.HandleFunc("/similarity", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		start := time.Now()
		metrics.IncSimilarity()

		var req SimilarityRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "invalid json", http.StatusBadRequest)
			return
		}
		if req.SchemaVersion == "" {
			req.SchemaVersion = schemaVersion
		}
		if len(req.Embedding1) == 0 || len(req.Embedding2) == 0 {
			http.Error(w, "embeddings are required", http.StatusBadRequest)
			return
		}

		similarity := quantumOptimizer.CalculateSimilarity(req.Embedding1, req.Embedding2)
		quantumBoost := similarity * 0.1 // Simulated quantum enhancement
		
		interpretation := "low similarity"
		if similarity > 0.7 {
			interpretation = "high similarity"
		} else if similarity > 0.3 {
			interpretation = "moderate similarity"
		}
		
		resp := SimilarityResponse{
			SchemaVersion:  req.SchemaVersion,
			Similarity:     similarity,
			QuantumBoost:   quantumBoost,
			Interpretation: interpretation,
		}
		
		metrics.Observe(time.Since(start).Milliseconds())
		if monitor != nil {
			monitor.ObserveHistogram("similarity_latency_seconds", time.Since(start).Seconds(), nil)
			monitor.IncCounter("similarity_requests_total", nil)
		}
		
		writeJSON(w, resp)
	})

	mux.HandleFunc("/metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		snap := metrics.Snapshot()
		lines := []string{
			"# HELP rechain_quantum_optimize_total Optimize requests",
			"# TYPE rechain_quantum_optimize_total counter",
			"rechain_quantum_optimize_total " + strconv.Itoa(snap["optimize"]),
			"# HELP rechain_quantum_embedding_total Embedding requests",
			"# TYPE rechain_quantum_embedding_total counter",
			"rechain_quantum_embedding_total " + strconv.Itoa(snap["embedding"]),
			"# HELP rechain_quantum_similarity_total Similarity requests",
			"# TYPE rechain_quantum_similarity_total counter",
			"rechain_quantum_similarity_total " + strconv.Itoa(snap["similarity"]),
			"# HELP rechain_quantum_health_total Health requests",
			"# TYPE rechain_quantum_health_total counter",
			"rechain_quantum_health_total " + strconv.Itoa(snap["health"]),
		}
		lines = append(lines, renderLatencyHistogram(metrics)...)
		w.Write([]byte(strings.Join(lines, "\n")))
	})

	// Add monitoring endpoint if monitoring is enabled
	if monitor != nil {
		mux.Handle("/monitoring/metrics", monitor.Handler())
	}

	addr := ":8085"
	log.Printf("quantum v%s listening on %s", schemaVersion, addr)
	if err := http.ListenAndServe(addr, logging.WithRequestID(mux)); err != nil {
		log.Fatal(err)
	}
}

// Original selection algorithm (kept for backward compatibility)
func selectCandidate(cands []Candidate, objective string) (string, float64, string) {
	best := cands[0]
	minCost, maxCost := minMax(cands, "cost")
	minLat, maxLat := minMax(cands, "latency")
	minQ, maxQ := minMax(cands, "quality")
	bestScore := scoreCandidate(best, objective, minCost, maxCost, minLat, maxLat, minQ, maxQ)
	for _, c := range cands[1:] {
		s := scoreCandidate(c, objective, minCost, maxCost, minLat, maxLat, minQ, maxQ)
		if s < bestScore {
			best = c
			bestScore = s
		}
	}
	rationale := "minimized " + objective
	if objective == "" {
		rationale = "minimized weighted score"
	}
	return best.ID, bestScore, rationale
}

func scoreCandidate(c Candidate, objective string, minCost float64, maxCost float64, minLat float64, maxLat float64, minQ float64, maxQ float64) float64 {
	switch strings.ToLower(objective) {
	case "cost":
		return c.CostUSD
	case "latency":
		return c.LatencyMs
	case "quality":
		return 1 - c.Quality
	default:
		wCost := envFloat("QUANTUM_WEIGHT_COST", 0.3)
		wLat := envFloat("QUANTUM_WEIGHT_LATENCY", 0.5)
		wQual := envFloat("QUANTUM_WEIGHT_QUALITY", 0.2)
		total := wCost + wLat + wQual
		if total <= 0 {
			total = 1
		}
		nCost := normalize(c.CostUSD, minCost, maxCost)
		nLat := normalize(c.LatencyMs, minLat, maxLat)
		nQual := normalize(c.Quality, minQ, maxQ)
		return (wCost*nCost + wLat*nLat + wQual*(1-nQual)) / total
	}
}

func minMax(cands []Candidate, metric string) (float64, float64) {
	min := 0.0
	max := 0.0
	for i, c := range cands {
		v := 0.0
		switch metric {
		case "cost":
			v = c.CostUSD
		case "latency":
			v = c.LatencyMs
		case "quality":
			v = c.Quality
		}
		if i == 0 || v < min {
			min = v
		}
		if i == 0 || v > max {
			max = v
		}
	}
	return min, max
}

func normalize(v float64, min float64, max float64) float64 {
	if max-min == 0 {
		return 0
	}
	return (v - min) / (max - min)
}

func envFloat(key string, fallback float64) float64 {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return fallback
	}
	return f
}

func renderLatencyHistogram(m *Metrics) []string {
	buckets := []int{100, 250, 500, 1000, 2000, 5000}
	counts := make([]int, len(buckets)+1)
	total := 0

	m.mu.Lock()
	samples := append([]int64{}, m.latencyMs...)
	m.mu.Unlock()

	for _, v := range samples {
		total++
		placed := false
		for i, b := range buckets {
			if int(v) <= b {
				counts[i]++
				placed = true
				break
			}
		}
		if !placed {
			counts[len(counts)-1]++
		}
	}

	lines := []string{
		"# HELP rechain_quantum_optimize_latency_ms Optimize latency histogram",
		"# TYPE rechain_quantum_optimize_latency_ms histogram",
	}
	running := 0
	for i, b := range buckets {
		running += counts[i]
		lines = append(lines, "rechain_quantum_optimize_latency_ms_bucket{le=\""+strconv.Itoa(b)+"\"} "+strconv.Itoa(running))
	}
	running += counts[len(counts)-1]
	lines = append(lines, "rechain_quantum_optimize_latency_ms_bucket{le=\"+Inf\"} "+strconv.Itoa(running))
	lines = append(lines, "rechain_quantum_optimize_latency_ms_count "+strconv.Itoa(total))
	return lines
}

func hashString(s string) uint32 {
	var h uint32 = 2166136261
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= 16777619
	}
	return h
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
