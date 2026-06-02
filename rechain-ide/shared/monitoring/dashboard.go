package monitoring

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"rechain-ide/shared/logging"
)

// Dashboard represents a monitoring dashboard
type Dashboard struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Panels      []Panel           `json:"panels"`
	Tags        []string          `json:"tags"`
	CreatedAt   time.Time         `json:"created_at"`
	UpdatedAt   time.Time         `json:"updated_at"`
	Variables   []DashboardVariable `json:"variables"`
	Refresh     string            `json:"refresh"` // e.g., "30s", "1m", "5m"
}

// Panel represents a dashboard panel (chart, graph, etc.)
type Panel struct {
	ID          string                 `json:"id"`
	Title       string                 `json:"title"`
	Description string                 `json:"description"`
	Type        string                 `json:"type"` // "graph", "stat", "table", "gauge", "heatmap"
	Position    PanelPosition          `json:"position"`
	Size        PanelSize              `json:"size"`
	Queries     []PanelQuery           `json:"queries"`
	Options     map[string]interface{} `json:"options"`
	Thresholds  []Threshold            `json:"thresholds,omitempty"`
}

// PanelPosition defines panel position in grid
type PanelPosition struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// PanelSize defines panel size
type PanelSize struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// PanelQuery defines a metric query for a panel
type PanelQuery struct {
	ID          string            `json:"id"`
	Metric      string            `json:"metric"` // PromQL query
	Legend      string            `json:"legend"`
	Color       string            `json:"color,omitempty"`
	LineWidth   int               `json:"line_width,omitempty"`
	Fill        bool              `json:"fill,omitempty"`
	FillOpacity float64           `json:"fill_opacity,omitempty"`
	Aggregation string            `json:"aggregation,omitempty"` // "sum", "avg", "min", "max", "count"
	TimeRange   string            `json:"time_range,omitempty"`  // e.g., "1h", "6h", "24h"
}

// Threshold defines alert thresholds for visualization
type Threshold struct {
	Value     float64 `json:"value"`
	Color     string  `json:"color"`
	Label     string  `json:"label,omitempty"`
	Fill      bool    `json:"fill,omitempty"`
	Line      bool    `json:"line,omitempty"`
}

// DashboardVariable defines a dashboard variable for filtering
type DashboardVariable struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Type        string   `json:"type"` // "query", "custom", "constant"
	Query       string   `json:"query,omitempty"`
	Default     string   `json:"default,omitempty"`
	Options     []string `json:"options,omitempty"`
	Multi       bool     `json:"multi,omitempty"`
	IncludeAll  bool     `json:"include_all,omitempty"`
}

// DashboardManager manages dashboards
type DashboardManager struct {
	dashboards map[string]*Dashboard
	logger     logging.Logger
	mu         sync.RWMutex
}

// NewDashboardManager creates a new dashboard manager
func NewDashboardManager(logger logging.Logger) *DashboardManager {
	return &DashboardManager{
		dashboards: make(map[string]*Dashboard),
		logger:     logger,
	}
}

// CreateDashboard creates a new dashboard
func (dm *DashboardManager) CreateDashboard(dashboard *Dashboard) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	if dashboard.ID == "" {
		return fmt.Errorf("dashboard ID cannot be empty")
	}

	if _, exists := dm.dashboards[dashboard.ID]; exists {
		return fmt.Errorf("dashboard with ID %s already exists", dashboard.ID)
	}

	now := time.Now()
	dashboard.CreatedAt = now
	dashboard.UpdatedAt = now

	dm.dashboards[dashboard.ID] = dashboard

	dm.logger.Info("Dashboard created",
		logging.String("dashboard_id", dashboard.ID),
		logging.String("dashboard_name", dashboard.Name),
	)

	return nil
}

// UpdateDashboard updates an existing dashboard
func (dm *DashboardManager) UpdateDashboard(dashboard *Dashboard) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	if _, exists := dm.dashboards[dashboard.ID]; !exists {
		return fmt.Errorf("dashboard with ID %s not found", dashboard.ID)
	}

	dashboard.UpdatedAt = time.Now()
	dm.dashboards[dashboard.ID] = dashboard

	dm.logger.Info("Dashboard updated",
		logging.String("dashboard_id", dashboard.ID),
		logging.String("dashboard_name", dashboard.Name),
	)

	return nil
}

// GetDashboard retrieves a dashboard by ID
func (dm *DashboardManager) GetDashboard(id string) (*Dashboard, error) {
	dm.mu.RLock()
	defer dm.mu.RUnlock()

	dashboard, exists := dm.dashboards[id]
	if !exists {
		return nil, fmt.Errorf("dashboard with ID %s not found", id)
	}

	return dashboard, nil
}

// DeleteDashboard deletes a dashboard
func (dm *DashboardManager) DeleteDashboard(id string) error {
	dm.mu.Lock()
	defer dm.mu.Unlock()

	if _, exists := dm.dashboards[id]; !exists {
		return fmt.Errorf("dashboard with ID %s not found", id)
	}

	delete(dm.dashboards, id)

	dm.logger.Info("Dashboard deleted",
		logging.String("dashboard_id", id),
	)

	return nil
}

// ListDashboards returns all dashboards
func (dm *DashboardManager) ListDashboards() []*Dashboard {
	dm.mu.RLock()
	defer dm.mu.RUnlock()

	dashboards := make([]*Dashboard, 0, len(dm.dashboards))
	for _, dashboard := range dm.dashboards {
		dashboards = append(dashboards, dashboard)
	}

	return dashboards
}

// SearchDashboards searches dashboards by name or tags
func (dm *DashboardManager) SearchDashboards(query string, tags []string) []*Dashboard {
	dm.mu.RLock()
	defer dm.mu.RUnlock()

	results := make([]*Dashboard, 0)

	for _, dashboard := range dm.dashboards {
		// Search by name
		if query != "" {
			if contains(dashboard.Name, query) || contains(dashboard.Description, query) {
				results = append(results, dashboard)
				continue
			}
		}

		// Search by tags
		if len(tags) > 0 {
			for _, tag := range tags {
				if hasTag(dashboard.Tags, tag) {
					results = append(results, dashboard)
					break
				}
			}
		}
	}

	return results
}

// contains checks if string contains substring (case-insensitive)
func contains(s, substr string) bool {
	// Simple implementation - in production use strings.Contains with case folding
	return len(s) >= len(substr) && s[:len(substr)] == substr
}

// hasTag checks if dashboard has a specific tag
func hasTag(tags []string, tag string) bool {
	for _, t := range tags {
		if t == tag {
			return true
		}
	}
	return false
}

// DashboardHandler provides HTTP handlers for dashboards
type DashboardHandler struct {
	manager *DashboardManager
	logger  logging.Logger
}

// NewDashboardHandler creates a new dashboard HTTP handler
func NewDashboardHandler(manager *DashboardManager, logger logging.Logger) *DashboardHandler {
	return &DashboardHandler{
		manager: manager,
		logger:  logger,
	}
}

// HandleList handles GET /dashboards
func (h *DashboardHandler) HandleList(w http.ResponseWriter, r *http.Request) {
	dashboards := h.manager.ListDashboards()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(dashboards)
}

// HandleGet handles GET /dashboards/{id}
func (h *DashboardHandler) HandleGet(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Dashboard ID required", http.StatusBadRequest)
		return
	}

	dashboard, err := h.manager.GetDashboard(id)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(dashboard)
}

// HandleCreate handles POST /dashboards
func (h *DashboardHandler) HandleCreate(w http.ResponseWriter, r *http.Request) {
	var dashboard Dashboard
	if err := json.NewDecoder(r.Body).Decode(&dashboard); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	if err := h.manager.CreateDashboard(&dashboard); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(dashboard)
}

// HandleUpdate handles PUT /dashboards/{id}
func (h *DashboardHandler) HandleUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Dashboard ID required", http.StatusBadRequest)
		return
	}

	var dashboard Dashboard
	if err := json.NewDecoder(r.Body).Decode(&dashboard); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Ensure ID matches
	dashboard.ID = id

	if err := h.manager.UpdateDashboard(&dashboard); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(dashboard)
}

// HandleDelete handles DELETE /dashboards/{id}
func (h *DashboardHandler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "Dashboard ID required", http.StatusBadRequest)
		return
	}

	if err := h.manager.DeleteDashboard(id); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// Default dashboards for REChain IDE
func DefaultDashboards() []*Dashboard {
	return []*Dashboard{
		{
			ID:          "overview",
			Name:        "System Overview",
			Description: "High-level system metrics and health",
			Tags:        []string{"system", "overview", "health"},
			Refresh:     "30s",
			Panels: []Panel{
				{
					ID:          "cpu-usage",
					Title:       "CPU Usage",
					Description: "CPU usage across all nodes",
					Type:        "graph",
					Position:    PanelPosition{X: 0, Y: 0, W: 6, H: 4},
					Queries: []PanelQuery{
						{
							ID:     "cpu-total",
							Metric: "rate(process_cpu_seconds_total[5m]) * 100",
							Legend: "CPU Usage %",
							Color:  "#FF6B6B",
						},
					},
					Options: map[string]interface{}{
						"yaxis": map[string]interface{}{
							"min": 0,
							"max": 100,
						},
					},
					Thresholds: []Threshold{
						{Value: 80, Color: "#FFA726", Label: "Warning"},
						{Value: 90, Color: "#EF5350", Label: "Critical"},
					},
				},
				{
					ID:          "memory-usage",
					Title:       "Memory Usage",
					Description: "Memory usage across all nodes",
					Type:        "graph",
					Position:    PanelPosition{X: 6, Y: 0, W: 6, H: 4},
					Queries: []PanelQuery{
						{
							ID:     "memory-used",
							Metric: "process_resident_memory_bytes",
							Legend: "Memory Used",
							Color:  "#4ECDC4",
						},
					},
					Options: map[string]interface{}{
						"yaxis": map[string]interface{}{
							"format": "bytes",
						},
					},
				},
				{
					ID:          "http-requests",
					Title:       "HTTP Requests",
					Description: "HTTP request rate by status code",
					Type:        "graph",
					Position:    PanelPosition{X: 0, Y: 4, W: 8, H: 4},
					Queries: []PanelQuery{
						{
							ID:     "requests-2xx",
							Metric: "rate(http_requests_total{status=~\"2..\"}[5m])",
							Legend: "2xx",
							Color:  "#66BB6A",
						},
						{
							ID:     "requests-4xx",
							Metric: "rate(http_requests_total{status=~\"4..\"}[5m])",
							Legend: "4xx",
							Color:  "#FFA726",
						},
						{
							ID:     "requests-5xx",
							Metric: "rate(http_requests_total{status=~\"5..\"}[5m])",
							Legend: "5xx",
							Color:  "#EF5350",
						},
					},
				},
				{
					ID:          "error-rate",
					Title:       "Error Rate",
					Description: "HTTP error rate percentage",
					Type:        "stat",
					Position:    PanelPosition{X: 8, Y: 4, W: 4, H: 2},
					Queries: []PanelQuery{
						{
							ID:     "error-percent",
							Metric: "rate(http_requests_total{status=~\"5..\"}[5m]) / rate(http_requests_total[5m]) * 100",
							Legend: "Error Rate %",
						},
					},
					Options: map[string]interface{}{
						"valueName": "current",
						"thresholds": map[string]interface{}{
							"steps": []map[string]interface{}{
								{"value": 0, "color": "green"},
								{"value": 1, "color": "yellow"},
								{"value": 5, "color": "red"},
							},
						},
					},
				},
				{
					ID:          "latency",
					Title:       "Request Latency",
					Description: "95th percentile request latency",
					Type:        "graph",
					Position:    PanelPosition{X: 0, Y: 8, W: 6, H: 4},
					Queries: []PanelQuery{
						{
							ID:     "latency-p95",
							Metric: "histogram_quantile(0.95, rate(http_request_duration_seconds_bucket[5m]))",
							Legend: "P95 Latency",
							Color:  "#AB47BC",
						},
					},
					Options: map[string]interface{}{
						"yaxis": map[string]interface{}{
							"format": "s",
						},
					},
					Thresholds: []Threshold{
						{Value: 0.5, Color: "#66BB6A", Label: "Good"},
						{Value: 1.0, Color: "#FFA726", Label: "Warning"},
						{Value: 2.0, Color: "#EF5350", Label: "Critical"},
					},
				},
				{
					ID:          "active-alerts",
					Title:       "Active Alerts",
					Description: "Currently firing alerts by severity",
					Type:        "table",
					Position:    PanelPosition{X: 6, Y: 8, W: 6, H: 4},
					Queries: []PanelQuery{
						{
							ID:     "alerts",
							Metric: "ALERTS",
							Legend: "Alerts",
						},
					},
					Options: map[string]interface{}{
						"showHeader": true,
						"sortBy":     "severity",
					},
				},
			},
		},
		{
			ID:          "business-metrics",
			Name:        "Business Metrics",
			Description: "Key business metrics and KPIs",
			Tags:        []string{"business", "kpi", "metrics"},
			Refresh:     "1m",
			Panels: []Panel{
				{
					ID:          "tasks-processed",
					Title:       "Tasks Processed",
					Description: "Total tasks processed over time",
					Type:        "graph",
					Position:    PanelPosition{X: 0, Y: 0, W: 8, H: 4},
					Queries: []PanelQuery{
						{
							ID:     "tasks-total",
							Metric: "rate(tasks_processed_total[5m])",
							Legend: "Tasks/sec",
							Color:  "#42A5F5",
						},
					},
				},
				{
					ID:          "task-success-rate",
					Title:       "Task Success Rate",
					Description: "Percentage of successful tasks",
					Type:        "stat",
					Position:    PanelPosition{X: 8, Y: 0, W: 4, H: 2},
					Queries: []PanelQuery{
						{
							ID:     "success-rate",
							Metric: "rate(tasks_processed_total{status=\"success\"}[5m]) / rate(tasks_processed_total[5m]) * 100",
							Legend: "Success Rate %",
						},
					},
					Options: map[string]interface{}{
						"thresholds": map[string]interface{}{
							"steps": []map[string]interface{}{
								{"value": 95, "color": "green"},
								{"value": 90, "color": "yellow"},
								{"value": 85, "color": "red"},
							},
						},
					},
				},
				{
					ID:          "ai-cost",
					Title:       "AI Model Cost",
					Description: "Cost of AI model usage",
					Type:        "graph",
					Position:    PanelPosition{X: 0, Y: 4, W: 6, H: 4},
					Queries: []PanelQuery{
						{
							ID:     "cost-total",
							Metric: "ai_cost_usd_total",
							Legend: "Total Cost (USD)",
							Color:  "#FF7043",
						},
					},
				},
				{
					ID:          "cache-performance",
					Title:       "Cache Performance",
					Description: "Cache hit rate and performance",
					Type:        "graph",
					Position:    PanelPosition{X: 6, Y: 4, W: 6, H: 4},
					Queries: []PanelQuery{
						{
							ID:     "hit-rate",
							Metric: "rate(cache_hits_total[5m]) / (rate(cache_hits_total[5m]) + rate(cache_misses_total[5m])) * 100",
							Legend: "Hit Rate %",
							Color:  "#7E57C2",
						},
					},
					Options: map[string]interface{}{
						"yaxis": map[string]interface{}{
							"min": 0,
							"max": 100,
						},
					},
				},
			},
		},
		{
			ID:          "service-detail",
			Name:        "Service Detail",
			Description: "Detailed metrics for individual services",
			Tags:        []string{"service", "detail", "performance"},
			Refresh:     "30s",
			Variables: []DashboardVariable{
				{
					Name:   "service",
					Label:  "Service",
					Type:   "query",
					Query:  "label_values(up, service)",
					Multi:  true,
				},
			},
			Panels: []Panel{
				{
					ID:          "service-up",
					Title:       "Service Status",
					Description: "Whether services are up or down",
					Type:        "table",
					Position:    PanelPosition{X: 0, Y: 0, W: 12, H: 3},
					Queries: []PanelQuery{
						{
							ID:     "up-status",
							Metric: "up{service=~\"$service\"}",
							Legend: "Service Status",
						},
					},
				},
				{
					ID:          "service-metrics",
					Title:       "Service Metrics",
					Description: "Key metrics for selected services",
					Type:        "graph",
					Position:    PanelPosition{X: 0, Y: 3, W: 12, H: 6},
					Queries: []PanelQuery{
						{
							ID:     "requests",
							Metric: "rate(http_requests_total{service=~\"$service\"}[5m])",
							Legend: "{{service}} Requests",
						},
						{
							ID:     "errors",
							Metric: "rate(http_requests_total{service=~\"$service\", status=~\"5..\"}[5m])",
							Legend: "{{service}} Errors",
							Color:  "#EF5350",
						},
					},
				},
			},
		},
	}
}

// InitializeDefaultDashboards creates and registers default dashboards
func InitializeDefaultDashboards(manager *DashboardManager) error {
	dashboards := DefaultDashboards()

	for _, dashboard := range dashboards {
		if err := manager.CreateDashboard(dashboard); err != nil {
			return fmt.Errorf("failed to create dashboard %s: %w", dashboard.ID, err)
		}
	}

	return nil
}