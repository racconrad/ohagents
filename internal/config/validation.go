package config

import (
	"fmt"
	"math"
	"net"
	"strconv"
)

func (c *Config) Validate() error {
	if len(c.Agents) == 0 {
		return fmt.Errorf("at least one agent must be defined")
	}
	if c.TokenSafeguard.MaxSessionTokens < 0 || c.TokenSafeguard.MaxTaskTokens < 0 || c.TokenSafeguard.WarnThresholdPct < 0 || c.TokenSafeguard.WarnThresholdPct > 100 {
		return fmt.Errorf("invalid token safeguard limits")
	}
	if c.Hub.Listen != "" {
		host, port, err := net.SplitHostPort(c.Hub.Listen)
		if err != nil || (host != "localhost" && host != "127.0.0.1") {
			return fmt.Errorf("hub must bind to 127.0.0.1 or localhost")
		}
		n, err := strconv.Atoi(port)
		if err != nil || n < 1 || n > 65535 {
			return fmt.Errorf("invalid hub port")
		}
	}
	seen := map[string]bool{}
	hasLeader := false
	var principal *AgentConfig
	for i := range c.Agents {
		a := &c.Agents[i]
		if a.ID == "" || seen[a.ID] {
			return fmt.Errorf("missing or duplicate agent id: %q", a.ID)
		}
		seen[a.ID] = true
		if a.Role != "leader" && a.Role != "worker" && a.Role != "monitor" {
			return fmt.Errorf("invalid role for agent %q", a.ID)
		}
		if a.Role == "leader" && a.IsEnabled() {
			hasLeader = true
		}
		if a.Priority < 0 {
			return fmt.Errorf("negative priority for agent %q", a.ID)
		}
		if a.TokenLimit < 0 {
			return fmt.Errorf("negative token limit for agent %q", a.ID)
		}
		if a.Capabilities != "" && a.Capabilities != "lean" && a.Capabilities != "full" {
			return fmt.Errorf("capabilities for agent %q must be lean or full", a.ID)
		}
		for complexity, effort := range a.EffortByComplexity {
			if (complexity != "low" && complexity != "medium" && complexity != "high") || !ValidEffort(effort) {
				return fmt.Errorf("invalid effort_by_complexity %q: %q for agent %q", complexity, effort, a.ID)
			}
		}
		modelIDs := map[string]bool{}
		for _, m := range a.Models {
			if m.ID == "" || modelIDs[m.ID] {
				return fmt.Errorf("missing or duplicate model for agent %q", a.ID)
			}
			modelIDs[m.ID] = true
			if m.Tier != "low" && m.Tier != "medium" && m.Tier != "high" {
				return fmt.Errorf("invalid model tier for %q", m.ID)
			}
			if m.Effort != "" && !ValidEffort(m.Effort) {
				return fmt.Errorf("invalid effort %q for model %q", m.Effort, m.ID)
			}
			for _, v := range []float64{m.InputCostPerMillion, m.OutputCostPerMillion, m.Quality} {
				if v < 0 || math.IsNaN(v) || math.IsInf(v, 0) {
					return fmt.Errorf("invalid model price or quality for %q", m.ID)
				}
			}
		}
		if len(a.Models) > 0 && a.Model != "" && a.Model != "default" && !modelIDs[a.Model] {
			return fmt.Errorf("default model %q not in model catalog", a.Model)
		}
		if a.ID == c.Orchestrator.AgentID {
			principal = a
		}
	}
	if !hasLeader {
		return fmt.Errorf("at least one enabled agent must have role 'leader'")
	}
	for _, in := range c.Orchestrator.Integrations {
		if len(in.Keywords) == 0 || !seen[in.Agent] {
			return fmt.Errorf("integration needs keywords and an existing agent, got agent %q", in.Agent)
		}
	}
	seenTools := map[string]bool{}
	for _, t := range c.Rules.Tools {
		if t.Name == "" || seenTools[t.Name] {
			return fmt.Errorf("missing or duplicate tool rule name: %q", t.Name)
		}
		seenTools[t.Name] = true
	}
	if c.Orchestrator.Enabled {
		if principal == nil || !principal.IsEnabled() || principal.Role == "monitor" {
			return fmt.Errorf("orchestrator agent must exist and be enabled")
		}
		if !principal.SupportsModel(c.Orchestrator.Model) {
			return fmt.Errorf("orchestrator model is not configured for agent %q", principal.ID)
		}
		if c.Orchestrator.MaxParallel < 1 || c.Orchestrator.MaxParallel > 32 || c.Orchestrator.MaxSteps < 1 || c.Orchestrator.MaxSteps > 32 {
			return fmt.Errorf("orchestrator max_parallel and max_steps must be between 1 and 32")
		}
	}
	return nil
}
