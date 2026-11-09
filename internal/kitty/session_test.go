package kitty

import (
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
)

func TestGenerateSession(t *testing.T) {
	cfg := config.DefaultConfig()
	session, err := GenerateSession(cfg)
	if err != nil {
		t.Fatalf("GenerateSession error: %v", err)
	}

	t.Logf("Session content:\n%s", session)

	if !strings.Contains(session, "layout splits") {
		t.Errorf("expected layout splits in session")
	}

	if !strings.Contains(session, "vsplit") {
		t.Errorf("expected vertical split for second agent")
	}

	if !strings.Contains(session, "hsplit") {
		t.Errorf("expected horizontal split for third agent")
	}

	if !strings.Contains(session, "AGENT_ID") {
		t.Errorf("expected AGENT_ID export for codex")
	}
}

func TestSessionMonitorsInsteadOfLaunchingInteractiveProviders(t *testing.T) {
	cfg := config.DefaultConfig()
	session, err := GenerateSession(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(session, "watch --agent") {
		t.Fatal("session does not monitor hub-owned execution")
	}
	if strings.Contains(session, "exec claude") {
		t.Fatal("interactive provider would consume injected shell commands")
	}
}
func TestSessionRejectsControlCharacters(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents[0].Title = "unsafe\nlaunch sh"
	if _, err := GenerateSession(cfg); err == nil {
		t.Fatal("session command injection accepted")
	}
}

func TestSessionPutsTheOrchestratorInTheFirstPane(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Orchestrator.AgentID = "lead"
	cfg.Agents = []config.AgentConfig{{ID: "worker", Title: "W", Role: "worker"}, {ID: "lead", Title: "L", Role: "leader"}}
	content, err := GenerateSession(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Index(content, "--agent lead") > strings.Index(content, "--agent worker") {
		t.Fatalf("orchestrator is not first:\n%s", content)
	}
}

func TestSessionPutsDashboardLeftAndStacksAgentsEvenly(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Kitty.ShowDashboardPane = true
	cfg.Kitty.Socket = "/run/user/1000/kagents.sock"
	cfg.Orchestrator.AgentID = "a"
	cfg.Agents = []config.AgentConfig{{ID: "a", Title: "A"}, {ID: "b", Title: "B"}, {ID: "c", Title: "C"}}
	content, err := GenerateSession(cfg)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(content), "\n")
	var launches []string
	for _, l := range lines {
		if strings.HasPrefix(l, "launch") {
			launches = append(launches, l)
		}
	}
	if len(launches) != 4 || !strings.Contains(launches[0], "ui --hub") || !strings.Contains(launches[0], "KAGENTS_CLOSE_KITTY=unix:/run/user/1000/kagents.sock") {
		t.Fatalf("dashboard must be first and close the session on exit:\n%s", content)
	}
	for i, want := range []string{"--location=vsplit --bias=42", "--location=hsplit --bias=67", "--location=hsplit --bias=50"} {
		if !strings.Contains(launches[i+1], want) {
			t.Fatalf("pane %d: want %q in %q", i+1, want, launches[i+1])
		}
	}
}

func TestGenerateSessionFocusMode(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Kitty.Layout = "focus"
	cfg.Kitty.ShowDashboardPane = true
	cfg.Agents = []config.AgentConfig{{ID: "a", Title: "A"}, {ID: "b", Title: "B"}}
	content, err := GenerateSession(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(content, "ui --hub") {
		t.Fatalf("expected ui dashboard in focus session:\n%s", content)
	}
	if strings.Contains(content, "watch --agent") {
		t.Fatalf("focus mode must NOT generate agent watch splits:\n%s", content)
	}
}
