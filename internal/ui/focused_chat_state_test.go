package ui

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
)

func TestDirectChatBackWhileOffline(t *testing.T) {
	m := operationalDashboard()
	m.handleSlashCommand("/chat codex")
	m.connected = false
	m.textInput.SetValue("/back")
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if next.(DashboardModel).focusedChatAgentID != "" {
		t.Fatal("/back must work without a hub connection")
	}
}

func TestDirectChatEscapeClosesDropdownBeforeChat(t *testing.T) {
	m := operationalDashboard()
	m.handleSlashCommand("/chat codex")
	m.dropdown = &autocompleteDropdown{active: true, items: []pickItem{{label: "one"}}}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(DashboardModel)
	if m.dropdown != nil || m.focusedChatAgentID != "codex" {
		t.Fatal("Escape did not close dropdown before leaving direct chat")
	}
}

func TestDirectChatFailureRestoresDraft(t *testing.T) {
	m := operationalDashboard()
	m.handleSlashCommand("/chat codex")
	m.textInput.SetValue("retry this message")
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	next, _ = next.Update(errors.New("dispatch failed"))
	m = next.(DashboardModel)
	if m.sending || m.textInput.Value() != "retry this message" || m.focusedChatAgentID != "codex" {
		t.Fatal("failed direct dispatch lost draft or target")
	}
}

func TestDirectChatCopyAndTypingAreScoped(t *testing.T) {
	m := operationalDashboard()
	m.handleSlashCommand("/chat agy")
	m.tasks = append(m.tasks, hub.TaskRecord{To: "agy", Task: "review request", Output: "review result"})
	if strings.Contains(m.transcript(), "auth parser") || strings.Contains(m.typingLines(), "codex") {
		t.Fatal("another agent leaked into transcript or typing indicator")
	}
	message, ok := m.selectedMessage()
	if !ok || message.Text != "review result" {
		t.Fatalf("copy selected wrong response: %+v", message)
	}
}

func TestHeaderHeightMatchesRenderedRows(t *testing.T) {
	for _, width := range []int{30, 48, 90, 140} {
		m := operationalDashboard()
		m.width = width
		for _, err := range []error{nil, errors.New("test failure")} {
			m.err = err
			layout := m.layout()
			rows := strings.Split(strings.Join(m.headerLines(layout.compact), "\n"), "\n")
			if layout.top != len(rows) {
				t.Fatalf("width %d: top %d does not match %d header rows", width, layout.top, len(rows))
			}
		}
	}
}
