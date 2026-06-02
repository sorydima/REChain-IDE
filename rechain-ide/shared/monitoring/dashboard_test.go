package monitoring

import (
	"testing"
	"time"

	"rechain-ide/shared/logging"
)

func TestDashboardManager_CreateDashboard(t *testing.T) {
	logger := logging.New()
	dm := NewDashboardManager(logger)

	dashboard := &Dashboard{
		ID:          "test-dashboard",
		Name:        "Test Dashboard",
		Description: "Test dashboard description",
		Tags:        []string{"test", "monitoring"},
		Refresh:     "30s",
	}

	// Test creating dashboard
	err := dm.CreateDashboard(dashboard)
	if err != nil {
		t.Fatalf("Failed to create dashboard: %v", err)
	}

	// Test creating duplicate dashboard
	err = dm.CreateDashboard(dashboard)
	if err == nil {
		t.Error("Expected error when creating duplicate dashboard")
	}

	// Test creating dashboard with empty ID
	emptyIDDashboard := &Dashboard{
		ID:   "",
		Name: "Empty ID Dashboard",
	}
	err = dm.CreateDashboard(emptyIDDashboard)
	if err == nil {
		t.Error("Expected error when creating dashboard with empty ID")
	}
}

func TestDashboardManager_GetDashboard(t *testing.T) {
	logger := logging.New()
	dm := NewDashboardManager(logger)

	dashboard := &Dashboard{
		ID:          "get-test",
		Name:        "Get Test Dashboard",
		Description: "Dashboard for get testing",
		Tags:        []string{"test"},
	}

	err := dm.CreateDashboard(dashboard)
	if err != nil {
		t.Fatalf("Failed to create dashboard: %v", err)
	}

	// Test getting existing dashboard
	retrieved, err := dm.GetDashboard("get-test")
	if err != nil {
		t.Fatalf("Failed to get dashboard: %v", err)
	}

	if retrieved.Name != dashboard.Name {
		t.Errorf("Expected dashboard name %s, got %s", dashboard.Name, retrieved.Name)
	}

	if retrieved.Description != dashboard.Description {
		t.Errorf("Expected dashboard description %s, got %s", dashboard.Description, retrieved.Description)
	}

	// Test getting non-existent dashboard
	_, err = dm.GetDashboard("non-existent")
	if err == nil {
		t.Error("Expected error when getting non-existent dashboard")
	}
}

func TestDashboardManager_UpdateDashboard(t *testing.T) {
	logger := logging.New()
	dm := NewDashboardManager(logger)

	dashboard := &Dashboard{
		ID:          "update-test",
		Name:        "Original Name",
		Description: "Original description",
		Tags:        []string{"original"},
	}

	err := dm.CreateDashboard(dashboard)
	if err != nil {
		t.Fatalf("Failed to create dashboard: %v", err)
	}

	// Update dashboard
	updatedDashboard := &Dashboard{
		ID:          "update-test",
		Name:        "Updated Name",
		Description: "Updated description",
		Tags:        []string{"updated", "test"},
		Refresh:     "1m",
	}

	err = dm.UpdateDashboard(updatedDashboard)
	if err != nil {
		t.Fatalf("Failed to update dashboard: %v", err)
	}

	// Verify update
	retrieved, err := dm.GetDashboard("update-test")
	if err != nil {
		t.Fatalf("Failed to get updated dashboard: %v", err)
	}

	if retrieved.Name != "Updated Name" {
		t.Errorf("Expected updated name 'Updated Name', got %s", retrieved.Name)
	}

	if retrieved.Description != "Updated description" {
		t.Errorf("Expected updated description 'Updated description', got %s", retrieved.Description)
	}

	if len(retrieved.Tags) != 2 {
		t.Errorf("Expected 2 tags, got %d", len(retrieved.Tags))
	}

	// Test updating non-existent dashboard
	nonExistent := &Dashboard{
		ID:   "does-not-exist",
		Name: "Non Existent",
	}
	err = dm.UpdateDashboard(nonExistent)
	if err == nil {
		t.Error("Expected error when updating non-existent dashboard")
	}
}

func TestDashboardManager_DeleteDashboard(t *testing.T) {
	logger := logging.New()
	dm := NewDashboardManager(logger)

	dashboard := &Dashboard{
		ID:   "delete-test",
		Name: "Delete Test Dashboard",
	}

	err := dm.CreateDashboard(dashboard)
	if err != nil {
		t.Fatalf("Failed to create dashboard: %v", err)
	}

	// Verify dashboard exists
	_, err = dm.GetDashboard("delete-test")
	if err != nil {
		t.Fatalf("Dashboard should exist before deletion: %v", err)
	}

	// Delete dashboard
	err = dm.DeleteDashboard("delete-test")
	if err != nil {
		t.Fatalf("Failed to delete dashboard: %v", err)
	}

	// Verify dashboard no longer exists
	_, err = dm.GetDashboard("delete-test")
	if err == nil {
		t.Error("Dashboard should not exist after deletion")
	}

	// Test deleting non-existent dashboard
	err = dm.DeleteDashboard("non-existent")
	if err == nil {
		t.Error("Expected error when deleting non-existent dashboard")
	}
}

func TestDashboardManager_ListDashboards(t *testing.T) {
	logger := logging.New()
	dm := NewDashboardManager(logger)

	// Create multiple dashboards
	dashboards := []*Dashboard{
		{
			ID:   "dashboard-1",
			Name: "Dashboard 1",
		},
		{
			ID:   "dashboard-2",
			Name: "Dashboard 2",
		},
		{
			ID:   "dashboard-3",
			Name: "Dashboard 3",
		},
	}

	for _, dashboard := range dashboards {
		err := dm.CreateDashboard(dashboard)
		if err != nil {
			t.Fatalf("Failed to create dashboard %s: %v", dashboard.ID, err)
		}
	}

	// List dashboards
	list := dm.ListDashboards()
	
	if len(list) != len(dashboards) {
		t.Errorf("Expected %d dashboards, got %d", len(dashboards), len(list))
	}

	// Verify all dashboards are in the list
	dashboardIDs := make(map[string]bool)
	for _, dashboard := range list {
		dashboardIDs[dashboard.ID] = true
	}

	for _, dashboard := range dashboards {
		if !dashboardIDs[dashboard.ID] {
			t.Errorf("Dashboard %s not found in list", dashboard.ID)
		}
	}
}

func TestDashboardManager_SearchDashboards(t *testing.T) {
	logger := logging.New()
	dm := NewDashboardManager(logger)

	// Create dashboards with different names and tags
	dashboards := []*Dashboard{
		{
			ID:   "search-1",
			Name: "Production Dashboard",
			Description: "Production environment metrics",
			Tags: []string{"production", "environment"},
		},
		{
			ID:   "search-2",
			Name: "Development Metrics",
			Description: "Development environment dashboard",
			Tags: []string{"development", "environment"},
		},
		{
			ID:   "search-3",
			Name: "Performance Overview",
			Description: "System performance metrics",
			Tags: []string{"performance", "system"},
		},
	}

	for _, dashboard := range dashboards {
		err := dm.CreateDashboard(dashboard)
		if err != nil {
			t.Fatalf("Failed to create dashboard %s: %v", dashboard.ID, err)
		}
	}

	// Search by name
	results := dm.SearchDashboards("Production", nil)
	if len(results) != 1 {
		t.Errorf("Expected 1 result for 'Production' search, got %d", len(results))
	}
	if len(results) > 0 && results[0].ID != "search-1" {
		t.Errorf("Expected dashboard search-1, got %s", results[0].ID)
	}

	// Search by description
	results = dm.SearchDashboards("environment", nil)
	if len(results) != 2 {
		t.Errorf("Expected 2 results for 'environment' search, got %d", len(results))
	}

	// Search by tags
	results = dm.SearchDashboards("", []string{"system"})
	if len(results) != 1 {
		t.Errorf("Expected 1 result for 'system' tag, got %d", len(results))
	}
	if len(results) > 0 && results[0].ID != "search-3" {
		t.Errorf("Expected dashboard search-3, got %s", results[0].ID)
	}

	// Search by multiple tags
	results = dm.SearchDashboards("", []string{"environment"})
	if len(results) != 2 {
		t.Errorf("Expected 2 results for 'environment' tag, got %d", len(results))
	}

	// Search by name and tags
	results = dm.SearchDashboards("Metrics", []string{"development"})
	if len(results) != 1 {
		t.Errorf("Expected 1 result for 'Metrics' name and 'development' tag, got %d", len(results))
	}
	if len(results) > 0 && results[0].ID != "search-2" {
		t.Errorf("Expected dashboard search-2, got %s", results[0].ID)
	}
}

func TestDefaultDashboards(t *testing.T) {
	dashboards := DefaultDashboards()
	
	if len(dashboards) == 0 {
		t.Fatal("Default dashboards should not be empty")
	}

	// Verify each dashboard has required fields
	for _, dashboard := range dashboards {
		if dashboard.ID == "" {
			t.Errorf("Dashboard missing ID: %v", dashboard)
		}
		if dashboard.Name == "" {
			t.Errorf("Dashboard %s missing name", dashboard.ID)
		}
		
		// Verify panels if present
		for _, panel := range dashboard.Panels {
			if panel.ID == "" {
				t.Errorf("Panel missing ID in dashboard %s", dashboard.ID)
			}
			if panel.Title == "" {
				t.Errorf("Panel missing title in dashboard %s", dashboard.ID)
			}
			if panel.Type == "" {
				t.Errorf("Panel missing type in dashboard %s", dashboard.ID)
			}
		}
	}

	// Verify specific dashboards exist
	dashboardIDs := make(map[string]bool)
	for _, dashboard := range dashboards {
		dashboardIDs[dashboard.ID] = true
	}

	expectedDashboards := []string{"overview", "business-metrics", "service-detail"}
	for _, expectedID := range expectedDashboards {
		if !dashboardIDs[expectedID] {
			t.Errorf("Expected dashboard %s not found in default dashboards", expectedID)
		}
	}
}

func TestDashboardTimestamps(t *testing.T) {
	logger := logging.New()
	dm := NewDashboardManager(logger)

	beforeCreate := time.Now()
	dashboard := &Dashboard{
		ID:   "timestamp-test",
		Name: "Timestamp Test",
	}

	err := dm.CreateDashboard(dashboard)
	if err != nil {
		t.Fatalf("Failed to create dashboard: %v", err)
	}

	// Get dashboard and check timestamps
	retrieved, err := dm.GetDashboard("timestamp-test")
	if err != nil {
		t.Fatalf("Failed to get dashboard: %v", err)
	}

	// CreatedAt should be set and recent
	if retrieved.CreatedAt.IsZero() {
		t.Error("CreatedAt should not be zero")
	}
	if retrieved.CreatedAt.Before(beforeCreate) {
		t.Error("CreatedAt should be after beforeCreate time")
	}

	// UpdatedAt should equal CreatedAt initially
	if !retrieved.UpdatedAt.Equal(retrieved.CreatedAt) {
		t.Error("UpdatedAt should equal CreatedAt initially")
	}

	// Update dashboard
	time.Sleep(10 * time.Millisecond) // Ensure time difference
	beforeUpdate := time.Now()
	
	updatedDashboard := &Dashboard{
		ID:   "timestamp-test",
		Name: "Updated Timestamp Test",
	}

	err = dm.UpdateDashboard(updatedDashboard)
	if err != nil {
		t.Fatalf("Failed to update dashboard: %v", err)
	}

	// Get updated dashboard
	retrieved, err = dm.GetDashboard("timestamp-test")
	if err != nil {
		t.Fatalf("Failed to get updated dashboard: %v", err)
	}

	// CreatedAt should remain unchanged
	if !retrieved.CreatedAt.Equal(dashboard.CreatedAt) {
		t.Error("CreatedAt should not change on update")
	}

	// UpdatedAt should be updated
	if retrieved.UpdatedAt.Before(beforeUpdate) {
		t.Error("UpdatedAt should be updated to current time")
	}
	if retrieved.UpdatedAt.Equal(retrieved.CreatedAt) {
		t.Error("UpdatedAt should be different from CreatedAt after update")
	}
}

func TestInitializeDefaultDashboards(t *testing.T) {
	logger := logging.New()
	dm := NewDashboardManager(logger)

	// Initialize default dashboards
	err := InitializeDefaultDashboards(dm)
	if err != nil {
		t.Fatalf("Failed to initialize default dashboards: %v", err)
	}

	// Verify dashboards were created
	dashboards := dm.ListDashboards()
	if len(dashboards) == 0 {
		t.Fatal("Default dashboards should have been created")
	}

	// Try to initialize again (should fail on duplicate IDs)
	err = InitializeDefaultDashboards(dm)
	if err == nil {
		t.Error("Expected error when initializing default dashboards twice")
	}
}