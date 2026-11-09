package ui

import (
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
)

func TestDualChannelFiltering(t *testing.T) {
	m := DashboardModel{
		activeLeaderID: "leader",
		chatScope:      "direct",
		chatHistory: []hub.ChatMessage{
			{ID: "1", Sender: "user", Text: "Hello leader", Kind: "user", Channel: "direct", CreatedAt: time.Now()},
			{ID: "2", Sender: "orchestrator", AgentID: "leader", Text: "Hello user", Kind: "final", Channel: "direct", CreatedAt: time.Now()},
			{ID: "3", Sender: "worker", AgentID: "vulcan", Text: "Running database migrations", Kind: "flow", Channel: "team", CreatedAt: time.Now()},
			{ID: "4", Sender: "worker", AgentID: "sentinel", Text: "Tests passed: 100%", Kind: "telemetry", Channel: "team", CreatedAt: time.Now()},
		},
	}

	// In "direct" mode, only direct conversation should be returned
	directMsgs := m.conversationHistory()
	if len(directMsgs) != 2 {
		t.Fatalf("expected 2 direct messages, got %d", len(directMsgs))
	}
	for _, msg := range directMsgs {
		if msg.Channel == "team" {
			t.Fatalf("unexpected team message in direct scope: %+v", msg)
		}
	}

	// In "team" mode, all messages should be visible
	m.chatScope = "team"
	teamMsgs := m.conversationHistory()
	if len(teamMsgs) != 4 {
		t.Fatalf("expected 4 messages in team scope, got %d", len(teamMsgs))
	}
}

func TestChannelToggleF6(t *testing.T) {
	m := DashboardModel{
		chatScope: "direct",
	}

	// Press F6 to toggle to team
	handled, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyF6})
	if !handled || m.chatScope != "team" {
		t.Fatalf("expected chatScope=team after F6, got handled=%v chatScope=%s", handled, m.chatScope)
	}

	// Press F6 again to toggle back to direct
	handled, _ = m.handleKey(tea.KeyMsg{Type: tea.KeyF6})
	if !handled || m.chatScope != "direct" {
		t.Fatalf("expected chatScope=direct after second F6, got handled=%v chatScope=%s", handled, m.chatScope)
	}
}

func TestChannelSlashCommands(t *testing.T) {
	m := DashboardModel{
		chatScope: "direct",
	}

	handled, _ := m.handleSlashCommand("/team")
	if !handled || m.chatScope != "team" {
		t.Fatalf("expected chatScope=team after /team, got handled=%v scope=%s", handled, m.chatScope)
	}

	handled, _ = m.handleSlashCommand("/direct")
	if !handled || m.chatScope != "direct" {
		t.Fatalf("expected chatScope=direct after /direct, got handled=%v scope=%s", handled, m.chatScope)
	}

	handled, _ = m.handleSlashCommand("/channel team")
	if !handled || m.chatScope != "team" {
		t.Fatalf("expected chatScope=team after /channel team, got handled=%v scope=%s", handled, m.chatScope)
	}
}
