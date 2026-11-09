package hub

import (
	"context"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
)

func TestChatKeywordRunsOnTheIntegrationAgent(t *testing.T) {
	var ranOn string
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		ranOn = req.Agent.ID
		return provider.Result{Output: "3 projects changed", UsageKnown: true}, nil
	})
	if w := addAgent(s, `{"id":"notes","app":"codex","kind":"notes"}`); w.Code != 201 {
		t.Fatalf("add failed: %d", w.Code)
	}
	s.cfg.Orchestrator.Integrations = []config.Integration{{Keywords: []string{"obsidian"}, Agent: "notes"}}
	if id, ok := s.integrationFor("¿Qué proyectos de Obsidian tienen cambios?"); !ok || id != "notes" {
		t.Fatalf("keyword not matched: %q %v", id, ok)
	}
	if _, ok := s.integrationFor("explain goroutines"); ok {
		t.Fatal("unrelated message matched")
	}
	if err := s.startChat("qué proyectos de obsidian tienen cambios"); err != nil {
		t.Fatal(err)
	}
	s.mu.RLock()
	task := s.tasks[len(s.tasks)-1]
	s.mu.RUnlock()
	waitTask(t, s, task.ID)
	if ranOn != "notes" {
		t.Fatalf("ran on %q, want notes", ranOn)
	}
}

func TestConfigRejectsIntegrationWithUnknownAgent(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Orchestrator.Integrations = []config.Integration{{Keywords: []string{"x"}, Agent: "ghost"}}
	if err := cfg.Validate(); err == nil {
		t.Fatal("unknown integration agent accepted")
	}
}
