package ui

import (
	"errors"
	"fmt"
	"io"
	"github.com/racconrad/ohagents/internal/hub"
	"net/http"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestDashboardFitsTerminal(t *testing.T) {
	for _, size := range [][2]int{{28, 12}, {60, 20}, {70, 20}, {90, 35}, {120, 30}, {140, 40}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			m := NewDashboardModel("")
			next, _ := m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			view := next.(DashboardModel).View()
			if lipgloss.Width(view) > size[0] || lipgloss.Height(view) > size[1] {
				t.Fatalf("view %dx%d exceeds terminal %dx%d", lipgloss.Width(view), lipgloss.Height(view), size[0], size[1])
			}
		})
	}
}

func TestDashboardDisplaysConnectionErrors(t *testing.T) {
	m := NewDashboardModel("")
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 25})
	next, _ = next.Update(errors.New("connection refused"))
	if !strings.Contains(next.(DashboardModel).View(), "connection refused") {
		t.Fatal("connection failure is hidden")
	}
}

func TestHTTPFailureIsNotSuccess(t *testing.T) {
	previous := http.DefaultTransport
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 403, Body: io.NopCloser(strings.NewReader("permission denied")), Header: make(http.Header)}, nil
	})
	t.Cleanup(func() { http.DefaultTransport = previous })
	for name, cmd := range map[string]tea.Cmd{"fetch": fetchStatus("http://hub.test"), "chat": sendChatMessage("http://hub.test", "hello"), "reset": resetTokens("http://hub.test")} {
		t.Run(name, func(t *testing.T) {
			msg := cmd()
			err, ok := msg.(error)
			if !ok || !strings.Contains(err.Error(), "403") || !strings.Contains(err.Error(), "permission denied") {
				t.Fatalf("HTTP failure not preserved: %v", msg)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestActivityAnimationTracksExecution(t *testing.T) {
	m := NewDashboardModel("")
	m.connected = true
	m.agents = []*hub.AgentState{{ID: "codex", Status: "IDLE"}}
	next, _ := m.Update(animationMsg{})
	if next.(DashboardModel).frame != 0 {
		t.Fatal("idle agent must not animate")
	}
	m.agents[0].Status = "WORKING"
	next, _ = m.Update(animationMsg{})
	if next.(DashboardModel).frame != 1 {
		t.Fatal("working agent must animate")
	}
	m.connected = false
	next, _ = m.Update(animationMsg{})
	if next.(DashboardModel).frame != 0 {
		t.Fatal("stale disconnected activity must not animate")
	}
}

func TestStatusRefreshDoesNotHideActionFailure(t *testing.T) {
	m := NewDashboardModel("")
	next, _ := m.Update(errors.New("worker rejected task"))
	next, _ = next.Update(statusResponseMsg{})
	if next.(DashboardModel).err == nil {
		t.Fatal("polling erased action failure")
	}
}

func TestConversationExcludesTechnicalRecords(t *testing.T) {
	m := NewDashboardModel("")
	m.viewport.Width = 80
	m.tasks = []hub.TaskRecord{{ID: "task-1", Output: "duplicate worker output", RoutingReason: "lowest configured cost"}}
	m.chatHistory = []hub.ChatMessage{{Sender: "user", Text: "hola"}, {Sender: "orchestrator", Text: "task-1 -> codex (small): explicit agent selection"}, {Sender: "worker", Text: "task-1 completed: {\"steps\":[]}"}, {Sender: "worker", Text: "Hello. What would you like to work on?"}}
	content := m.historyContent()
	if strings.Contains(content, "duplicate worker output") || strings.Contains(content, "steps") || strings.Contains(content, "explicit agent selection") {
		t.Fatalf("technical records leaked into conversation: %s", content)
	}
	if !strings.Contains(content, "hola") || !strings.Contains(content, "What would you like") {
		t.Fatalf("conversation missing: %s", content)
	}
}

func TestTabMovesFocusWithoutChangingLeader(t *testing.T) {
	m := NewDashboardModel("")
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyTab})
	if next.(DashboardModel).textInput.Focused() {
		t.Fatal("Tab must focus sidebar, not switch leader")
	}
}

func TestNinetyColumnsRetainsTwoPanels(t *testing.T) {
	m := NewDashboardModel("")
	next, _ := m.Update(tea.WindowSizeMsg{Width: 90, Height: 25})
	found := false
	for _, line := range strings.Split(next.(DashboardModel).View(), "\n") {
		if strings.Contains(line, "Chat") && strings.Contains(line, "Agents") {
			found = true
		}
	}
	if !found {
		t.Fatal("conversation and agents must sit side by side at 90 columns")
	}
}

func TestDisconnectedSendPreservesInput(t *testing.T) {
	m := NewDashboardModel("")
	m.textInput.SetValue("fix auth")
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if next.(DashboardModel).textInput.Value() != "fix auth" {
		t.Fatal("disconnected send discarded user input")
	}
	if cmd != nil {
		t.Fatal("disconnected send must not make a paid request")
	}
}

func TestShortTerminalKeepsInputVisible(t *testing.T) {
	m := NewDashboardModel("")
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 12})
	next, _ = next.Update(statusResponseMsg{Agents: []*hub.AgentState{{ID: "claude"}, {ID: "codex"}, {ID: "antigravity"}}})
	if !strings.Contains(next.(DashboardModel).View(), "> ") {
		t.Fatal("fleet pushed the task input off screen")
	}
}

func TestDashboardPreservesUnicodeAndFitsTinyTerminal(t *testing.T) {
	for _, width := range []int{1, 2, 10, 40, 99, 100} {
		m := NewDashboardModel("")
		next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: 8})
		next, _ = next.Update(statusResponseMsg{ChatHistory: []hub.ChatMessage{{Text: "日本語 café работник"}}})
		view := next.(DashboardModel).View()
		if lipgloss.Width(view) > width || lipgloss.Height(view) > 8 {
			t.Fatalf("Unicode overflow at width %d: %s", width, view)
		}
	}
}
