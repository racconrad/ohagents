package ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
)

func operationalDashboard() DashboardModel {
	m := NewDashboardModel("http://hub.test")
	next, _ := m.Update(tea.WindowSizeMsg{Width: 90, Height: 28})
	next, _ = next.Update(statusResponseMsg{ActiveLeaderID: "leader", ActiveLeaderModel: "sonnet", KittyConnected: true, UsageKnown: true, MaxTokens: 250000, TotalTokens: 120, ReservedTokens: 2000, Agents: []*hub.AgentState{
		{ID: "leader", Title: "Lead", Model: "sonnet", Status: "IDLE", Connection: "cli_ready", UsageKnown: true},
		{ID: "codex", Title: "Code worker", Model: "user-model", Status: "WORKING", Connection: "cli_ready", ActiveTaskID: "task-code", PID: 1234, ProcessState: "running", TokensUsed: 120, TokenLimit: 75000, TaskStartTime: time.Now().Add(-100 * time.Second), ReservedTokens: 2000, UsageKnown: true, LastActivityAt: time.Now().Add(-95 * time.Second), Attention: true},
		{ID: "agy", Title: "Review worker", Model: "default", Status: "IDLE", Connection: "cli_ready", UsageKnown: true},
	}, Tasks: []hub.TaskRecord{{ID: "task-code", To: "codex", Task: "Fix the auth parser", Status: "running", PID: 1234, LiveOutput: "Checking parser inputs", OutputBytes: 22}}, ChatHistory: []hub.ChatMessage{{Kind: "user", Sender: "user", Text: "Fix the auth parser"}, {Kind: "chat", Sender: "orchestrator", Text: "I will inspect the parser and its tests."}}})
	return next.(DashboardModel)
}

func TestMouseSelectsAgentWithoutPromotingIt(t *testing.T) {
	m := operationalDashboard()
	layout := m.layout()
	next, _ := m.Update(tea.MouseMsg{X: 3, Y: layout.top + 5, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	m = next.(DashboardModel)
	if m.selectedAgentID != "codex" || !m.sidebarFocused || m.textInput.Focused() {
		t.Fatalf("mouse selection failed: selected=%s sidebar=%v", m.selectedAgentID, m.sidebarFocused)
	}
	if m.activeLeaderID != "leader" {
		t.Fatal("selecting a worker promoted it")
	}
	details := m.agentDetails()
	for _, expected := range []string{"1234", "running", "120", "2000", "75000", "Elapsed:", "Quiet run", "Checking parser inputs"} {
		if !strings.Contains(details, expected) {
			t.Fatalf("missing selected task detail %q: %s", expected, details)
		}
	}
}

func TestSidebarEnterOpensDirectChat(t *testing.T) {
	m := operationalDashboard()
	m.sidebarFocused = true
	m.selectedAgentID = "codex"
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(DashboardModel)
	if cmd == nil || m.focusedChatAgentID != "codex" || m.activeLeaderID != "leader" || m.sidebarFocused || !m.textInput.Focused() {
		t.Fatal("sidebar Enter did not open worker chat without promoting it")
	}
}

func TestCancellationRequiresConfirmation(t *testing.T) {
	m := operationalDashboard()
	m.sidebarFocused = true
	m.selectedAgentID = "codex"
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyCtrlX})
	m = next.(DashboardModel)
	if cmd != nil || m.cancelTaskID != "task-code" {
		t.Fatal("cancellation ran before confirmation")
	}
	if !strings.Contains(m.View(), "Cancel this task?") {
		t.Fatal("confirmation is not visible")
	}
	next, cmd = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	if cmd != nil || next.(DashboardModel).cancelTaskID != "" {
		t.Fatal("rejecting confirmation did not keep the task running")
	}
	var endpoint string
	var payload map[string]string
	installActionTransport(t, func(r *http.Request) { endpoint = r.URL.Path; _ = json.NewDecoder(r.Body).Decode(&payload) })
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyCtrlX})
	next, cmd = next.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if cmd == nil {
		t.Fatal("confirmed cancellation command missing")
	}
	_ = cmd()
	if endpoint != "/tasks/cancel" || payload["task_id"] != "task-code" {
		t.Fatalf("wrong task canceled: %s %v", endpoint, payload)
	}
}

func TestStatusRefreshPreservesConversationScroll(t *testing.T) {
	m := operationalDashboard()
	for index := 0; index < 60; index++ {
		m.chatHistory = append(m.chatHistory, hub.ChatMessage{Kind: "chat", Text: fmt.Sprintf("Message %d", index)})
	}
	m.refreshViews()
	m.viewport.GotoBottom()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyPgUp})
	m = next.(DashboardModel)
	offset := m.viewport.YOffset
	next, _ = m.Update(statusResponseMsg{Agents: m.agents, ChatHistory: append(m.chatHistory, hub.ChatMessage{Kind: "final", Text: "New answer"})})
	if next.(DashboardModel).viewport.YOffset != offset {
		t.Fatal("status polling scrolled the conversation to the bottom")
	}
}

func TestDraftClearsOnSendAndReturnsOnFailure(t *testing.T) {
	m := operationalDashboard()
	m.textInput.SetValue("fix auth")
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = next.(DashboardModel)
	if m.textInput.Value() != "" || !m.sending || cmd == nil {
		t.Fatal("input must clear as soon as the message is sent")
	}
	next, _ = m.Update(errors.New("hub rejected message"))
	if next.(DashboardModel).textInput.Value() != "fix auth" {
		t.Fatal("rejected message was lost")
	}
	next, _ = m.Update(chatSentMsg{Text: "fix auth"})
	if next.(DashboardModel).sending || next.(DashboardModel).textInput.Value() != "" {
		t.Fatal("acknowledged message left state behind")
	}
}

func TestOperationalRender(t *testing.T) {
	m := operationalDashboard()
	t.Log("\n" + m.View())
}

func installActionTransport(t *testing.T, inspect func(*http.Request)) {
	t.Helper()
	previous := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		inspect(r)
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}")), Header: make(http.Header)}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = previous })
}

func TestMouseWheelScrollsOnlyHoveredPane(t *testing.T) {
	m := operationalDashboard()
	m.selectedAgentID = "codex"
	for index := 0; index < 40; index++ {
		m.chatHistory = append(m.chatHistory, hub.ChatMessage{Kind: "chat", Text: fmt.Sprintf("Conversation line %d", index)})
	}
	m.refreshViews()
	m.viewport.GotoBottom()
	chatOffset := m.viewport.YOffset
	layout := m.layout()
	next, _ := m.Update(tea.MouseMsg{X: 3, Y: layout.top + 12, Button: tea.MouseButtonWheelDown})
	m = next.(DashboardModel)
	if m.details.YOffset == 0 || m.viewport.YOffset != chatOffset {
		t.Fatal("sidebar wheel did not isolate inspector scroll")
	}
	detailsOffset := m.details.YOffset
	next, _ = m.Update(tea.MouseMsg{X: layout.agentWidth + 5, Y: layout.top + 4, Button: tea.MouseButtonWheelUp})
	m = next.(DashboardModel)
	if m.viewport.YOffset >= chatOffset || m.details.YOffset != detailsOffset {
		t.Fatal("conversation wheel changed the wrong pane")
	}
}
