package monitoring

import (
	"context"
	"testing"
	"time"

	"rechain-ide/shared/logging"
)

func TestAlertManager_AddRemoveRule(t *testing.T) {
	logger := logging.New()
	am := NewAlertManager(logger)

	rule := &AlertRule{
		ID:          "test-rule",
		Name:        "Test Rule",
		Description: "Test alert rule",
		Severity:    SeverityWarning,
		MetricQuery: "test_metric",
		Duration:    1 * time.Minute,
		Threshold:   10.0,
		Operator:    ">",
		Enabled:     true,
	}

	// Test adding rule
	err := am.AddRule(rule)
	if err != nil {
		t.Fatalf("Failed to add rule: %v", err)
	}

	// Test adding duplicate rule
	err = am.AddRule(rule)
	if err == nil {
		t.Error("Expected error when adding duplicate rule")
	}

	// Test removing rule
	err = am.RemoveRule("test-rule")
	if err != nil {
		t.Fatalf("Failed to remove rule: %v", err)
	}

	// Test removing non-existent rule
	err = am.RemoveRule("non-existent")
	if err == nil {
		t.Error("Expected error when removing non-existent rule")
	}
}

func TestAlertManager_CheckRule(t *testing.T) {
	logger := logging.New()
	am := NewAlertManager(logger)

	rule := &AlertRule{
		ID:          "test-check",
		Name:        "Test Check",
		Description: "Test rule checking",
		Severity:    SeverityWarning,
		MetricQuery: "test_metric",
		Duration:    1 * time.Minute,
		Threshold:   50.0,
		Operator:    ">",
		Enabled:     true,
	}

	ctx := context.Background()

	// Test condition check
	conditionMet, metricValue, err := am.CheckRule(ctx, rule)
	if err != nil {
		t.Fatalf("CheckRule failed: %v", err)
	}

	// The simulated metric value should be between 50-100
	// So condition should be met (> 50)
	if !conditionMet {
		t.Errorf("Expected condition to be met, got false. Metric value: %.2f", metricValue)
	}

	if metricValue < 50.0 || metricValue > 100.0 {
		t.Errorf("Metric value out of expected range: %.2f", metricValue)
	}

	// Test with different operator
	rule.Operator = "<"
	rule.Threshold = 10.0
	
	conditionMet, metricValue, err = am.CheckRule(ctx, rule)
	if err != nil {
		t.Fatalf("CheckRule failed with < operator: %v", err)
	}

	// Metric value > 10, so condition should not be met
	if conditionMet {
		t.Errorf("Expected condition not to be met with < operator, got true. Metric value: %.2f", metricValue)
	}
}

func TestAlertManager_RegisterNotifier(t *testing.T) {
	logger := logging.New()
	am := NewAlertManager(logger)

	consoleNotifier := &ConsoleNotifier{}

	// Test registering notifier
	err := am.RegisterNotifier(consoleNotifier)
	if err != nil {
		t.Fatalf("Failed to register notifier: %v", err)
	}

	// Test registering duplicate notifier
	err = am.RegisterNotifier(consoleNotifier)
	if err == nil {
		t.Error("Expected error when registering duplicate notifier")
	}
}

func TestAlertManager_GetAlerts(t *testing.T) {
	logger := logging.New()
	am := NewAlertManager(logger)

	// Add a rule
	rule := &AlertRule{
		ID:          "test-alerts",
		Name:        "Test Alerts",
		Description: "Test alert generation",
		Severity:    SeverityWarning,
		MetricQuery: "http_requests_total{status=\"500\"}",
		Duration:    1 * time.Minute,
		Threshold:   5.0,
		Operator:    ">",
		Enabled:     true,
	}

	err := am.AddRule(rule)
	if err != nil {
		t.Fatalf("Failed to add rule: %v", err)
	}

	// Manually trigger rule check
	ctx := context.Background()
	am.checkRule(ctx, rule)

	// Get alerts
	alerts := am.GetAlerts()
	
	// Should have at least one alert (depending on simulation)
	if len(alerts) == 0 {
		t.Log("No alerts generated (simulation may vary)")
	} else {
		alert := alerts[0]
		if alert.Name != rule.Name {
			t.Errorf("Expected alert name %s, got %s", rule.Name, alert.Name)
		}
		if alert.Severity != rule.Severity {
			t.Errorf("Expected alert severity %s, got %s", rule.Severity, alert.Severity)
		}
	}
}

func TestAlertManager_GetRules(t *testing.T) {
	logger := logging.New()
	am := NewAlertManager(logger)

	// Add multiple rules
	rules := []*AlertRule{
		{
			ID:          "rule-1",
			Name:        "Rule 1",
			Description: "First rule",
			Severity:    SeverityInfo,
			MetricQuery: "metric_1",
			Duration:    1 * time.Minute,
			Threshold:   10.0,
			Operator:    ">",
			Enabled:     true,
		},
		{
			ID:          "rule-2",
			Name:        "Rule 2",
			Description: "Second rule",
			Severity:    SeverityWarning,
			MetricQuery: "metric_2",
			Duration:    2 * time.Minute,
			Threshold:   20.0,
			Operator:    "<",
			Enabled:     true,
		},
	}

	for _, rule := range rules {
		err := am.AddRule(rule)
		if err != nil {
			t.Fatalf("Failed to add rule %s: %v", rule.ID, err)
		}
	}

	// Get all rules
	retrievedRules := am.GetRules()
	
	if len(retrievedRules) != len(rules) {
		t.Errorf("Expected %d rules, got %d", len(rules), len(retrievedRules))
	}

	// Verify rule IDs
	ruleIDs := make(map[string]bool)
	for _, rule := range retrievedRules {
		ruleIDs[rule.ID] = true
	}

	for _, rule := range rules {
		if !ruleIDs[rule.ID] {
			t.Errorf("Rule %s not found in retrieved rules", rule.ID)
		}
	}
}

func TestAlertManager_AlertHistory(t *testing.T) {
	logger := logging.New()
	am := NewAlertManager(logger)

	// Add a rule
	rule := &AlertRule{
		ID:          "test-history",
		Name:        "Test History",
		Description: "Test alert history",
		Severity:    SeverityWarning,
		MetricQuery: "test_history_metric",
		Duration:    1 * time.Minute,
		Threshold:   50.0,
		Operator:    ">",
		Enabled:     true,
	}

	err := am.AddRule(rule)
	if err != nil {
		t.Fatalf("Failed to add rule: %v", err)
	}

	// Trigger multiple checks
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		am.checkRule(ctx, rule)
		time.Sleep(100 * time.Millisecond)
	}

	// Get history
	history := am.GetAlertHistory(10)
	
	// Should have some history entries
	if len(history) == 0 {
		t.Log("No alert history (simulation may vary)")
	} else {
		// Verify history entries
		for i, alert := range history {
			if alert.Name != rule.Name {
				t.Errorf("History entry %d: expected name %s, got %s", i, rule.Name, alert.Name)
			}
		}
	}
}

func TestDefaultAlertRules(t *testing.T) {
	rules := DefaultAlertRules()
	
	if len(rules) == 0 {
		t.Fatal("Default alert rules should not be empty")
	}

	// Verify each rule has required fields
	for _, rule := range rules {
		if rule.ID == "" {
			t.Errorf("Rule missing ID: %v", rule)
		}
		if rule.Name == "" {
			t.Errorf("Rule %s missing name", rule.ID)
		}
		if rule.MetricQuery == "" {
			t.Errorf("Rule %s missing metric query", rule.ID)
		}
		if rule.Operator == "" {
			t.Errorf("Rule %s missing operator", rule.ID)
		}
	}
}

func TestAlertSeverityString(t *testing.T) {
	tests := []struct {
		severity AlertSeverity
		expected string
	}{
		{SeverityInfo, "info"},
		{SeverityWarning, "warning"},
		{SeverityError, "error"},
		{SeverityCritical, "critical"},
	}

	for _, test := range tests {
		if string(test.severity) != test.expected {
			t.Errorf("Expected severity %s, got %s", test.expected, test.severity)
		}
	}
}

func TestAlertStatusString(t *testing.T) {
	tests := []struct {
		status   AlertStatus
		expected string
	}{
		{AlertStatusFiring, "firing"},
		{AlertStatusResolved, "resolved"},
		{AlertStatusSilenced, "silenced"},
	}

	for _, test := range tests {
		if string(test.status) != test.expected {
			t.Errorf("Expected status %s, got %s", test.expected, test.status)
		}
	}
}

func TestNotifiers(t *testing.T) {
	ctx := context.Background()
	
	// Test ConsoleNotifier
	consoleNotifier := &ConsoleNotifier{}
	if consoleNotifier.Name() != "console" {
		t.Errorf("Expected console notifier name 'console', got %s", consoleNotifier.Name())
	}
	
	err := consoleNotifier.Send(ctx, &Alert{
		Name:        "Test Alert",
		Description: "Test description",
		Severity:    SeverityWarning,
		MetricValue: 75.0,
		Threshold:   50.0,
	})
	if err != nil {
		t.Errorf("ConsoleNotifier.Send failed: %v", err)
	}

	// Test SlackNotifier
	slackNotifier := NewSlackNotifier("https://hooks.slack.com/test")
	if slackNotifier.Name() != "slack" {
		t.Errorf("Expected slack notifier name 'slack', got %s", slackNotifier.Name())
	}
	
	err = slackNotifier.Send(ctx, &Alert{
		Name:        "Test Slack Alert",
		Description: "Test slack description",
		Severity:    SeverityError,
		MetricValue: 90.0,
		Threshold:   80.0,
	})
	if err != nil {
		t.Errorf("SlackNotifier.Send failed: %v", err)
	}

	// Test EmailNotifier
	emailNotifier := NewEmailNotifier("smtp.example.com", "alerts@rechain-ide.com", []string{"admin@example.com"})
	if emailNotifier.Name() != "email" {
		t.Errorf("Expected email notifier name 'email', got %s", emailNotifier.Name())
	}
	
	err = emailNotifier.Send(ctx, &Alert{
		Name:        "Test Email Alert",
		Description: "Test email description",
		Severity:    SeverityCritical,
		MetricValue: 95.0,
		Threshold:   90.0,
	})
	if err != nil {
		t.Errorf("EmailNotifier.Send failed: %v", err)
	}
}