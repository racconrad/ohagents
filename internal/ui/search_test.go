package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
)

func TestSearchPickerCreationAndFiltering(t *testing.T) {
	messages := []hub.ChatMessage{
		{ID: "m1", Text: "Hello world from user", Kind: "user", Sender: "user"},
		{ID: "m2", Text: "Task completed successfully with tests", AgentID: "vulcan", Kind: "chat", Sender: "worker"},
		{ID: "m3", Text: "Error: build failed due to syntax error", AgentID: "sentinel", Kind: "chat", Sender: "worker"},
	}

	p := searchPicker(messages, "")
	if p == nil || p.kind != "search" {
		t.Fatalf("expected search picker, got %+v", p)
	}
	if len(p.items) != 3 {
		t.Fatalf("expected 3 items, got %d", len(p.items))
	}

	// Filter with single term
	p.filter = "vulcan"
	visible := p.visible()
	if len(visible) != 1 || !strings.Contains(visible[0].label, "vulcan") {
		t.Fatalf("expected 1 vulcan item, got %+v", visible)
	}

	// Filter with multi-word term across label and value
	p.filter = "sentinel syntax"
	visible = p.visible()
	if len(visible) != 1 || !strings.Contains(visible[0].value, "syntax error") {
		t.Fatalf("expected 1 sentinel syntax item, got %+v", visible)
	}

	// Filter matching nothing
	p.filter = "nonexistent xyz"
	if len(p.visible()) != 0 {
		t.Fatalf("expected 0 items, got %d", len(p.visible()))
	}
}

func TestSearchSlashCommandAndShortcut(t *testing.T) {
	m := NewDashboardModel("http://localhost:8080")
	m.chatHistory = []hub.ChatMessage{
		{ID: "m1", Text: "First prompt", Kind: "user", Sender: "user"},
		{ID: "m2", Text: "Orchestrator answer", AgentID: "forge", Kind: "chat", Sender: "orchestrator"},
	}

	// 1. /search slash command
	handled, cmd := m.handleSlashCommand("/search answer")
	if !handled || cmd != nil {
		t.Fatalf("expected /search handled without cmd, got handled=%v, cmd=%v", handled, cmd)
	}
	if m.picker == nil || m.picker.kind != "search" {
		t.Fatalf("expected search picker open, got %+v", m.picker)
	}
	if m.picker.filter != "answer" {
		t.Fatalf("expected filter 'answer', got %q", m.picker.filter)
	}
	visible := m.picker.visible()
	if len(visible) != 1 || !strings.Contains(visible[0].value, "Orchestrator answer") {
		t.Fatalf("expected 1 matched item, got %+v", visible)
	}

	// Close picker
	m.picker = nil

	// 2. Ctrl+F keypress
	updatedModel, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlF})
	_ = cmd
	m2, ok := updatedModel.(DashboardModel)
	if !ok {
		t.Fatalf("expected DashboardModel")
	}
	if m2.picker == nil || m2.picker.kind != "search" {
		t.Fatalf("expected search picker open after Ctrl+F, got %+v", m2.picker)
	}

	// 3. Selection in search picker copies text
	closed, chosen := m2.picker.key(tea.KeyMsg{Type: tea.KeyEnter})
	if !closed || chosen == nil {
		t.Fatalf("expected picker closed with chosen item")
	}
	cmd = m2.pickerKey(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatalf("expected copy cmd on selection")
	}
}
