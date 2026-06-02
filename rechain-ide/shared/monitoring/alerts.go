package monitoring

import (
	"context"
	"fmt"
	"sync"
	"time"

	"rechain-ide/shared/logging"
)

// AlertSeverity represents the severity level of an alert
type AlertSeverity string

const (
	SeverityInfo    AlertSeverity = "info"
	SeverityWarning AlertSeverity = "warning"
	SeverityError   AlertSeverity = "error"
	SeverityCritical AlertSeverity = "critical"
)

// AlertStatus represents the current status of an alert
type AlertStatus string

const (
	AlertStatusFiring   AlertStatus = "firing"
	AlertStatusResolved AlertStatus = "resolved"
	AlertStatusSilenced AlertStatus = "silenced"
)

// Alert represents a monitoring alert
type Alert struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Severity    AlertSeverity `json:"severity"`
	Status      AlertStatus   `json:"status"`
	
	// Metrics
	MetricName  string        `json:"metric_name"`
	MetricValue float64       `json:"metric_value"`
	Threshold   float64       `json:"threshold"`
	Operator    string        `json:"operator"` // ">", "<", ">=", "<=", "==", "!="
	
	// Timing
	FiredAt     time.Time     `json:"fired_at"`
	ResolvedAt  *time.Time    `json:"resolved_at,omitempty"`
	LastChecked time.Time     `json:"last_checked"`
	
	// Labels for grouping and routing
	Labels      map[string]string `json:"labels"`
	
	// Annotations for human-readable information
	Annotations map[string]string `json:"annotations"`
}

// AlertRule defines a rule for triggering alerts
type AlertRule struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Severity    AlertSeverity `json:"severity"`
	
	// Metric query
	MetricQuery string        `json:"metric_query"` // PromQL query
	Duration    time.Duration `json:"duration"`     // How long the condition must be true
	
	// Threshold
	Threshold   float64       `json:"threshold"`
	Operator    string        `json:"operator"`
	
	// Labels and annotations
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	
	// Notification channels
	Channels    []string      `json:"channels"` // "email", "slack", "webhook", "pagerduty"
	
	// Cooldown period to prevent alert flapping
	Cooldown    time.Duration `json:"cooldown"`
	
	// Enabled flag
	Enabled     bool          `json:"enabled"`
}

// Notification represents a notification sent for an alert
type Notification struct {
	ID        string                 `json:"id"`
	AlertID   string                 `json:"alert_id"`
	Channel   string                 `json:"channel"`
	Message   string                 `json:"message"`
	Data      map[string]interface{} `json:"data"`
	SentAt    time.Time              `json:"sent_at"`
	Status    string                 `json:"status"` // "sent", "failed", "pending"
	Error     string                 `json:"error,omitempty"`
}

// Notifier interface for sending notifications
type Notifier interface {
	Send(ctx context.Context, alert *Alert) error
	Name() string
}

// AlertManager manages alerts and notifications
type AlertManager struct {
	rules      map[string]*AlertRule
	alerts     map[string]*Alert
	notifiers  map[string]Notifier
	logger     logging.Logger
	mu         sync.RWMutex
	
	// Configuration
	checkInterval time.Duration
	alertHistory  []*Alert
	maxHistory    int
}

// NewAlertManager creates a new alert manager
func NewAlertManager(logger logging.Logger) *AlertManager {
	return &AlertManager{
		rules:      make(map[string]*AlertRule),
		alerts:     make(map[string]*Alert),
		notifiers:  make(map[string]Notifier),
		logger:     logger,
		checkInterval: 30 * time.Second,
		alertHistory:  make([]*Alert, 0),
		maxHistory:    1000,
	}
}

// AddRule adds an alert rule
func (am *AlertManager) AddRule(rule *AlertRule) error {
	am.mu.Lock()
	defer am.mu.Unlock()
	
	if rule.ID == "" {
		return fmt.Errorf("rule ID cannot be empty")
	}
	
	if _, exists := am.rules[rule.ID]; exists {
		return fmt.Errorf("rule with ID %s already exists", rule.ID)
	}
	
	am.rules[rule.ID] = rule
	am.logger.Info("Alert rule added",
		logging.String("rule_id", rule.ID),
		logging.String("rule_name", rule.Name),
		logging.String("severity", string(rule.Severity)),
	)
	
	return nil
}

// RemoveRule removes an alert rule
func (am *AlertManager) RemoveRule(ruleID string) error {
	am.mu.Lock()
	defer am.mu.Unlock()
	
	if _, exists := am.rules[ruleID]; !exists {
		return fmt.Errorf("rule with ID %s not found", ruleID)
	}
	
	delete(am.rules, ruleID)
	am.logger.Info("Alert rule removed",
		logging.String("rule_id", ruleID),
	)
	
	return nil
}

// RegisterNotifier registers a notification channel
func (am *AlertManager) RegisterNotifier(notifier Notifier) error {
	am.mu.Lock()
	defer am.mu.Unlock()
	
	name := notifier.Name()
	if _, exists := am.notifiers[name]; exists {
		return fmt.Errorf("notifier %s already registered", name)
	}
	
	am.notifiers[name] = notifier
	am.logger.Info("Notifier registered",
		logging.String("notifier", name),
	)
	
	return nil
}

// CheckRule evaluates a rule against current metrics
func (am *AlertManager) CheckRule(ctx context.Context, rule *AlertRule) (bool, float64, error) {
	// In a real implementation, this would query Prometheus or another metrics backend
	// For now, we'll simulate metric evaluation
	
	// Simulate metric value based on rule ID (for demonstration)
	// In production, replace with actual metric query
	metricValue := am.simulateMetricValue(rule.MetricQuery)
	
	// Check condition
	conditionMet := false
	switch rule.Operator {
	case ">":
		conditionMet = metricValue > rule.Threshold
	case ">=":
		conditionMet = metricValue >= rule.Threshold
	case "<":
		conditionMet = metricValue < rule.Threshold
	case "<=":
		conditionMet = metricValue <= rule.Threshold
	case "==":
		conditionMet = metricValue == rule.Threshold
	case "!=":
		conditionMet = metricValue != rule.Threshold
	default:
		return false, metricValue, fmt.Errorf("unknown operator: %s", rule.Operator)
	}
	
	return conditionMet, metricValue, nil
}

// simulateMetricValue simulates metric values for demonstration
func (am *AlertManager) simulateMetricValue(query string) float64 {
	// Simple simulation based on query pattern
	// In production, this would query Prometheus
	now := time.Now().Unix()
	
	// Simulate different metric patterns
	switch query {
	case "http_requests_total{status=\"500\"}":
		// Simulate error rate spikes
		if now%300 < 30 { // Every 5 minutes, spike for 30 seconds
			return 100.0 + float64(now%100)
		}
		return 5.0 + float64(now%10)
		
	case "http_request_duration_seconds{quantile=\"0.95\"}":
		// Simulate latency spikes
		if now%600 < 60 { // Every 10 minutes, spike for 1 minute
			return 2.5 + float64(now%50)/100.0
		}
		return 0.5 + float64(now%20)/100.0
		
	case "memory_usage_bytes":
		// Simulate memory usage
		return 500*1024*1024 + float64(now%100)*1024*1024 // ~500-600MB
		
	case "cpu_usage_percent":
		// Simulate CPU usage
		if now%400 < 40 { // Periodic spikes
			return 85.0 + float64(now%15)
		}
		return 30.0 + float64(now%30)
		
	case "task_queue_size":
		// Simulate queue size
		return float64(now % 100)
		
	default:
		// Default simulation
		return 50.0 + float64(now%50)
	}
}

// Run starts the alert manager
func (am *AlertManager) Run(ctx context.Context) {
	am.logger.Info("Alert manager started")
	
	ticker := time.NewTicker(am.checkInterval)
	defer ticker.Stop()
	
	for {
		select {
		case <-ctx.Done():
			am.logger.Info("Alert manager stopped")
			return
		case <-ticker.C:
			am.checkAllRules(ctx)
		}
	}
}

// checkAllRules checks all enabled rules
func (am *AlertManager) checkAllRules(ctx context.Context) {
	am.mu.RLock()
	rules := make([]*AlertRule, 0, len(am.rules))
	for _, rule := range am.rules {
		if rule.Enabled {
			rules = append(rules, rule)
		}
	}
	am.mu.RUnlock()
	
	for _, rule := range rules {
		am.checkRule(ctx, rule)
	}
}

// checkRule checks a single rule and triggers alerts if needed
func (am *AlertManager) checkRule(ctx context.Context, rule *AlertRule) {
	conditionMet, metricValue, err := am.CheckRule(ctx, rule)
	if err != nil {
		am.logger.Error("Failed to check rule",
			logging.String("rule_id", rule.ID),
			logging.ErrorField(err),
		)
		return
	}
	
	alertID := fmt.Sprintf("%s-%d", rule.ID, time.Now().Unix())
	
	am.mu.Lock()
	defer am.mu.Unlock()
	
	// Check if alert already exists and is firing
	existingAlert, exists := am.alerts[rule.ID]
	
	if conditionMet {
		// Condition is met - fire or update alert
		if !exists || existingAlert.Status != AlertStatusFiring {
			// New alert or alert was resolved
			alert := &Alert{
				ID:          alertID,
				Name:        rule.Name,
				Description: rule.Description,
				Severity:    rule.Severity,
				Status:      AlertStatusFiring,
				MetricName:  rule.MetricQuery,
				MetricValue: metricValue,
				Threshold:   rule.Threshold,
				Operator:    rule.Operator,
				FiredAt:     time.Now(),
				LastChecked: time.Now(),
				Labels:      rule.Labels,
				Annotations: rule.Annotations,
			}
			
			am.alerts[rule.ID] = alert
			am.addToHistory(alert)
			
			am.logger.Warn("Alert fired",
				logging.String("alert_id", alert.ID),
				logging.String("rule_id", rule.ID),
				logging.String("severity", string(rule.Severity)),
				logging.Float64("metric_value", metricValue),
				logging.Float64("threshold", rule.Threshold),
			)
			
			// Send notifications
			go am.sendNotifications(ctx, alert, rule.Channels)
		} else {
			// Update existing firing alert
			existingAlert.MetricValue = metricValue
			existingAlert.LastChecked = time.Now()
		}
	} else {
		// Condition not met - resolve alert if it was firing
		if exists && existingAlert.Status == AlertStatusFiring {
			now := time.Now()
			existingAlert.Status = AlertStatusResolved
			existingAlert.ResolvedAt = &now
			existingAlert.LastChecked = now
			
			am.logger.Info("Alert resolved",
				logging.String("alert_id", existingAlert.ID),
				logging.String("rule_id", rule.ID),
			)
			
			// Send resolution notifications
			go am.sendNotifications(ctx, existingAlert, rule.Channels)
		}
	}
}

// sendNotifications sends notifications for an alert
func (am *AlertManager) sendNotifications(ctx context.Context, alert *Alert, channels []string) {
	for _, channelName := range channels {
		notifier, exists := am.notifiers[channelName]
		if !exists {
			am.logger.Warn("Notifier not found",
				logging.String("channel", channelName),
				logging.String("alert_id", alert.ID),
			)
			continue
		}
		
		go func(n Notifier, a *Alert) {
			if err := n.Send(ctx, a); err != nil {
				am.logger.Error("Failed to send notification",
					logging.String("notifier", n.Name()),
					logging.String("alert_id", a.ID),
					logging.ErrorField(err),
				)
			}
		}(notifier, alert)
	}
}

// addToHistory adds an alert to history
func (am *AlertManager) addToHistory(alert *Alert) {
	am.alertHistory = append(am.alertHistory, alert)
	
	// Trim history if too large
	if len(am.alertHistory) > am.maxHistory {
		am.alertHistory = am.alertHistory[len(am.alertHistory)-am.maxHistory:]
	}
}

// GetAlerts returns all current alerts
func (am *AlertManager) GetAlerts() []*Alert {
	am.mu.RLock()
	defer am.mu.RUnlock()
	
	alerts := make([]*Alert, 0, len(am.alerts))
	for _, alert := range am.alerts {
		alerts = append(alerts, alert)
	}
	
	return alerts
}

// GetAlertHistory returns alert history
func (am *AlertManager) GetAlertHistory(limit int) []*Alert {
	am.mu.RLock()
	defer am.mu.RUnlock()
	
	if limit <= 0 || limit > len(am.alertHistory) {
		limit = len(am.alertHistory)
	}
	
	history := make([]*Alert, limit)
	copy(history, am.alertHistory[len(am.alertHistory)-limit:])
	
	return history
}

// GetRules returns all alert rules
func (am *AlertManager) GetRules() []*AlertRule {
	am.mu.RLock()
	defer am.mu.RUnlock()
	
	rules := make([]*AlertRule, 0, len(am.rules))
	for _, rule := range am.rules {
		rules = append(rules, rule)
	}
	
	return rules
}

// SetCheckInterval sets the check interval
func (am *AlertManager) SetCheckInterval(interval time.Duration) {
	am.mu.Lock()
	defer am.mu.Unlock()
	
	am.checkInterval = interval
	am.logger.Info("Check interval updated",
		logging.Duration("interval", interval),
	)
}

// Default alert rules for REChain IDE
func DefaultAlertRules() []*AlertRule {
	return []*AlertRule{
		{
			ID:          "high-error-rate",
			Name:        "High HTTP Error Rate",
			Description: "HTTP error rate is above 5%",
			Severity:    SeverityWarning,
			MetricQuery: "rate(http_requests_total{status=~\"5..\"}[5m]) / rate(http_requests_total[5m]) * 100",
			Duration:    5 * time.Minute,
			Threshold:   5.0,
			Operator:    ">",
			Labels: map[string]string{
				"service": "rechain-ide",
				"type":    "http",
			},
			Annotations: map[string]string{
				"summary": "High error rate detected",
				"runbook": "https://docs.rechain-ide.com/runbooks/high-error-rate",
			},
			Channels: []string{"slack", "email"},
			Cooldown: 5 * time.Minute,
			Enabled:  true,
		},
		{
			ID:          "high-latency",
			Name:        "High Request Latency",
			Description: "95th percentile request latency is above 1 second",
			Severity:    SeverityWarning,
			MetricQuery: "http_request_duration_seconds{quantile=\"0.95\"}",
			Duration:    2 * time.Minute,
			Threshold:   1.0,
			Operator:    ">",
			Labels: map[string]string{
				"service": "rechain-ide",
				"type":    "performance",
			},
			Annotations: map[string]string{
				"summary": "High latency detected",
				"runbook": "https://docs.rechain-ide.com/runbooks/high-latency",
			},
			Channels: []string{"slack"},
			Cooldown: 2 * time.Minute,
			Enabled:  true,
		},
		{
			ID:          "high-memory-usage",
			Name:        "High Memory Usage",
			Description: "Memory usage is above 80%",
			Severity:    SeverityError,
			MetricQuery: "memory_usage_bytes / memory_total_bytes * 100",
			Duration:    5 * time.Minute,
			Threshold:   80.0,
			Operator:    ">",
			Labels: map[string]string{
				"service": "rechain-ide",
				"type":    "system",
			},
			Annotations: map[string]string{
				"summary": "High memory usage detected",
				"runbook": "https://docs.rechain-ide.com/runbooks/high-memory",
			},
			Channels: []string{"slack", "pagerduty"},
			Cooldown: 10 * time.Minute,
			Enabled:  true,
		},
		{
			ID:          "high-cpu-usage",
			Name:        "High CPU Usage",
			Description: "CPU usage is above 90%",
			Severity:    SeverityError,
			MetricQuery: "cpu_usage_percent",
			Duration:    2 * time.Minute,
			Threshold:   90.0,
			Operator:    ">",
			Labels: map[string]string{
				"service": "rechain-ide",
				"type":    "system",
			},
			Annotations: map[string]string{
				"summary": "High CPU usage detected",
				"runbook": "https://docs.rechain-ide.com/runbooks/high-cpu",
			},
			Channels: []string{"slack", "pagerduty"},
			Cooldown: 5 * time.Minute,
			Enabled:  true,
		},
		{
			ID:          "service-down",
			Name:        "Service Down",
			Description: "Service is not responding to health checks",
			Severity:    SeverityCritical,
			MetricQuery: "up{service=\"rechain-ide\"}",
			Duration:    1 * time.Minute,
			Threshold:   1.0,
			Operator:    "<",
			Labels: map[string]string{
				"service": "rechain-ide",
				"type":    "availability",
			},
			Annotations: map[string]string{
				"summary": "Service is down",
				"runbook": "https://docs.rechain-ide.com/runbooks/service-down",
			},
			Channels: []string{"slack", "pagerduty", "email"},
			Cooldown: 1 * time.Minute,
			Enabled:  true,
		},
		{
			ID:          "high-task-queue",
			Name:        "High Task Queue Size",
			Description: "Task queue size is above 100",
			Severity:    SeverityWarning,
			MetricQuery: "task_queue_size",
			Duration:    5 * time.Minute,
			Threshold:   100.0,
			Operator:    ">",
			Labels: map[string]string{
				"service": "rechain-ide",
				"type":    "queue",
			},
			Annotations: map[string]string{
				"summary": "High task queue size detected",
				"runbook": "https://docs.rechain-ide.com/runbooks/high-queue",
			},
			Channels: []string{"slack"},
			Cooldown: 5 * time.Minute,
			Enabled:  true,
		},
	}
}

// ConsoleNotifier is a simple notifier that logs to console
type ConsoleNotifier struct{}

func (cn *ConsoleNotifier) Send(ctx context.Context, alert *Alert) error {
	fmt.Printf("[%s] ALERT: %s - %s (Severity: %s, Value: %.2f, Threshold: %.2f)\n",
		time.Now().Format(time.RFC3339),
		alert.Name,
		alert.Description,
		alert.Severity,
		alert.MetricValue,
		alert.Threshold,
	)
	return nil
}

func (cn *ConsoleNotifier) Name() string {
	return "console"
}

// SlackNotifier simulates Slack notifications
type SlackNotifier struct {
	webhookURL string
}

func NewSlackNotifier(webhookURL string) *SlackNotifier {
	return &SlackNotifier{webhookURL: webhookURL}
}

func (sn *SlackNotifier) Send(ctx context.Context, alert *Alert) error {
	// In production, this would send an HTTP request to Slack webhook
	fmt.Printf("[SLACK] Sending alert to Slack: %s - %s\n", alert.Name, alert.Description)
	return nil
}

func (sn *SlackNotifier) Name() string {
	return "slack"
}

// EmailNotifier simulates email notifications
type EmailNotifier struct {
	smtpServer string
	from       string
	to         []string
}

func NewEmailNotifier(smtpServer, from string, to []string) *EmailNotifier {
	return &EmailNotifier{
		smtpServer: smtpServer,
		from:       from,
		to:         to,
	}
}

func (en *EmailNotifier) Send(ctx context.Context, alert *Alert) error {
	// In production, this would send an email
	fmt.Printf("[EMAIL] Sending alert email to %v: %s\n", en.to, alert.Name)
	return nil
}

func (en *EmailNotifier) Name() string {
	return "email"
}