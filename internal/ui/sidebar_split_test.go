package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/hub"
)

func TestSidebarShowsAgentsAboveProject(t *testing.T) {
	for _, view := range []int{viewAgents, viewTasks, viewFlow, viewWorktrees} {
		t.Run(viewNames[view], func(t *testing.T) {
			m := operationalDashboard()
			m.flow = []hub.FlowStep{{ID: "phase", Status: "running", Task: "Validate sidebar"}}
			m.worktrees = []hub.WorktreeInfo{{Path: "worktree-main", Branch: "main"}}
			m.setView(view)
			m.refreshViews()
			layout := m.layout()
			panel := ansi.Strip(m.agentsPanel(layout))
			project := strings.Index(panel, "╭─ Project")
			if project < 0 || !strings.Contains(panel[:project], "codex (user-model)") || !strings.Contains(panel[:project], "2.1k") {
				t.Fatalf("agent metrics and project must remain visible together:\n%s", panel)
			}
			want := map[int]string{viewAgents: "Validate sidebar", viewTasks: "Fix the auth parser", viewFlow: "Validate sidebar", viewWorktrees: "worktree-main"}[view]
			if !strings.Contains(panel[project:], want) {
				t.Fatalf("project panel missing %q:\n%s", want, panel)
			}
			lines := strings.Split(panel, "\n")
			if len(lines) != layout.bodyHeight {
				t.Fatalf("height %d, want %d", len(lines), layout.bodyHeight)
			}
			for _, line := range lines {
				if ansi.StringWidth(line) > layout.agentWidth {
					t.Fatalf("sidebar overflow: %q", line)
				}
			}
		})
	}
}

func TestSplitSidebarTaskSelectionStaysVisible(t *testing.T) {
	m := operationalDashboard()
	m.tasks = nil
	for i := 0; i < 20; i++ {
		m.tasks = append(m.tasks, hub.TaskRecord{ID: fmt.Sprint(i), Task: fmt.Sprintf("task-%02d", i), To: "codex", Status: "running"})
	}
	m.setView(viewTasks)
	m.sidebarFocused = true
	m.refreshViews()
	for i := 0; i < 15; i++ {
		next, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
		m = next.(DashboardModel)
	}
	panel := ansi.Strip(m.agentsPanel(m.layout()))
	if !strings.Contains(panel, "task-04") || !strings.Contains(panel, "codex (user-model)") {
		t.Fatalf("selection or agents hidden:\n%s", panel)
	}
	lines := strings.Split(panel, "\n")
	projectRow := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "╭─ Project") {
			projectRow = i
			break
		}
	}
	if projectRow < 0 {
		t.Fatal("project panel missing")
	}
	next, _ := m.Update(tea.MouseMsg{X: 3, Y: m.layout().top + projectRow + 2, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	clicked := next.(DashboardModel)
	if clicked.taskCursor != m.listStart || clicked.selectedAgentID != m.selectedAgentID {
		t.Fatal("project click selected the wrong row or changed agent")
	}
}

func TestSidebarSplitFitsTerminalSizes(t *testing.T) {
	for _, size := range [][2]int{{48, 24}, {90, 14}, {90, 28}, {140, 40}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			m := operationalDashboard()
			next, _ := m.Update(tea.WindowSizeMsg{Width: size[0], Height: size[1]})
			m = next.(DashboardModel)
			panel := ansi.Strip(m.agentsPanel(m.layout()))
			if len(strings.Split(panel, "\n")) != m.layout().bodyHeight {
				t.Fatal("sidebar height overflow")
			}
			for _, line := range strings.Split(panel, "\n") {
				if ansi.StringWidth(line) > m.layout().agentWidth {
					t.Fatalf("sidebar width overflow: %q", line)
				}
			}
		})
	}
}

func TestSplitSidebarInspectorScrollsWithinProjectPane(t *testing.T) {
	m := operationalDashboard()
	m.sidebarFocused = true
	m.setView(viewTasks)
	m.inspect = true
	m.refreshViews()
	seen := false
	for i := 0; i < 30; i++ {
		if strings.Contains(ansi.Strip(m.agentsPanel(m.layout())), "Checking parser inputs") {
			seen = true
			break
		}
		m.details.LineDown(1)
	}
	if !seen {
		t.Fatal("project inspector output cannot be reached by scrolling")
	}
}
