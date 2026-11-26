package provider

import (
	"strings"

	"github.com/racconrad/ohagents/internal/config"
)

// effortArgs returns the CLI flags for the reasoning effort configured on the chosen model.
// Claude takes --effort, Codex a config override, and agy none.
func effortArgs(agent config.AgentConfig, model, app string) []string {
	for _, m := range agent.Models {
		if m.ID != model || !config.ValidEffort(m.Effort) {
			continue
		}
		if app == "agy" { // agy rejects --effort next to --model: the level is part of the model id
			return nil
		}
		if app == "codex" {
			return []string{"-c", `model_reasoning_effort="` + m.Effort + `"`}
		}
		return []string{"--effort", m.Effort}
	}
	return nil
}

// SupportsEffort reports whether the app's CLI takes a reasoning-effort flag.
func SupportsEffort(app string) bool {
	switch strings.ToLower(strings.TrimSpace(app)) {
	case "claude", "codex":
		return true
	}
	return false
}
