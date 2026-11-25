package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRulesForAgentAndFormatting(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Rules = RulesConfig{
		General: []string{"Keep diffs minimal and verified."},
		Tools: []ToolRule{
			{Name: "engram", Command: "engram", Rule: "Save architectural decisions to engram."},
			{Name: "codegraph", Command: "codegraph", File: ".codegraph", Rule: "Use codegraph before broad grep.", Agents: []string{"agy"}},
			{Name: "linter", Command: "golangci-lint", Rule: "Run linter before finishing.", Agents: []string{"codex"}},
		},
	}
	cfg.Agents[1].Rules = []string{"Write focused unit tests for every fix."}
	cfg.Agents[1].Tools = []string{"codegraph"} // explicitly opt codex into codegraph

	gen, tools, agentRules := cfg.RulesForAgent("codex")
	if len(gen) != 1 || len(agentRules) != 1 || len(tools) != 3 {
		t.Fatalf("unexpected codex rules: gen=%v tools=%v agent=%v", gen, tools, agentRules)
	}

	formatted := cfg.FormatRulesForAgent("codex")
	for _, want := range []string{"Keep diffs minimal", "[engram]", "[codegraph]", "[linter]", "Write focused unit tests"} {
		if !strings.Contains(formatted, want) {
			t.Errorf("expected %q in formatted rules:\n%s", want, formatted)
		}
	}

	// leader gets general + engram (global), NOT codegraph or linter
	_, leaderTools, _ := cfg.RulesForAgent("leader")
	if len(leaderTools) != 1 || leaderTools[0].Name != "engram" {
		t.Fatalf("unexpected leader tools: %+v", leaderTools)
	}
}

func TestSaveRulesAndUpdateAgentPersist(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "agents.yaml")
	cfg := DefaultConfig()
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	rules := RulesConfig{
		General: []string{"Run go test ./..."},
		Tools:   []ToolRule{{Name: "codegraph", Command: "codegraph", Rule: "Explore symbols first", Agents: []string{"agy"}}},
	}
	if err := SaveRules(path, rules); err != nil {
		t.Fatal(err)
	}
	updated := cfg.Agents[1]
	updated.Rules = []string{"Prefer stdlib"}
	updated.Tools = []string{"codegraph"}
	if err := UpdateAgent(path, updated); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded.Rules.General) != 1 || len(reloaded.Rules.Tools) != 1 || reloaded.Rules.Tools[0].Name != "codegraph" {
		t.Fatalf("rules did not persist: %+v", reloaded.Rules)
	}
	if len(reloaded.Agents[1].Rules) != 1 || reloaded.Agents[1].Rules[0] != "Prefer stdlib" || len(reloaded.Agents[1].Tools) != 1 {
		t.Fatalf("agent rules did not persist: %+v", reloaded.Agents[1])
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
