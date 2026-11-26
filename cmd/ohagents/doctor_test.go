package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
)

func TestDoctorReportsReadinessNotAuthentication(t *testing.T) {
	cfg := config.DefaultConfig()
	disabled := false
	cfg.Agents[2].Enabled = &disabled
	var out bytes.Buffer
	calls := 0
	err := diagnose(cfg, &out, func(a config.AgentConfig) error {
		calls++
		if a.ID == "codex" {
			return errors.New("missing executable")
		}
		return nil
	})
	if err == nil || calls != 2 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
	for _, s := range []string{"authentication is not checked", "No provider prompts", "Orchestrator: leader", "MCP: [ready]", "[ready] leader", "[unavailable] codex", "[disabled] agy"} {
		if !strings.Contains(out.String(), s) {
			t.Fatalf("missing %q: %s", s, out.String())
		}
	}
}

func TestDoctorJSONAndClientDetection(t *testing.T) {
	home := t.TempDir()
	claudePath := filepath.Join(home, ".claude.json")
	if err := os.WriteFile(claudePath, []byte(`{"mcpServers":{"ohagents":{"command":"ohagents","args":["mcp","serve"]}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultConfig()
	cfg.Project.Root = t.TempDir()
	cfg.Rules.General = []string{"Keep changes small."}
	cfg.Rules.Tools = []config.ToolRule{{Name: "missing-cli", Command: "nonexistent-cli-abc", Rule: "test"}}

	var out bytes.Buffer
	err := diagnoseWithEnv(cfg, &out, true, doctorEnv{
		checkAgent: func(config.AgentConfig) error { return nil },
		lookPath: func(name string) (string, error) {
			if name == "ohagents" {
				return "/usr/local/bin/ohagents", nil
			}
			return "", errors.New("not found")
		},
		homeDir:  home,
		checkHub: func(string) (string, string, error) { return "available", "port free", nil },
		checkMCP: func() (int, error) { return 8, nil },
	})
	if err != nil {
		t.Fatalf("expected healthy report, got %v", err)
	}
	var report doctorReport
	if err := json.Unmarshal(out.Bytes(), &report); err != nil {
		t.Fatalf("invalid json report: %v\n%s", err, out.String())
	}
	if !report.Healthy || !report.MCPReady || report.MCPTools != 8 || !report.BinaryInPath || report.GeneralRules != 1 {
		t.Fatalf("unexpected report: %+v", report)
	}
	foundClaude := false
	for _, c := range report.Clients {
		if c.ID == "claude" && c.Registered {
			foundClaude = true
		}
	}
	if !foundClaude {
		t.Fatalf("expected claude registered in report: %+v", report.Clients)
	}
	if len(report.Tools) != 1 || report.Tools[0].Status != "missing" {
		t.Fatalf("expected missing optional tool status: %+v", report.Tools)
	}
}
