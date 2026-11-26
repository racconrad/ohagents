package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/safefile"
)

const providersYAML = `# team config
orchestrator:
    enabled: true
    agent_id: leader
    model: opus
    max_parallel: 2
    max_steps: 6
agents:
    # the boss
    - id: leader
      title: Leader
      role: leader
      app: claude
      command: claude
      model: sonnet
      models:
        - id: sonnet
          tier: medium
        - id: opus
          tier: high
    - id: codex
      title: Codex
      role: worker
      app: codex
      command: codex
      model: default
    - id: local
      title: Local
      role: worker
      app: custom
      command: ollama
      enabled: false
`

func writeProviders(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	safefile.Reset()
	t.Cleanup(safefile.Reset)
	path := filepath.Join(t.TempDir(), "agents.yaml")
	if err := os.WriteFile(path, []byte(providersYAML), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func only(ids ...string) func(string, bool) bool {
	return func(app string, _ bool) bool { return slices.Contains(ids, app) }
}

func TestUpdateProvidersRepointsOrchestrator(t *testing.T) {
	path := writeProviders(t)

	notes, err := UpdateProviders(path, only("codex"), nil)
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(notes, "\n")
	if !strings.Contains(joined, `re-pointed from "leader" to "codex"`) || !strings.Contains(joined, `"codex" promoted to leader`) {
		t.Fatalf("notes = %v", notes)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Orchestrator.AgentID != "codex" || cfg.Orchestrator.Model != "default" {
		t.Fatalf("orchestrator = %+v", cfg.Orchestrator)
	}
	states, err := ProviderStates(path)
	if err != nil {
		t.Fatal(err)
	}
	if states["claude"] || !states["codex"] {
		t.Fatalf("states = %v", states)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "# the boss") || !strings.Contains(string(data), "# team config") {
		t.Fatalf("comments lost:\n%s", data)
	}
}

func TestUpdateProvidersRefusesDisablingAll(t *testing.T) {
	path := writeProviders(t)
	before, _ := os.ReadFile(path)

	_, err := UpdateProviders(path, only(), nil)
	if err == nil || !strings.Contains(err.Error(), "refusing to disable every provider") {
		t.Fatalf("err = %v", err)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("file changed after refused update")
	}
}

func TestUpdateProvidersNoopAndAddTemplate(t *testing.T) {
	path := writeProviders(t)
	if _, err := UpdateProviders(path, only("claude", "codex"), nil); err != nil {
		t.Fatal(err)
	}
	first, _ := os.ReadFile(path)
	if _, err := UpdateProviders(path, only("claude", "codex"), nil); err != nil {
		t.Fatal(err)
	}
	second, _ := os.ReadFile(path)
	if string(first) != string(second) {
		t.Fatal("second identical update changed the file")
	}
	j := safefile.Journal()
	if last := j[len(j)-1]; last.Action != safefile.Unchanged {
		t.Fatalf("journal = %+v", j)
	}

	notes, err := UpdateProviders(path, func(app string, cur bool) bool { return cur || app == "opencode" }, []string{"opencode"})
	if err != nil {
		t.Fatal(err)
	}
	if len(notes) != 1 || !strings.Contains(notes[0], `added default opencode agent "opencode"`) {
		t.Fatalf("notes = %v", notes)
	}
	states, _ := ProviderStates(path)
	if !states["opencode"] || !states["claude"] {
		t.Fatalf("states = %v", states)
	}
}
