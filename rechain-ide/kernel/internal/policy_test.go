package internal

import (
	"testing"
)

func TestPolicyEngine_Evaluate(t *testing.T) {
	engine := NewPolicyEngine()
	
	// Test case 1: Safe command should be allowed
	ctx1 := ExecutionContext{
		Command: "ls",
		Args:    []string{"-la"},
		User:    "testuser",
	}
	
	decision1 := engine.Evaluate(ctx1)
	if !decision1.Allowed {
		t.Errorf("Expected 'ls' to be allowed, got denied: %s", decision1.Reason)
	}
	
	// Test case 2: Dangerous command should be denied
	ctx2 := ExecutionContext{
		Command: "rm",
		Args:    []string{"-rf", "/"},
		User:    "testuser",
	}
	
	decision2 := engine.Evaluate(ctx2)
	if decision2.Allowed {
		t.Error("Expected 'rm -rf /' to be denied")
	}
	
	// Test case 3: Command with shell metacharacters should be denied
	ctx3 := ExecutionContext{
		Command: "echo",
		Args:    []string{"test; rm -rf /"},
		User:    "testuser",
	}
	
	decision3 := engine.Evaluate(ctx3)
	if decision3.Allowed {
		t.Error("Expected command with shell metacharacters to be denied")
	}
	
	// Test case 4: Model driver command should be allowed
	ctx4 := ExecutionContext{
		Command: "python-model-driver",
		Args:    []string{"--inference"},
		User:    "testuser",
	}
	
	decision4 := engine.Evaluate(ctx4)
	if !decision4.Allowed {
		t.Errorf("Expected model driver command to be allowed, got denied: %s", decision4.Reason)
	}
}

func TestPolicyEngine_AddRemoveRule(t *testing.T) {
	engine := NewPolicyEngine()
	
	initialRules := engine.GetRules()
	initialCount := len(initialRules)
	
	// Add a new rule
	newRule := PolicyRule{
		ID:          "test-rule",
		Name:        "Test Rule",
		Description: "Test rule for unit testing",
		Action:      "allow",
		Priority:    50,
		Conditions: []Condition{
			{
				Field:    "command",
				Operator: "equals",
				Value:    "testcmd",
			},
		},
	}
	
	engine.AddRule(newRule)
	
	rulesAfterAdd := engine.GetRules()
	if len(rulesAfterAdd) != initialCount+1 {
		t.Errorf("Expected %d rules after add, got %d", initialCount+1, len(rulesAfterAdd))
	}
	
	// Verify the rule was added
	found := false
	for _, rule := range rulesAfterAdd {
		if rule.ID == "test-rule" {
			found = true
			break
		}
	}
	if !found {
		t.Error("New rule not found after adding")
	}
	
	// Remove the rule
	removed := engine.RemoveRule("test-rule")
	if !removed {
		t.Error("Expected rule to be removed successfully")
	}
	
	rulesAfterRemove := engine.GetRules()
	if len(rulesAfterRemove) != initialCount {
		t.Errorf("Expected %d rules after remove, got %d", initialCount, len(rulesAfterRemove))
	}
	
	// Try to remove non-existent rule
	removed = engine.RemoveRule("non-existent-rule")
	if removed {
		t.Error("Expected removal of non-existent rule to fail")
	}
}

func TestPolicyEngine_MatchesCondition(t *testing.T) {
	engine := NewPolicyEngine()
	ctx := ExecutionContext{
		Command: "testcommand",
		Args:    []string{"arg1", "arg2"},
		User:    "testuser",
		TaskID:  "task-123",
	}
	
	testCases := []struct {
		name     string
		condition Condition
		expected bool
	}{
		{
			name: "equals match",
			condition: Condition{
				Field:    "command",
				Operator: "equals",
				Value:    "testcommand",
			},
			expected: true,
		},
		{
			name: "equals no match",
			condition: Condition{
				Field:    "command",
				Operator: "equals",
				Value:    "different",
			},
			expected: false,
		},
		{
			name: "contains match",
			condition: Condition{
				Field:    "command",
				Operator: "contains",
				Value:    "command",
			},
			expected: true,
		},
		{
			name: "startsWith match",
			condition: Condition{
				Field:    "command",
				Operator: "startsWith",
				Value:    "test",
			},
			expected: true,
		},
		{
			name: "endsWith match",
			condition: Condition{
				Field:    "command",
				Operator: "endsWith",
				Value:    "command",
			},
			expected: true,
		},
		{
			name: "in match",
			condition: Condition{
				Field:    "command",
				Operator: "in",
				Value:    "cmd1,testcommand,cmd2",
			},
			expected: true,
		},
		{
			name: "arg match",
			condition: Condition{
				Field:    "arg",
				Operator: "equals",
				Value:    "arg1",
			},
			expected: true,
		},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Use reflection to test private method or test through public API
			// For now, we'll create a simple rule and test evaluation
			rule := PolicyRule{
				ID:       "test-" + tc.name,
				Action:   "allow",
				Priority: 100,
				Conditions: []Condition{tc.condition},
			}
			
			// Create a temporary engine with just this rule
			tempEngine := &PolicyEngine{
				rules: []PolicyRule{rule},
			}
			
			decision := tempEngine.Evaluate(ctx)
			// If condition matches, rule should apply (allow)
			// If condition doesn't match, no rule applies -> default deny
			if tc.expected && !decision.Allowed {
				t.Errorf("Expected rule to match and allow, but got: %v", decision)
			}
		})
	}
}

func TestValidateResourceLimits(t *testing.T) {
	testCases := []struct {
		name    string
		limits  ResourceLimits
		wantErr bool
	}{
		{
			name: "valid limits",
			limits: ResourceLimits{
				CPUShares:  1024,
				MemoryMB:   512,
				DiskMB:     1024,
				TimeoutSec: 30,
			},
			wantErr: false,
		},
		{
			name: "invalid CPU limit",
			limits: ResourceLimits{
				CPUShares:  0,
				MemoryMB:   512,
				DiskMB:     1024,
				TimeoutSec: 30,
			},
			wantErr: true,
		},
		{
			name: "invalid memory limit",
			limits: ResourceLimits{
				CPUShares:  1024,
				MemoryMB:   0,
				DiskMB:     1024,
				TimeoutSec: 30,
			},
			wantErr: true,
		},
		{
			name: "invalid disk limit",
			limits: ResourceLimits{
				CPUShares:  1024,
				MemoryMB:   512,
				DiskMB:     0,
				TimeoutSec: 30,
			},
			wantErr: true,
		},
		{
			name: "invalid timeout",
			limits: ResourceLimits{
				CPUShares:  1024,
				MemoryMB:   512,
				DiskMB:     1024,
				TimeoutSec: 0,
			},
			wantErr: true,
		},
		{
			name: "excessive timeout",
			limits: ResourceLimits{
				CPUShares:  1024,
				MemoryMB:   512,
				DiskMB:     1024,
				TimeoutSec: 301,
			},
			wantErr: true,
		},
	}
	
	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateResourceLimits(tc.limits)
			hasErr := err != nil
			
			if hasErr != tc.wantErr {
				t.Errorf("ValidateResourceLimits() error = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

func TestDefaultResourceLimits(t *testing.T) {
	limits := DefaultResourceLimits()
	
	if limits.CPUShares != 1024 {
		t.Errorf("Expected default CPUShares 1024, got %d", limits.CPUShares)
	}
	if limits.MemoryMB != 512 {
		t.Errorf("Expected default MemoryMB 512, got %d", limits.MemoryMB)
	}
	if limits.DiskMB != 1024 {
		t.Errorf("Expected default DiskMB 1024, got %d", limits.DiskMB)
	}
	if limits.TimeoutSec != 30 {
		t.Errorf("Expected default TimeoutSec 30, got %d", limits.TimeoutSec)
	}
}