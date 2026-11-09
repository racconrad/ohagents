package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAppendAgentKeepsFileAndLoads(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "agents.yaml")
	base := "# my setup\norchestrator:\n  enabled: true\n  agent_id: leader\n  model: sonnet\n  max_parallel: 2\n  max_steps: 6\nagents:\n  - id: leader\n    title: Lead\n    role: leader\n    app: claude\n    command: claude\n    model: sonnet\n"
	if err := os.WriteFile(path, []byte(base), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := AppendAgent(path, AgentConfig{ID: "rev", Title: "Reviewer", Role: "worker", App: "codex", Command: "codex", Model: "default", Kind: "reviewer", Priority: 2, Tasks: []string{"review"}}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "# my setup") {
		t.Fatalf("comment lost:\n%s", data)
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Agents) != 2 || cfg.Agents[1].ID != "rev" || cfg.Agents[1].Kind != "reviewer" || cfg.Agents[1].Priority != 2 || cfg.Source != path {
		t.Fatalf("agent not persisted: %+v source=%q", cfg.Agents, cfg.Source)
	}
}

func TestSaveOrchestratorUpdatesOnlyThoseKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agents.yaml")
	if err := os.WriteFile(path, []byte("orchestrator:\n    agent_id: leader\n    model: opus\n    max_steps: 6\nagents: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SaveOrchestrator(path, "codex", "gpt-6.1-sol"); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	for _, want := range []string{"agent_id: codex", "model: gpt-6.1-sol", "max_steps: 6"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("missing %q in:\n%s", want, data)
		}
	}
}
