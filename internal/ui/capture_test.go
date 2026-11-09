package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/hub"
)

func TestRenderCapture(t *testing.T) {
	directory := os.Getenv("KAGENTS_RENDER_DIR")
	if directory == "" {
		t.Skip("set KAGENTS_RENDER_DIR to export terminal render fixtures")
	}
	for _, size := range [][2]int{{90, 35}, {140, 40}} {
		m := operationalDashboard()
		m.selectedAgentID = "codex"
		m.sidebarFocused = true
		m.textInput.Blur()
		next, _ := m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
		view := next.(DashboardModel).View()
		path := filepath.Join(directory, fmt.Sprintf("kagents-ui-%d.txt", size[0]))
		if err := os.WriteFile(path, []byte(ansi.Strip(view)+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLargeFleetSelectionStaysVisible(t *testing.T) {
	m := operationalDashboard()
	m.agents = nil
	for index := 0; index < 15; index++ {
		m.agents = append(m.agents, &hub.AgentState{ID: fmt.Sprintf("agent-%02d", index), Status: "IDLE", Connection: "cli_ready"})
	}
	m.sidebarFocused = true
	m.selectedAgentID = m.agents[0].ID
	m.textInput.Blur()
	for index := 0; index < 12; index++ {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
		m = next.(DashboardModel)
	}
	if m.selectedAgentID != "agent-12" || !strings.Contains(m.View(), "> agent-12") {
		t.Fatal("large fleet selection scrolled out of view")
	}
	selected := m.selectedAgentID
	m.agents[0], m.agents[12] = m.agents[12], m.agents[0]
	m.refreshViews()
	if m.selectedAgentID != selected {
		t.Fatal("agent reorder changed selection")
	}
	next, _ := m.Update(statusResponseMsg{Agents: []*hub.AgentState{{ID: "replacement"}}})
	if next.(DashboardModel).selectedAgentID != "replacement" {
		t.Fatal("deleted selection did not fall back to remaining agent")
	}
}

func TestProviderTextCannotControlTerminal(t *testing.T) {
	text := "done\x1b[2J\x1b]0;spoofed title\a\x1b[31m red\x1b[0m\ttext\x00"
	clean := safeText(text)
	if strings.ContainsAny(clean, "\x1b\x00\a\t") {
		t.Fatalf("terminal control survived: %q", clean)
	}
	if !strings.Contains(clean, "done") || !strings.Contains(clean, "red") {
		t.Fatalf("safe content lost: %q", clean)
	}
}

func TestConversationKindsAndTerminalSafety(t *testing.T) {
	messages := []hub.ChatMessage{{Kind: "user", Sender: "user", Text: "hello"}, {Kind: "planning", Text: `{"steps":[]}`}, {Kind: "telemetry", Text: "PID 123 running"}, {Kind: "final", Text: "Finished\x1b[2J"}}
	content := renderChatHistory(messages, 80, "", -1, nil)
	if strings.Contains(content, "steps") || strings.Contains(content, "PID") || strings.Contains(content, "\x1b") {
		t.Fatalf("unsafe telemetry leaked into conversation: %q", content)
	}
	if !strings.Contains(content, "Finished") {
		t.Fatal("final answer missing")
	}
}
