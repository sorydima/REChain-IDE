package replication

import (
	"context"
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

func TestNewReplicationManager(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultReplicationConfig()
	
	rm := NewReplicationManager(config, "node-1", logger, nil)
	
	if rm == nil {
		t.Fatal("Expected ReplicationManager to be created")
	}
	
	if rm.localID != "node-1" {
		t.Errorf("Expected localID to be 'node-1', got %s", rm.localID)
	}
	
	if rm.config.Mode != ModeAsync {
		t.Errorf("Expected default mode to be async, got %s", rm.config.Mode)
	}
}

func TestReplicationManager_AddReplica(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultReplicationConfig()
	
	rm := NewReplicationManager(config, "node-1", logger, nil)
	
	// Add a replica
	replica := &Replica{
		ID:       "node-2",
		URL:      "http://localhost:8081",
		Status:   StatusHealthy,
		IsLeader: false,
		Priority: 50,
	}
	
	err := rm.AddReplica(replica)
	if err != nil {
		t.Fatalf("Failed to add replica: %v", err)
	}
	
	replicas := rm.GetReplicas()
	if len(replicas) != 1 {
		t.Errorf("Expected 1 replica, got %d", len(replicas))
	}
	
	if replicas[0].ID != "node-2" {
		t.Errorf("Expected replica ID 'node-2', got %s", replicas[0].ID)
	}
	
	// Try to add duplicate replica
	err = rm.AddReplica(replica)
	if err == nil {
		t.Error("Expected error when adding duplicate replica")
	}
}

func TestReplicationManager_RemoveReplica(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultReplicationConfig()
	
	rm := NewReplicationManager(config, "node-1", logger, nil)
	
	// Add replicas
	replica1 := &Replica{ID: "node-2", URL: "http://localhost:8081", Status: StatusHealthy}
	replica2 := &Replica{ID: "node-3", URL: "http://localhost:8082", Status: StatusHealthy, IsLeader: true}
	
	rm.AddReplica(replica1)
	rm.AddReplica(replica2)
	
	// Remove replica
	err := rm.RemoveReplica("node-2")
	if err != nil {
		t.Fatalf("Failed to remove replica: %v", err)
	}
	
	replicas := rm.GetReplicas()
	if len(replicas) != 1 {
		t.Errorf("Expected 1 replica after removal, got %d", len(replicas))
	}
	
	if replicas[0].ID != "node-3" {
		t.Errorf("Expected remaining replica to be 'node-3', got %s", replicas[0].ID)
	}
	
	// Try to remove non-existent replica
	err = rm.RemoveReplica("node-99")
	if err == nil {
		t.Error("Expected error when removing non-existent replica")
	}
}

func TestReplicationManager_IsLeader(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultReplicationConfig()
	
	// Test 1: Single node should be leader
	rm1 := NewReplicationManager(config, "node-1", logger, nil)
	rm1.Start(context.Background())
	defer rm1.Stop()
	
	// Give it time to become leader
	time.Sleep(100 * time.Millisecond)
	
	if !rm1.IsLeader() {
		t.Error("Single node should be leader")
	}
	
	// Test 2: Node with lower priority should not be leader when higher priority exists
	rm2 := NewReplicationManager(config, "node-2", logger, nil)
	
	leaderReplica := &Replica{
		ID:       "node-1",
		URL:      "http://localhost:8080",
		Status:   StatusHealthy,
		IsLeader: true,
		Priority: 100,
	}
	
	rm2.AddReplica(leaderReplica)
	
	if rm2.IsLeader() {
		t.Error("Node with lower priority should not be leader")
	}
	
	leader := rm2.GetLeader()
	if leader == nil || leader.ID != "node-1" {
		t.Error("Expected leader to be 'node-1'")
	}
}

func TestReplicationManager_HasQuorum(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultReplicationConfig()
	config.QuorumSize = 3
	
	rm := NewReplicationManager(config, "node-1", logger, nil)
	
	// Start the manager to add local node to replicas
	ctx := context.Background()
	rm.Start(ctx)
	defer rm.Stop()
	
	// Give it time to add local node
	time.Sleep(50 * time.Millisecond)
	
	// Add replicas
	replica1 := &Replica{ID: "node-2", URL: "http://localhost:8081", Status: StatusHealthy}
	replica2 := &Replica{ID: "node-3", URL: "http://localhost:8082", Status: StatusHealthy}
	replica3 := &Replica{ID: "node-4", URL: "http://localhost:8083", Status: StatusUnhealthy}
	
	rm.AddReplica(replica1)
	rm.AddReplica(replica2)
	rm.AddReplica(replica3)
	
	// With 2 healthy replicas + self (3 total), should have quorum for quorum size 3
	if !rm.hasQuorum() {
		t.Error("Expected to have quorum with 3 healthy nodes (including self)")
	}
	
	// Mark one replica as unhealthy
	replica2.Status = StatusUnhealthy
	rm.AddReplica(replica2) // Re-add to update
	
	// Now only 2 healthy nodes (including self), should not have quorum for quorum size 3
	if rm.hasQuorum() {
		t.Error("Expected not to have quorum with only 2 healthy nodes")
	}
}

func TestDefaultReplicationConfig(t *testing.T) {
	config := DefaultReplicationConfig()
	
	if config.Mode != ModeAsync {
		t.Errorf("Expected default mode to be async, got %s", config.Mode)
	}
	
	if config.ConsistencyLevel != ConsistencyEventual {
		t.Errorf("Expected default consistency to be eventual, got %s", config.ConsistencyLevel)
	}
	
	if config.QuorumSize != 2 {
		t.Errorf("Expected default quorum size to be 2, got %d", config.QuorumSize)
	}
	
	if config.SyncTimeout != 5*time.Second {
		t.Errorf("Expected default sync timeout to be 5s, got %v", config.SyncTimeout)
	}
	
	if config.AutoFailover != true {
		t.Error("Expected default auto failover to be true")
	}
}

func TestReplicationManager_SetApplyFunc(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultReplicationConfig()
	
	rm := NewReplicationManager(config, "node-1", logger, nil)
	
	applyFunc := func(data []byte) error {
		return nil
	}
	
	rm.SetApplyFunc(applyFunc)
	
	// The applyFunc should be set but we can't easily test it without calling Write
	// which requires more setup. For now, just verify no panic.
	if rm.applyFunc == nil {
		t.Error("Expected applyFunc to be set")
	}
}

func TestReplicationManager_GetReplicas(t *testing.T) {
	logger := &MockLogger{}
	config := DefaultReplicationConfig()
	
	rm := NewReplicationManager(config, "node-1", logger, nil)
	
	// Initially should have no replicas (except self after Start)
	replicas := rm.GetReplicas()
	if len(replicas) != 0 {
		t.Errorf("Expected 0 replicas initially, got %d", len(replicas))
	}
	
	// Add replicas
	replica1 := &Replica{ID: "node-2", URL: "http://localhost:8081", Status: StatusHealthy}
	replica2 := &Replica{ID: "node-3", URL: "http://localhost:8082", Status: StatusHealthy}
	
	rm.AddReplica(replica1)
	rm.AddReplica(replica2)
	
	replicas = rm.GetReplicas()
	if len(replicas) != 2 {
		t.Errorf("Expected 2 replicas, got %d", len(replicas))
	}
	
	// Verify replica IDs
	replicaIDs := make(map[string]bool)
	for _, r := range replicas {
		replicaIDs[r.ID] = true
	}
	
	if !replicaIDs["node-2"] || !replicaIDs["node-3"] {
		t.Error("Expected replicas with IDs 'node-2' and 'node-3'")
	}
}