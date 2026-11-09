package config

import "testing"

func TestWithEffortMapsComplexityWithoutMutatingTheOriginal(t *testing.T) {
	a := AgentConfig{ID: "c", Models: []ModelConfig{{ID: "m", Tier: "high", Effort: "low"}}, EffortByComplexity: map[string]string{"high": "medium"}}
	if got := a.WithEffort("m", "high").Models[0].Effort; got != "medium" {
		t.Fatalf("complexity effort not applied: %q", got)
	}
	if a.Models[0].Effort != "low" {
		t.Fatal("original agent was mutated")
	}
	if got := a.WithEffort("m", "low").Models[0].Effort; got != "low" {
		t.Fatalf("unmapped complexity must keep the model effort: %q", got)
	}
}

func TestValidateRejectsBadEffortByComplexity(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Agents[0].EffortByComplexity = map[string]string{"extreme": "high"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("unknown complexity accepted")
	}
	cfg.Agents[0].EffortByComplexity = map[string]string{"high": "--flag"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("flag-like effort accepted")
	}
}
