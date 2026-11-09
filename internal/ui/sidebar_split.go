package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func (m DashboardModel) projectView() bool {
	return m.sidebarView == viewTasks || m.sidebarView == viewFlow || m.sidebarView == viewWorktrees
}

func (m DashboardModel) sidebarHeights(layout dashboardLayout) (int, int) {
	if layout.bodyHeight < 14 {
		return layout.bodyHeight, 0
	}
	top := min(layout.bodyHeight-7, max(layout.bodyHeight/2, 7+2*min(len(m.agents), 3)+m.quotaRows()))
	return top, layout.bodyHeight - top
}

func (m DashboardModel) agentsPanel(layout dashboardLayout) string {
	if !layout.twoColumns {
		layout.agentWidth = m.width
	}
	top, bottom := m.sidebarHeights(layout)
	if bottom == 0 {
		return m.sidebarPanel(layout, m.tabs())
	}
	upper := layout
	upper.bodyHeight = top
	agents := m
	if m.projectView() {
		agents.sidebarView, agents.inspect, agents.sidebarFocused = viewAgents, false, false
		rows := agents.visibleRowsFor(upper)
		agents.listStart = max(0, agents.selectedIndex()-rows+1)
	}
	lower := layout
	lower.bodyHeight = bottom
	return agents.sidebarPanel(upper, m.tabs()) + "\n" + m.projectPanel(lower)
}

func (m DashboardModel) projectPanel(layout dashboardLayout) string {
	width := max(1, layout.agentWidth-4)
	done := 0
	for _, step := range m.flow {
		if step.Status == "done" || step.Status == "completed" {
			done++
		}
	}
	lines := []string{muted.Render(fmt.Sprintf("%d/%d phases done │ %d tasks", done, len(m.flow), len(m.tasks)))}
	title := "Project"
	rows := m.projectRows(layout.bodyHeight)
	switch m.sidebarView {
	case viewFlow:
		title += " · Fases"
		lines = append(lines, m.flowLines(width)...)
	case viewWorktrees:
		title += " · Worktrees"
		lines = append(lines, m.worktreeLines(width)...)
	default:
		title += " · Tasks"
		if m.sidebarView != viewTasks {
			phase := "No active plan phases."
			for _, step := range m.flow {
				if step.Status != "done" && step.Status != "completed" {
					phase = "Phase: " + safeText(step.Task)
					break
				}
			}
			lines = append(lines, muted.Render(ansi.Truncate(phase, width, "")))
			rows = max(0, (layout.bodyHeight-4)/2)
		}
		tasks := m.sortedTasks()
		start := 0
		if m.sidebarView == viewTasks {
			start = min(m.listStart, len(tasks))
		}
		if len(tasks) == 0 {
			lines = append(lines, "No tasks yet.")
		}
		for i := start; i < min(len(tasks), start+rows); i++ {
			lines = append(lines, m.taskRow(tasks[i], m.sidebarView == viewTasks && i == m.cursorIndex(), width)...)
		}
	}
	if m.inspect && m.projectView() {
		lines = append(lines, m.details.View())
	}
	return renderPanel(title, strings.Join(lines, "\n"), layout.agentWidth, layout.bodyHeight, m.sidebarFocused && m.projectView())
}

func (m DashboardModel) projectRows(height int) int {
	if m.inspect && m.projectView() {
		return 1
	}
	return max(1, (height-3)/2)
}
