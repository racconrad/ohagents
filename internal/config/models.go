package config

type ModelConfig struct {
	ID                   string  `yaml:"id" json:"id"`
	Tier                 string  `yaml:"tier" json:"tier"`
	InputCostPerMillion  float64 `yaml:"input_cost_per_million,omitempty" json:"input_cost_per_million,omitempty"`
	OutputCostPerMillion float64 `yaml:"output_cost_per_million,omitempty" json:"output_cost_per_million,omitempty"`
	Quality              float64 `yaml:"quality,omitempty" json:"quality,omitempty"`
	Effort               string  `yaml:"effort,omitempty" json:"effort,omitempty"` // reasoning effort for this model: minimal, low, medium, high, xhigh, max
}

type OrchestratorConfig struct {
	Enabled     bool   `yaml:"enabled" json:"enabled"`
	AgentID     string `yaml:"agent_id" json:"agent_id"`
	Model       string `yaml:"model,omitempty" json:"model,omitempty"`
	MaxParallel int    `yaml:"max_parallel" json:"max_parallel"`
	MaxSteps    int    `yaml:"max_steps" json:"max_steps"`
	Reactive    bool   `yaml:"reactive,omitempty" json:"reactive,omitempty"`
	// Integrations send chat messages that mention a keyword to the agent whose CLI has the matching skills and MCP.
	Integrations []Integration `yaml:"integrations,omitempty" json:"integrations,omitempty"`
}

type Integration struct {
	Keywords []string `yaml:"keywords" json:"keywords"`
	Agent    string   `yaml:"agent" json:"agent"`
}

func (a AgentConfig) IsEnabled() bool { return a.Enabled == nil || *a.Enabled }

func (a AgentConfig) SupportsModel(id string) bool {
	if id == "" || id == "default" {
		return true
	}
	if a.Model == id {
		return true
	}
	_, ok := a.ModelConfig(id)
	return ok
}

func (a AgentConfig) ModelConfig(id string) (ModelConfig, bool) {
	for _, model := range a.Models {
		if model.ID == id {
			return model, true
		}
	}
	return ModelConfig{}, false
}

// ValidEffort reports whether level is a reasoning-effort value the provider CLIs accept.
func ValidEffort(level string) bool {
	switch level {
	case "minimal", "low", "medium", "high", "xhigh", "max", "ultra":
		return true
	}
	return false
}

// WithEffort returns a copy whose chosen model uses the effort mapped to the task complexity.
func (a AgentConfig) WithEffort(model, complexity string) AgentConfig {
	effort, ok := a.EffortByComplexity[complexity]
	if !ok {
		return a
	}
	models := append([]ModelConfig(nil), a.Models...)
	for i := range models {
		if models[i].ID == model {
			models[i].Effort = effort
		}
	}
	a.Models = models
	return a
}

// EffortOf is the reasoning effort configured on a model, or "" when the provider decides (for example agy).
func (a AgentConfig) EffortOf(model string) string {
	for _, m := range a.Models {
		if m.ID == model {
			return m.Effort
		}
	}
	return ""
}

// WithEffortValue returns a copy that runs the model at a fixed effort, whatever the task complexity.
func (a AgentConfig) WithEffortValue(model, effort string) AgentConfig {
	models := append([]ModelConfig(nil), a.Models...)
	for i := range models {
		if models[i].ID == model {
			models[i].Effort = effort
		}
	}
	a.Models = models
	return a
}
