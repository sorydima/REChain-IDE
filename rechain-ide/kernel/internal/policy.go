package internal

import (
	"regexp"
	"strings"
	"sync"
)

// PolicyRule defines a single policy rule
type PolicyRule struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Action      string   `json:"action"` // "allow" or "deny"
	Priority    int      `json:"priority"`
	Conditions  []Condition `json:"conditions"`
}

// Condition defines a condition for policy matching
type Condition struct {
	Field    string `json:"field"`    // "command", "arg", "user", "resource"
	Operator string `json:"operator"` // "equals", "contains", "matches", "in", "startsWith", "endsWith"
	Value    string `json:"value"`    // value to compare against
}

// PolicyDecision represents the result of policy evaluation
type PolicyDecision struct {
	Allowed bool     `json:"allowed"`
	Reason  string   `json:"reason"`
	RuleID  string   `json:"rule_id,omitempty"`
	Matched []string `json:"matched,omitempty"`
}

// ExecutionContext provides context for policy evaluation
type ExecutionContext struct {
	Command   string   `json:"command"`
	Args      []string `json:"args"`
	User      string   `json:"user,omitempty"`
	TaskID    string   `json:"task_id,omitempty"`
	Resources struct {
		MaxCPU    int `json:"max_cpu,omitempty"`
		MaxMemory int `json:"max_memory,omitempty"`
		MaxDisk   int `json:"max_disk,omitempty"`
	} `json:"resources,omitempty"`
}

// PolicyEngine manages and evaluates policy rules
type PolicyEngine struct {
	mu    sync.RWMutex
	rules []PolicyRule
}

// NewPolicyEngine creates a new policy engine with default rules
func NewPolicyEngine() *PolicyEngine {
	engine := &PolicyEngine{
		rules: make([]PolicyRule, 0),
	}
	engine.loadDefaultRules()
	return engine
}

// Evaluate evaluates policies against execution context
func (p *PolicyEngine) Evaluate(ctx ExecutionContext) PolicyDecision {
	p.mu.RLock()
	defer p.mu.RUnlock()

	// Sort rules by priority (higher priority first)
	rules := make([]PolicyRule, len(p.rules))
	copy(rules, p.rules)
	
	// Simple priority sort (bubble sort for small number of rules)
	for i := 0; i < len(rules); i++ {
		for j := i + 1; j < len(rules); j++ {
			if rules[j].Priority > rules[i].Priority {
				rules[i], rules[j] = rules[j], rules[i]
			}
		}
	}

	// Evaluate rules in priority order
	for _, rule := range rules {
		if p.matchesRule(rule, ctx) {
			allowed := rule.Action == "allow"
			reason := "Rule " + rule.ID + ": " + rule.Name
			if !allowed {
				reason = "Denied by " + rule.ID + ": " + rule.Name
			}
			return PolicyDecision{
				Allowed: allowed,
				Reason:  reason,
				RuleID:  rule.ID,
			}
		}
	}

	// Default deny if no rules match
	return PolicyDecision{
		Allowed: false,
		Reason:  "No matching policy rule found",
	}
}

// AddRule adds a new policy rule
func (p *PolicyEngine) AddRule(rule PolicyRule) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.rules = append(p.rules, rule)
}

// RemoveRule removes a policy rule by ID
func (p *PolicyEngine) RemoveRule(ruleID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	
	for i, rule := range p.rules {
		if rule.ID == ruleID {
			p.rules = append(p.rules[:i], p.rules[i+1:]...)
			return true
		}
	}
	return false
}

// GetRules returns all policy rules
func (p *PolicyEngine) GetRules() []PolicyRule {
	p.mu.RLock()
	defer p.mu.RUnlock()
	
	rules := make([]PolicyRule, len(p.rules))
	copy(rules, p.rules)
	return rules
}

// matchesRule checks if execution context matches a rule
func (p *PolicyEngine) matchesRule(rule PolicyRule, ctx ExecutionContext) bool {
	for _, condition := range rule.Conditions {
		if !p.matchesCondition(condition, ctx) {
			return false
		}
	}
	return true
}

// matchesCondition checks if a single condition matches
func (p *PolicyEngine) matchesCondition(condition Condition, ctx ExecutionContext) bool {
	var fieldValue string
	var fieldValues []string
	
	// Get field value based on condition field
	switch condition.Field {
	case "command":
		fieldValue = ctx.Command
	case "arg":
		// Check if any argument matches
		for _, arg := range ctx.Args {
			if p.compareValues(arg, condition.Value, condition.Operator) {
				return true
			}
		}
		return false
	case "user":
		fieldValue = ctx.User
	case "task_id":
		fieldValue = ctx.TaskID
	default:
		// Unknown field, treat as not matching
		return false
	}
	
	return p.compareValues(fieldValue, condition.Value, condition.Operator)
}

// compareValues compares two values based on operator
func (p *PolicyEngine) compareValues(actual, expected, operator string) bool {
	switch operator {
	case "equals":
		return actual == expected
	case "contains":
		return strings.Contains(actual, expected)
	case "matches":
		matched, err := regexp.MatchString(expected, actual)
		return err == nil && matched
	case "startsWith":
		return strings.HasPrefix(actual, expected)
	case "endsWith":
		return strings.HasSuffix(actual, expected)
	case "in":
		// Expected is comma-separated list
		items := strings.Split(expected, ",")
		for _, item := range items {
			if strings.TrimSpace(item) == actual {
				return true
			}
		}
		return false
	default:
		return false
	}
}

// loadDefaultRules loads default security rules
func (p *PolicyEngine) loadDefaultRules() {
	defaultRules := []PolicyRule{
		{
			ID:          "allow-safe-commands",
			Name:        "Allow Safe Commands",
			Description: "Allow basic safe commands for development",
			Action:      "allow",
			Priority:    100,
			Conditions: []Condition{
				{
					Field:    "command",
					Operator: "in",
					Value:    "ls,cat,echo,find,grep,curl,wget,python,node,npm,go,git",
				},
			},
		},
		{
			ID:          "deny-dangerous-commands",
			Name:        "Deny Dangerous Commands",
			Description: "Deny commands that could harm the system",
			Action:      "deny",
			Priority:    200,
			Conditions: []Condition{
				{
					Field:    "command",
					Operator: "in",
					Value:    "rm,dd,mkfs,shutdown,reboot,halt,poweroff,chmod,chown",
				},
			},
		},
		{
			ID:          "deny-shell-metacharacters",
			Name:        "Deny Shell Metacharacters",
			Description: "Deny commands with shell metacharacters",
			Action:      "deny",
			Priority:    150,
			Conditions: []Condition{
				{
					Field:    "arg",
					Operator: "matches",
					Value:    `.*[;&|` + "`" + `$(){}<>].*`,
				},
			},
		},
		{
			ID:          "deny-file-system-access",
			Name:        "Deny File System Access",
			Description: "Deny access to sensitive file system locations",
			Action:      "deny",
			Priority:    180,
			Conditions: []Condition{
				{
					Field:    "arg",
					Operator: "matches",
					Value:    `.*/(etc|root|home|var/log|proc|sys).*`,
				},
			},
		},
		{
			ID:          "allow-model-drivers",
			Name:        "Allow Model Drivers",
			Description: "Allow execution of model driver commands",
			Action:      "allow",
			Priority:    90,
			Conditions: []Condition{
				{
					Field:    "command",
					Operator: "matches",
					Value:    `.*(model|driver|inference|predict).*`,
				},
			},
		},
	}
	
	p.rules = defaultRules
}

// ResourceLimits defines resource constraints for execution
type ResourceLimits struct {
	CPUShares  int64 `json:"cpu_shares"`  // CPU shares (relative weight)
	MemoryMB   int64 `json:"memory_mb"`   // Memory limit in MB
	DiskMB     int64 `json:"disk_mb"`     // Disk limit in MB
	TimeoutSec int   `json:"timeout_sec"` // Timeout in seconds
}

// DefaultResourceLimits returns default resource limits
func DefaultResourceLimits() ResourceLimits {
	return ResourceLimits{
		CPUShares:  1024, // Default CPU shares
		MemoryMB:   512,  // 512 MB memory limit
		DiskMB:     1024, // 1 GB disk limit
		TimeoutSec: 30,   // 30 second timeout
	}
}

// ValidateResourceLimits validates resource limits are within bounds
func ValidateResourceLimits(limits ResourceLimits) error {
	if limits.CPUShares < 1 || limits.CPUShares > 10000 {
		return ErrInvalidCPULimit
	}
	if limits.MemoryMB < 1 || limits.MemoryMB > 8192 {
		return ErrInvalidMemoryLimit
	}
	if limits.DiskMB < 1 || limits.DiskMB > 16384 {
		return ErrInvalidDiskLimit
	}
	if limits.TimeoutSec < 1 || limits.TimeoutSec > 300 {
		return ErrInvalidTimeout
	}
	return nil
}

// Errors
var (
	ErrInvalidCPULimit    = &PolicyError{"invalid CPU limit"}
	ErrInvalidMemoryLimit = &PolicyError{"invalid memory limit"}
	ErrInvalidDiskLimit   = &PolicyError{"invalid disk limit"}
	ErrInvalidTimeout     = &PolicyError{"invalid timeout"}
)

// PolicyError represents a policy-related error
type PolicyError struct {
	Message string
}

func (e *PolicyError) Error() string {
	return "policy error: " + e.Message
}