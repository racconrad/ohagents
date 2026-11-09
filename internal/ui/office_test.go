package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/hub"
)

func officeAgents() []*hub.AgentState {
	now := time.Now()
	return []*hub.AgentState{
		{ID: "leader", Name: "Lead", Role: "leader", Model: "sonnet", Status: "IDLE", Connection: "cli_ready", Workspace: "/repo", TokensUsed: 4200},
		{ID: "codex", Name: "Coder", Role: "worker", Kind: "coder", Model: "gpt-5", Status: "WORKING", Connection: "cli_ready", ActiveTaskID: "t1", TaskStartTime: now.Add(-84 * time.Second),
			TokensUsed: 12300, TokenLimit: 75000, Workspace: "/repo/.worktrees/codex", LastActivityAt: now,
			Activity: hub.Activity{Kind: "command", Label: "go test ./internal/ui/...", Since: now.Add(-14 * time.Second)}},
		{ID: "agy", Name: "Reviewer", Role: "worker", Kind: "reviewer", Model: "default", Status: "WORKING", Connection: "cli_ready", ActiveTaskID: "t2", TaskStartTime: now.Add(-400 * time.Second),
			Workspace: "/repo", LastActivityAt: now.Add(-3 * time.Minute), Attention: true,
			Activity: hub.Activity{Kind: "tool", Label: "read_file ui/office.go", Since: now.Add(-3 * time.Minute)}},
	}
}

func officeModel(t *testing.T, width, height int, agents []*hub.AgentState) DashboardModel {
	t.Helper()
	m := NewDashboardModel("http://hub.test")
	now := time.Now()
	next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	next, _ = next.Update(statusResponseMsg{ActiveLeaderID: "leader", ProjectRoot: "/repo", Agents: agents, Flow: []hub.FlowStep{
		{ID: "step-1", Agent: "codex", Status: "done"}, {ID: "step-2", Agent: "codex", Status: "running"}, {ID: "step-3", Agent: "agy", Status: "pending"}},
		Tasks: []hub.TaskRecord{
			{ID: "t0", From: "user", To: "leader", Task: "Ship the office view", Status: "completed", CreatedAt: now.Add(-9 * time.Minute), CompletedAt: now.Add(-8 * time.Minute), Duration: "1m2s", Output: "Plan ready"},
			{ID: "t1", From: "leader", To: "codex", Task: "Build the office desks\nsecond line", Status: "running", CreatedAt: now.Add(-84 * time.Second), LiveOutput: "ok\nrunning go test\nPASS ui"},
			{ID: "t2", From: "leader", To: "agy", Task: "Review the office layout", Status: "running", CreatedAt: now.Add(-400 * time.Second)},
		},
		ChatHistory: []hub.ChatMessage{{Kind: "final", Sender: "worker", AgentID: "agy", Channel: "team", Text: "asks the orchestrator: which palette?", CreatedAt: now.Add(-2 * time.Minute)}}})
	model := next.(DashboardModel)
	model.connected = true
	return model
}

func TestOfficeFitsEveryWidthWithoutOverflow(t *testing.T) {
	for _, size := range [][2]int{{60, 30}, {80, 24}, {120, 40}, {200, 50}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			m := officeModel(t, size[0], size[1], officeAgents())
			m.toggleOffice()
			view := m.View()
			lines := strings.Split(view, "\n")
			if len(lines) > size[1] {
				t.Fatalf("%d lines, terminal has %d", len(lines), size[1])
			}
			for _, line := range lines {
				if w := ansi.StringWidth(line); w > size[0] {
					t.Fatalf("line is %d wide, limit %d: %q", w, size[0], ansi.Strip(line))
				}
			}
			plain := ansi.Strip(view)
			for _, want := range []string{"Coder", "Reviewer", "Running go test", "Hallway"} {
				if size[1] >= 30 && !strings.Contains(plain, want) {
					t.Fatalf("missing %q:\n%s", want, plain)
				}
			}
		})
	}
}

func TestOfficeColumnsFollowWidth(t *testing.T) {
	m := officeModel(t, 60, 30, officeAgents())
	for width, want := range map[int]int{60: 1, 80: 2, 120: 3, 200: 3} {
		if got := m.officeGeom(width, 30).cols; got != want {
			t.Errorf("width %d: %d columns, want %d", width, got, want)
		}
	}
}

func TestOfficeStatesDifferWithoutColor(t *testing.T) {
	m := officeModel(t, 120, 40, append(officeAgents(),
		&hub.AgentState{ID: "err", Status: "ERROR", Connection: "cli_ready"},
		&hub.AgentState{ID: "own", Status: "IDLE", Attached: true},
		&hub.AgentState{ID: "plan", Status: "PLANNING", Connection: "cli_ready"}))
	seen := map[string]bool{}
	for _, agent := range m.agents {
		word, _ := m.deskState(agent)
		seen[word[strings.Index(word, " ")+1:]] = true
	}
	for _, want := range []string{"idle", "working", "attention", "error", "attached", "planning"} {
		if !seen[want] {
			t.Errorf("state %q not distinguishable: %v", want, seen)
		}
	}
}

func TestOfficeDeskShowsActivityTaskRequesterAndOutput(t *testing.T) {
	m := officeModel(t, 120, 40, officeAgents())
	m.toggleOffice()
	plain := ansi.Strip(m.View())
	for _, want := range []string{"leader", "Running go test ./internal/ui/", "Task Build the office desks", "Asked by Lead", "step 2 of 3", "› PASS ui",
		"worktree .worktrees/codex", "quiet 3m0s", "Using read_file ui/offic", "12.3k/75k tok", "project root"} {
		if !strings.Contains(plain, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(plain, "second line") {
		t.Error("task title must be one line")
	}
}

func TestHallwayListsHandoffsNewestLast(t *testing.T) {
	m := officeModel(t, 120, 40, officeAgents())
	feed := m.handoffs(10)
	if len(feed) < 4 {
		t.Fatalf("feed: %+v", feed)
	}
	for i := 1; i < len(feed); i++ {
		if feed[i].at.Before(feed[i-1].at) {
			t.Fatal("feed is not ordered oldest first")
		}
	}
	m.toggleOffice()
	plain := ansi.Strip(m.View())
	for _, want := range []string{"you → Lead  Ship the office view", "Lead → you  completed 1m2s · Plan ready", "Reviewer → Lead  asks: which palette?", "Lead → Coder  Build the office desks"} {
		if !strings.Contains(plain, want) {
			t.Errorf("hallway missing %q", want)
		}
	}
}

func TestOfficeEmptyAndOfflineStates(t *testing.T) {
	m := officeModel(t, 80, 24, nil)
	m.toggleOffice()
	if plain := ansi.Strip(m.View()); !strings.Contains(plain, "No agents are configured") {
		t.Fatalf("empty state:\n%s", plain)
	}
	m.connected = false
	if plain := ansi.Strip(m.View()); !strings.Contains(plain, "hub is offline") {
		t.Fatalf("offline state:\n%s", plain)
	}
	m = officeModel(t, 80, 24, officeAgents()[:1])
	m.toggleOffice()
	m.streamDown = true
	plain := ansi.Strip(m.View())
	if !strings.Contains(plain, "stream reconnecting") || !strings.Contains(plain, "Lead") || !strings.Contains(plain, "Idle") {
		t.Fatalf("single agent with a reconnecting stream:\n%s", plain)
	}
	m.connected = false
	if !strings.Contains(ansi.Strip(m.View()), "last known state") {
		t.Fatal("offline banner missing")
	}
}

func TestOfficeScrollsWhenAgentsDoNotFit(t *testing.T) {
	var agents []*hub.AgentState
	for i := range 12 {
		agents = append(agents, &hub.AgentState{ID: fmt.Sprintf("a%02d", i), Status: "IDLE", Connection: "cli_ready"})
	}
	m := officeModel(t, 60, 24, agents)
	m.toggleOffice()
	if !strings.Contains(ansi.Strip(m.View()), "a00") || strings.Contains(ansi.Strip(m.View()), "a11") {
		t.Fatal("first page should show only the first desks")
	}
	for range 11 {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
		m = next.(DashboardModel)
	}
	plain := ansi.Strip(m.View())
	if !strings.Contains(plain, "> a11") || strings.Contains(plain, "a00") || !strings.Contains(plain, "of 12") {
		t.Fatalf("selection must stay visible after scrolling:\n%s", plain)
	}
}

func TestOfficeKeyboardNavigationFocusAndExit(t *testing.T) {
	m := officeModel(t, 120, 40, officeAgents())
	m.selectedAgentID = "leader"
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyF7})
	if !m.office {
		t.Fatal("F7 must open the office")
	}
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyRight})
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyRight})
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyRight})
	if m.selectedAgentID != "agy" {
		t.Fatalf("selection stopped at %q; moving past the last desk must clamp", m.selectedAgentID)
	}
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyLeft})
	if m.selectedAgentID != "codex" {
		t.Fatalf("left moved to %q", m.selectedAgentID)
	}
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if m.textInput.Value() != "" {
		t.Fatal("typing leaked into the hidden chat input")
	}
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.office || m.focusedChatAgentID != "codex" {
		t.Fatalf("Enter must open codex's chat: office=%v focus=%q", m.office, m.focusedChatAgentID)
	}
	m.focusedChatAgentID = ""
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyF7})
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.office {
		t.Fatal("Esc must leave the office")
	}
}

func TestOfficeOpensFromSlashCommandAndSidebarKey(t *testing.T) {
	m := officeModel(t, 120, 40, officeAgents())
	if handled, _ := m.handleSlashCommand("/office"); !handled || !m.office {
		t.Fatal("/office did not open the view")
	}
	m.office, m.sidebarFocused = false, true
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("7")})
	if !m.office {
		t.Fatal("7 in the sidebar must open the office")
	}
	m.office = false
	help := helpPicker()
	found := false
	for _, item := range help.items {
		found = found || item.label == "/office"
	}
	if !found {
		t.Fatal("/office is missing from the help picker")
	}
}

func TestOfficeRenderUsesNoHubCalls(t *testing.T) {
	m := officeModel(t, 120, 40, officeAgents())
	m.toggleOffice()
	before := m.cache.refreshes
	for range 3 {
		_ = m.View()
	}
	if m.cache.refreshes != before {
		t.Fatal("rendering the office must not trigger refreshes")
	}
}

func TestOfficeRender120x40(t *testing.T) {
	m := officeModel(t, 120, 40, officeAgents())
	m.toggleOffice()
	t.Log("\n" + ansi.Strip(m.View()))
}
