package main

import (
	"errors"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
)

func TestModelsReportGroupsByProviderWithNotes(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{
		{ID: "c1", App: "claude", Model: "opus", Models: []config.ModelConfig{{ID: "opus", Effort: "max"}, {ID: "gone"}}},
		{ID: "c2", App: "claude", Model: "sonnet", Models: []config.ModelConfig{{ID: "sonnet", Effort: "turbo"}}},
		{ID: "a1", App: "agy", Model: "default"},
	}}
	calls := 0
	list := func(a config.AgentConfig) ([]provider.ModelInfo, bool, error) {
		calls++
		if a.App == "agy" {
			return nil, false, errors.New("no cache")
		}
		return []provider.ModelInfo{{ID: "opus", Efforts: []string{"max"}}, {ID: "sonnet", Efforts: []string{"low"}}}, true, nil
	}
	got := modelsReport(cfg, list)
	if calls != 2 || len(got) != 2 || len(got[0].Agents) != 2 {
		t.Fatalf("want one listing per provider and both claude agents grouped, got %d calls %+v", calls, got)
	}
	c1 := got[0].Agents[0]
	if !c1.TaskEffort || c1.Configured[0].Note != "" || c1.Configured[1].Note != "not offered by this CLI" {
		t.Fatalf("c1 notes: %+v", c1)
	}
	if got[0].Agents[1].Configured[0].Note != "effort not supported" {
		t.Fatalf("c2 notes: %+v", got[0].Agents[1])
	}
	if got[1].Listed || got[1].Error != "no cache" || got[1].Agents[0].TaskEffort {
		t.Fatalf("agy entry: %+v", got[1])
	}
}
