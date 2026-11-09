package ui

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/hub"
)

func TestDirectChatCommandAndEscape(t *testing.T) {
	m := operationalDashboard()
	m.handleSlashCommand("/chat codex")
	if got := m.chatTitle(); got != "Agent Chat -> codex (user-model) [Esc: volver al orquestador]" {
		t.Fatalf("wrong chat title: %s", got)
	}
	m.textInput.SetValue("keep this draft")
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(DashboardModel)
	if cmd != nil || !strings.Contains(m.chatTitle(), "leader") || m.textInput.Value() != "keep this draft" {
		t.Fatal("Escape did not return to leader while preserving draft")
	}
	m.handleSlashCommand("/chat missing")
	if m.err == nil || strings.Contains(m.chatTitle(), "missing") {
		t.Fatal("unknown agent accepted")
	}
}

func TestDirectChatDispatch(t *testing.T) {
	m := operationalDashboard()
	m.handleSlashCommand("/chat codex")
	var path string
	var body map[string]string
	installActionTransport(t, func(r *http.Request) { path = r.URL.Path; _ = json.NewDecoder(r.Body).Decode(&body) })
	m.textInput.SetValue("inspect the parser")
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("missing dispatch")
	}
	msg := cmd()
	if _, ok := msg.(chatSentMsg); !ok {
		t.Fatalf("dispatch result: %T", msg)
	}
	if path != "/delegate" || body["to"] != "codex" || body["from"] != "user" || body["task"] != "inspect the parser" {
		t.Fatalf("wrong dispatch: %s %v", path, body)
	}
	next, _ = next.Update(msg)
	if next.(DashboardModel).sending {
		t.Fatal("sending state leaked")
	}
}

func TestDirectChatHistoryIsolation(t *testing.T) {
	m := operationalDashboard()
	m.handleSlashCommand("/chat codex")
	m.chatHistory = append(m.chatHistory, hub.ChatMessage{Kind: "chat", AgentID: "codex", Text: "worker response"})
	m.tasks = append(m.tasks, hub.TaskRecord{To: "codex", Task: "worker request", Output: "task output", Error: "task error"})
	content := ansi.Strip(m.historyContent())
	for _, want := range []string{"worker response", "worker request", "task output", "task error"} {
		if !strings.Contains(content, want) {
			t.Fatalf("missing %q: %s", want, content)
		}
	}
	if strings.Contains(content, "I will inspect") {
		t.Fatal("orchestrator conversation leaked into direct chat")
	}
}

func TestSidebarTabsAndModelBadges(t *testing.T) {
	m := operationalDashboard()
	rows := strings.Split(ansi.Strip(m.tabs()), "\n")
	if len(rows) != 2 || rows[0] != "[1 Agents]  [5 SubChat]  [6 Usage]" || rows[1] != "[2 Tasks]  [3 Fases]  [4 Worktrees]" {
		t.Fatalf("incorrect tabs: %q", rows)
	}
	for _, row := range [][]string{m.indicatorRow(m.agents[1], 80), m.agentRow(m.agents[1], 80)} {
		if !strings.Contains(ansi.Strip(row[0]), "codex (user-model)") {
			t.Fatalf("model not next to name: %q", row)
		}
	}
}

func TestTargetBadgeAboveInputAndDedicatedMascot(t *testing.T) {
	m := operationalDashboard()
	m.agents[1].Status = "IDLE"
	m.textInput.SetValue("INPUT_MARKER")
	m.refreshViews()
	view := strings.Split(ansi.Strip(m.View()), "\n")
	if strings.Contains(view[0], "Orchestrator") || strings.Contains(view[0], `/\_/\`) {
		t.Fatalf("top title still contains target or mascot: %s", view[0])
	}
	if !strings.Contains(view[1], `/\_/\`) || !strings.Contains(view[2], "o.o") {
		t.Fatalf("mascot does not have dedicated rows: %q", view[:3])
	}
	footer := strings.Split(ansi.Strip(m.chatFooter(m.layout())), "\n")
	for i, line := range footer {
		if strings.Contains(line, "INPUT_MARKER") && (i == 0 || !strings.Contains(footer[i-1], "Orchestrator: leader") || !strings.Contains(footer[i-1], "sonnet") || !strings.Contains(footer[i-1], "effort")) {
			t.Fatalf("missing target badge immediately above input: %q", footer)
		}
	}
}
