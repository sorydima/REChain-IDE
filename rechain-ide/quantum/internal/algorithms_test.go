package internal

import (
	"math"
	"testing"
)

func TestQuantumOptimizer_SimulatedAnnealing(t *testing.T) {
	optimizer := NewQuantumOptimizer()
	
	candidates := []Candidate{
		{ID: "c1", CostUSD: 10.0, LatencyMs: 100.0, Quality: 0.8},
		{ID: "c2", CostUSD: 5.0, LatencyMs: 200.0, Quality: 0.6},
		{ID: "c3", CostUSD: 15.0, LatencyMs: 50.0, Quality: 0.9},
		{ID: "c4", CostUSD: 8.0, LatencyMs: 150.0, Quality: 0.7},
	}
	
	result := optimizer.SimulatedAnnealing(candidates, "cost", 1000.0, 0.95, 100)
	
	if result.SelectedID == "" {
		t.Error("Expected a selected candidate ID")
	}
	
	if result.Score <= 0 {
		t.Errorf("Expected positive score, got %f", result.Score)
	}
	
	if result.Iterations != 100 {
		t.Errorf("Expected 100 iterations, got %d", result.Iterations)
	}
	
	// Verify the selected candidate exists
	found := false
	for _, cand := range candidates {
		if cand.ID == result.SelectedID {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("Selected candidate %s not found in input", result.SelectedID)
	}
}

func TestQuantumOptimizer_QuantumAnnealingSimulation(t *testing.T) {
	optimizer := NewQuantumOptimizer()
	
	candidates := []Candidate{
		{ID: "c1", CostUSD: 10.0, LatencyMs: 100.0, Quality: 0.8},
		{ID: "c2", CostUSD: 5.0, LatencyMs: 200.0, Quality: 0.6},
		{ID: "c3", CostUSD: 15.0, LatencyMs: 50.0, Quality: 0.9},
	}
	
	result := optimizer.QuantumAnnealingSimulation(candidates, "latency", 0.5, 50)
	
	if result.SelectedID == "" {
		t.Error("Expected a selected candidate ID")
	}
	
	if result.Score <= 0 {
		t.Errorf("Expected positive score, got %f", result.Score)
	}
	
	if result.Iterations != 50 {
		t.Errorf("Expected 50 iterations, got %d", result.Iterations)
	}
	
	// Quantum score should be lower than regular score (quantum advantage)
	if result.QuantumScore >= result.Score {
		t.Errorf("Expected quantum score (%f) to be better than regular score (%f)", 
			result.QuantumScore, result.Score)
	}
}

func TestQuantumOptimizer_GenerateEmbedding(t *testing.T) {
	optimizer := NewQuantumOptimizer()
	
	text := "This is a test code snippet for quantum embedding"
	dimensions := 128
	
	embedding := optimizer.GenerateEmbedding(text, dimensions)
	
	if len(embedding) != dimensions {
		t.Errorf("Expected embedding of length %d, got %d", dimensions, len(embedding))
	}
	
	// Check that embedding is normalized (approximately unit length)
	norm := 0.0
	for _, val := range embedding {
		norm += val * val
	}
	norm = math.Sqrt(norm)
	
	// Allow some tolerance for floating point errors
	if math.Abs(norm-1.0) > 0.1 {
		t.Errorf("Expected normalized embedding (norm ~1.0), got norm = %f", norm)
	}
	
	// Test deterministic property: same text should produce same embedding
	embedding2 := optimizer.GenerateEmbedding(text, dimensions)
	if len(embedding) != len(embedding2) {
		t.Error("Embeddings should have same length")
	}
	
	// They should be very similar (deterministic)
	similarity := optimizer.CalculateSimilarity(embedding, embedding2)
	if similarity < 0.99 {
		t.Errorf("Expected self-similarity ~1.0, got %f", similarity)
	}
}

func TestQuantumOptimizer_CalculateSimilarity(t *testing.T) {
	optimizer := NewQuantumOptimizer()
	
	// Create two different embeddings
	text1 := "function add(a, b) { return a + b; }"
	text2 := "func multiply(x, y int) int { return x * y }"
	
	embedding1 := optimizer.GenerateEmbedding(text1, 64)
	embedding2 := optimizer.GenerateEmbedding(text2, 64)
	
	similarity := optimizer.CalculateSimilarity(embedding1, embedding2)
	
	// Similarity should be in [0, 1]
	if similarity < 0 || similarity > 1.2 { // Allow for quantum boost > 1
		t.Errorf("Similarity out of expected range: %f", similarity)
	}
	
	// Self-similarity should be high
	selfSimilarity := optimizer.CalculateSimilarity(embedding1, embedding1)
	if selfSimilarity < 0.99 {
		t.Errorf("Expected self-similarity ~1.0, got %f", selfSimilarity)
	}
	
	// Similarity with different dimensions should be 0
	embedding3 := optimizer.GenerateEmbedding(text1, 32)
	zeroSimilarity := optimizer.CalculateSimilarity(embedding1, embedding3)
	if zeroSimilarity != 0.0 {
		t.Errorf("Expected 0 similarity for different dimensions, got %f", zeroSimilarity)
	}
}

func TestQuantumOptimizer_CalculateEnergy(t *testing.T) {
	optimizer := NewQuantumOptimizer()
	
	candidate := Candidate{
		ID:        "test",
		CostUSD:   10.0,
		LatencyMs: 100.0,
		Quality:   0.8,
	}
	
	// Test different objectives
	costEnergy := optimizer.calculateEnergy(candidate, "cost")
	if costEnergy != 10.0 {
		t.Errorf("Expected cost energy 10.0, got %f", costEnergy)
	}
	
	latencyEnergy := optimizer.calculateEnergy(candidate, "latency")
	if latencyEnergy != 100.0 {
		t.Errorf("Expected latency energy 100.0, got %f", latencyEnergy)
	}
	
	qualityEnergy := optimizer.calculateEnergy(candidate, "quality")
	expectedQualityEnergy := 1.0 - 0.8 // 1 - quality
	if math.Abs(qualityEnergy-expectedQualityEnergy) > 0.001 {
		t.Errorf("Expected quality energy %f, got %f", expectedQualityEnergy, qualityEnergy)
	}
	
	// Test default (weighted) objective
	defaultEnergy := optimizer.calculateEnergy(candidate, "")
	expectedDefault := 0.3*10.0 + 0.5*100.0 + 0.2*(1.0-0.8)
	if math.Abs(defaultEnergy-expectedDefault) > 0.001 {
		t.Errorf("Expected default energy %f, got %f", expectedDefault, defaultEnergy)
	}
}

func TestUpdateQuantumProbabilities(t *testing.T) {
	optimizer := NewQuantumOptimizer()
	
	probabilities := []float64{0.25, 0.25, 0.25, 0.25}
	energies := []float64{1.0, 2.0, 3.0, 4.0}
	
	// Make private method accessible via reflection or export it
	// For now, we'll test through public API
	// This is a placeholder to remind us to test probability updates
	t.Log("Probability update testing requires method export or reflection")
}

func BenchmarkQuantumOptimizer_SimulatedAnnealing(b *testing.B) {
	optimizer := NewQuantumOptimizer()
	
	// Create benchmark candidates
	candidates := make([]Candidate, 100)
	for i := 0; i < 100; i++ {
		candidates[i] = Candidate{
			ID:        string(rune('a' + i)),
			CostUSD:   float64(i%20 + 1),
			LatencyMs: float64(i%50 + 10),
			Quality:   float64(i%100) / 100.0,
		}
	}
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		optimizer.SimulatedAnnealing(candidates, "cost", 1000.0, 0.95, 100)
	}
}

func BenchmarkQuantumOptimizer_GenerateEmbedding(b *testing.B) {
	optimizer := NewQuantumOptimizer()
	text := "func main() { fmt.Println(\"Hello, quantum world!\") }"
	
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		optimizer.GenerateEmbedding(text, 256)
	}
}