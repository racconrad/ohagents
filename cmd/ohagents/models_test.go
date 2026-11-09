package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
)

func TestPrintModelsFlagsUnknownModelAndUnsupportedEffort(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents = []config.AgentConfig{{ID: "c", App: "codex", Models: []config.ModelConfig{
		{ID: "real", Tier: "low", Effort: "ultra"},
		{ID: "ghost", Tier: "low"},
		{ID: "default", Tier: "low"},
	}}}
	list := func(config.AgentConfig) ([]provider.ModelInfo, bool, error) {
		return []provider.ModelInfo{{ID: "real", Efforts: []string{"low", "high"}}}, true, nil
	}
	var out bytes.Buffer
	printModels(&out, cfg, list)
	text := out.String()
	if !strings.Contains(text, "ghost") || strings.Count(text, "not offered by this CLI") != 1 || strings.Count(text, "effort not supported") != 1 {
		t.Fatalf("unexpected report:\n%s", text)
	}
}
