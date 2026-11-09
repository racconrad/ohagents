package router

import (
	"github.com/racconrad/ohagents/internal/config"
	"testing"
)

func TestWorkerSelection(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents = []config.AgentConfig{
		{ID: "leader", Role: "leader", Model: "default"},
		{ID: "expensive", Role: "worker", Model: "pro", Models: []config.ModelConfig{{ID: "pro", Tier: "high", InputCostPerMillion: 5, OutputCostPerMillion: 10}}},
		{ID: "cheap", Role: "worker", Model: "mini", Models: []config.ModelConfig{{ID: "mini", Tier: "low", InputCostPerMillion: 0.1, OutputCostPerMillion: 0.2}, {ID: "large", Tier: "high", InputCostPerMillion: 1, OutputCostPerMillion: 2}}},
	}
	for _, tc := range []struct {
		name, prompt, wantAgent, wantModel string
		exclude                            string
		wantErr                            bool
	}{
		{name: "cheap low tier", prompt: "Fix typo", wantAgent: "cheap", wantModel: "mini"},
		{name: "adequate high tier", prompt: "Refactor database", wantAgent: "cheap", wantModel: "large"},
		{name: "explicit choice", prompt: "Refactor database @expensive", wantAgent: "expensive", wantModel: "pro"},
		{name: "unavailable explicit no fallback", prompt: "Fix typo @cheap", exclude: "cheap", wantErr: true},
		{name: "unknown explicit no fallback", prompt: "Fix typo @missing", wantErr: true},
		{name: "fallback availability", prompt: "Fix typo", exclude: "cheap", wantAgent: "expensive", wantModel: "pro"},
		{name: "multiple mentions in body", prompt: "@expensive implement feature and notify @cheap", wantAgent: "expensive", wantModel: "pro"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, m, reason, err := SelectWorker(cfg, tc.prompt, func(a config.AgentConfig) bool { return a.ID != tc.exclude })
			if tc.wantErr {
				if err == nil {
					t.Fatal("wanted selection error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if a.ID != tc.wantAgent || m != tc.wantModel || reason == "" {
				t.Fatalf("got agent=%s model=%s reason=%s", a.ID, m, reason)
			}
		})
	}
}

func TestWorkerRejectsInadequateCatalog(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents = []config.AgentConfig{{ID: "low", Role: "worker", Model: "small", Models: []config.ModelConfig{{ID: "small", Tier: "low"}}}}
	if _, _, _, err := SelectWorker(cfg, "security audit", nil); err == nil {
		t.Fatal("expected no capable model")
	}
}

func TestDisabledRoutingKeepsConfiguredModel(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.ModelRouting.Enabled = false
	cfg.Agents = []config.AgentConfig{{ID: "worker", Role: "worker", Model: "balanced", Models: []config.ModelConfig{{ID: "cheap", Tier: "low", InputCostPerMillion: 1}, {ID: "balanced", Tier: "medium", InputCostPerMillion: 3}}}}
	_, model, _, err := SelectWorker(cfg, "Fix typo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if model != "balanced" {
		t.Fatalf("routing disabled: got %q", model)
	}
}

func TestWorkerSelectionHonorsExplicitComplexityAndModel(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents = []config.AgentConfig{
		{ID: "cheap", Role: "worker", Model: "mini", Models: []config.ModelConfig{{ID: "mini", Tier: "low", InputCostPerMillion: 1}, {ID: "large", Tier: "high", InputCostPerMillion: 3}}},
		{ID: "other", Role: "worker", Model: "pro", Models: []config.ModelConfig{{ID: "pro", Tier: "high", InputCostPerMillion: 5}}},
	}
	for _, tc := range []struct {
		name, prompt                   string
		comp                           Complexity
		override, wantAgent, wantModel string
		disabled, wantErr              bool
	}{
		{name: "complexity wins over prompt", prompt: "Fix typo", comp: ComplexityHigh, wantAgent: "cheap", wantModel: "large"},
		{name: "model pins compatible agent", prompt: "Fix typo", comp: ComplexityLow, override: "pro", wantAgent: "other", wantModel: "pro"},
		{name: "override with routing disabled", prompt: "Fix typo", comp: ComplexityLow, override: "large", disabled: true, wantAgent: "cheap", wantModel: "large"},
		{name: "unknown override rejected", prompt: "Fix typo", comp: ComplexityLow, override: "foreign", wantErr: true},
		{name: "inadequate override rejected", prompt: "Fix typo", comp: ComplexityHigh, override: "mini", wantErr: true},
		{name: "conflicting explicit agent rejected", prompt: "Fix typo @cheap", comp: ComplexityLow, override: "pro", wantErr: true},
		{name: "invalid complexity rejected", prompt: "Fix typo", comp: Complexity("invalid"), wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg.ModelRouting.Enabled = !tc.disabled
			a, m, _, err := SelectWorkerFor(cfg, tc.prompt, tc.comp, tc.override, nil)
			if tc.wantErr {
				if err == nil {
					t.Fatal("expected routing error")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if a.ID != tc.wantAgent || m != tc.wantModel {
				t.Fatalf("got agent=%q model=%q", a.ID, m)
			}
		})
	}
}

func TestModelOverrideNeedsDeclaredCapability(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents = []config.AgentConfig{{ID: "worker", Role: "worker", Model: "native"}}
	if _, _, _, err := SelectWorkerFor(cfg, "Fix typo", ComplexityLow, "native", nil); err == nil {
		t.Fatal("explicit model override needs a declared tier")
	}
	if _, _, _, err := SelectWorkerFor(cfg, "Fix typo", ComplexityLow, "", nil); err != nil {
		t.Fatalf("native automatic default remains usable: %v", err)
	}
}

func TestTargetExplicitFallback(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents = []config.AgentConfig{
		{ID: "worker", Role: "worker", Model: "medium-model", Models: []config.ModelConfig{{ID: "medium-model", Tier: "medium"}}},
	}
	// High complexity prompt with explicit target agent that only has medium tier
	a, m, _, err := SelectWorker(cfg, "Refactor database architecture @worker", nil)
	if err != nil {
		t.Fatalf("expected explicit target to fall back to best model, got err: %v", err)
	}
	if a.ID != "worker" || m != "medium-model" {
		t.Fatalf("expected worker with medium-model, got agent=%s model=%s", a.ID, m)
	}
}

func TestComplexityGracefulDegradation(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents = []config.AgentConfig{
		{ID: "medium-worker", Role: "worker", Model: "mid", Models: []config.ModelConfig{{ID: "mid", Tier: "medium"}}},
	}
	// High complexity without explicit target, but only medium worker available
	a, m, _, err := SelectWorker(cfg, "Refactor database architecture", nil)
	if err != nil {
		t.Fatalf("expected graceful degradation to medium worker, got err: %v", err)
	}
	if a.ID != "medium-worker" || m != "mid" {
		t.Fatalf("expected medium-worker with mid, got agent=%s model=%s", a.ID, m)
	}
}
