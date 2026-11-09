package ui

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/hub"
	"github.com/racconrad/ohagents/internal/usage"
)

func indicatorModel() DashboardModel {
	m := DashboardModel{width: 100, height: 24, isLoaded: true, connected: true, activeLeaderID: "lead", activeLeaderModel: "gpt-x", sidebarFocused: true, selectedAgentID: "w",
		agents: []*hub.AgentState{
			{ID: "lead", Name: "Forge", App: "codex", Status: "IDLE", Model: "gpt-x"},
			{ID: "w", Name: "Scout", App: "claude", Status: "WORKING", Model: "opus", EffortOverride: "high", TokensUsed: 12300, TokenLimit: 150000},
		},
		tasks:         []hub.TaskRecord{{ID: "t1", To: "w", Status: "completed", Task: "T", Output: "SECRET TASK OUTPUT", Skills: []string{"caveman"}, MCP: []string{"engram"}}},
		providerUsage: []usage.Snapshot{{Provider: "claude", Windows: []usage.Window{{Label: "5h", Percent: 2}, {Label: "7d", Percent: 29}}}},
	}
	m.refreshViews()
	return m
}

func TestAgentsPanelIsAGaugeBoardWithoutTaskOutput(t *testing.T) {
	m := indicatorModel()
	view := ansi.Strip(m.View())
	for _, want := range []string{"Forge", "Scout", "high", "12.3k", "󰒓2", "API usage", "claude  5h 2% │ 7d 29%", "Chat → Forge (codex) · gpt-x · effort auto"} {
		if !strings.Contains(view, want) {
			t.Fatalf("missing %q in:\n%s", want, view)
		}
	}
	if strings.Contains(view, "SECRET TASK OUTPUT") {
		t.Fatal("the gauge board must not repeat task output")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'i'}})
	if !next.(DashboardModel).inspect {
		t.Fatal("i must switch to the detailed view")
	}
}

func TestEffortKeysCycleThroughTheHub(t *testing.T) {
	var sent []map[string]any
	installActionTransport(t, func(r *http.Request) {
		var payload map[string]any
		_ = json.NewDecoder(r.Body).Decode(&payload)
		sent = append(sent, payload)
	})
	m := indicatorModel()
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'e'}})
	_ = cmd()
	m.sidebarFocused = false
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyF5})
	_ = cmd()
	if len(sent) != 2 || sent[0]["agent_id"] != "w" || sent[0]["effort"] != "xhigh" || sent[1]["agent_id"] != "lead" || sent[1]["effort"] != "low" {
		t.Fatalf("unexpected effort updates: %v", sent)
	}
	if nextEffort("max") != "auto" || nextEffort("") != "low" {
		t.Fatal("effort cycle is wrong")
	}
}

func TestChatNamesWhoAnswersAndShowsRouting(t *testing.T) {
	messages := []hub.ChatMessage{
		{Kind: "route", AgentID: "lead", Text: "task-1 -> w · opus · effort high · reason"},
		{Kind: "final", AgentID: "w", Text: "done"},
	}
	text := ansi.Strip(renderChatHistory(messages, 80, "", -1, map[string]string{"w": "Scout · worker"}))
	if !strings.Contains(text, "↳ task-1 -> w · opus · effort high") || !strings.Contains(text, "Scout · worker") {
		t.Fatalf("routing or sender label missing:\n%s", text)
	}
}
