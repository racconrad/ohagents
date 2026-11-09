package config

import (
	"math"
	"testing"
)

func TestRejectInvalidOrchestrationConfig(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Config)
	}{
		{"missing orchestrator", func(c *Config) { c.Orchestrator.AgentID = "missing" }},
		{"foreign orchestrator model", func(c *Config) { c.Orchestrator.Model = "foreign" }},
		{"negative parallelism", func(c *Config) { c.Orchestrator.MaxParallel = -1 }},
		{"zero steps", func(c *Config) { c.Orchestrator.MaxSteps = 0 }},
		{"negative task budget", func(c *Config) { c.TokenSafeguard.MaxTaskTokens = -1 }},
		{"invalid tier", func(c *Config) { c.Agents[0].Models[0].Tier = "invalid" }},
		{"duplicate model", func(c *Config) { c.Agents[0].Models = append(c.Agents[0].Models, c.Agents[0].Models[0]) }},
		{"negative price", func(c *Config) { c.Agents[0].Models[0].InputCostPerMillion = -1 }},
		{"nonfinite price", func(c *Config) { c.Agents[0].Models[0].InputCostPerMillion = math.Inf(1) }},
		{"external listener", func(c *Config) { c.Hub.Listen = "192.168.1.1:9099" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := DefaultConfig()
			tc.change(c)
			if err := c.Validate(); err == nil {
				t.Fatal("expected validation failure")
			}
		})
	}
}
