package ui

import (
	"fmt"
	"sort"
	"strings"

	"github.com/racconrad/ohagents/internal/hub"
)

const (
	viewAgents = iota
	viewTasks
	viewFlow
	viewWorktrees
	viewSubChat
	viewUsage
)

var viewNames = []string{"Agents", "Tasks", "Fases", "Worktrees", "SubChat", "Usage"}

func isLive(task hub.TaskRecord) bool { return task.Status == "running" || task.Status == "dispatched" }

// sortedTasks lists live tasks first, then the newest finished ones.
func (m DashboardModel) sortedTasks() []hub.TaskRecord {
	tasks := make([]hub.TaskRecord, 0, len(m.tasks))
	for i := len(m.tasks) - 1; i >= 0; i-- {
		tasks = append(tasks, m.tasks[i])
	}
	sort.SliceStable(tasks, func(i, j int) bool { return isLive(tasks[i]) && !isLive(tasks[j]) })
	return tasks
}

func (m DashboardModel) rowCount() int {
	switch m.sidebarView {
	case viewTasks:
		return len(m.tasks)
	case viewFlow:
		return len(m.flow)
	case viewWorktrees:
		return len(m.worktrees)
	case viewUsage, viewSubChat:
		return 0
	}
	return len(m.agents)
}

func (m DashboardModel) cursorIndex() int {
	if m.sidebarView == viewTasks {
		return min(m.taskCursor, max(0, len(m.tasks)-1))
	}
	if m.sidebarView == viewWorktrees {
		return min(m.taskCursor, max(0, len(m.worktrees)-1))
	}
	if m.sidebarView == viewFlow {
		return min(m.taskCursor, max(0, len(m.flow)-1))
	}
	return m.selectedIndex()
}

func (m DashboardModel) visibleRows() int {
	layout := m.layout()
	if top, bottom := m.sidebarHeights(layout); bottom > 0 {
		if m.projectView() {
			return min(m.rowCount(), m.projectRows(bottom))
		}
		layout.bodyHeight = top
	}
	return m.visibleRowsFor(layout)
}

func (m DashboardModel) visibleRowsFor(layout dashboardLayout) int {
	if layout.compact {
		return min(m.rowCount(), max(1, layout.bodyHeight-3))
	}
	if m.indicatorMode() {
		return min(m.rowCount(), max(1, (layout.bodyHeight-6-m.quotaRows())/2))
	}
	return min(m.rowCount(), max(1, (layout.bodyHeight-11)/2))
}

func (m DashboardModel) visibleAgents() int { return m.visibleRows() }

func (m *DashboardModel) selectRow(index int) {
	if m.sidebarView == viewTasks || m.sidebarView == viewWorktrees || m.sidebarView == viewFlow {
		m.taskCursor = index
		m.details.GotoTop()
		return
	}
	m.selectAgent(m.agents[index].ID)
}

func (m DashboardModel) tabs() string {
	parts := make([]string, len(viewNames))
	for i, name := range viewNames {
		label := fmt.Sprintf("%d %s", i+1, name)
		if i == m.sidebarView {
			parts[i] = active.Bold(true).Render("[" + label + "]")
		} else {
			parts[i] = muted.Render("[" + label + "]")
		}
	}
	return strings.Join([]string{parts[0], parts[4], parts[5]}, "  ") + "\n" + strings.Join(parts[1:4], "  ")
}

func (m DashboardModel) sidebarPanel(layout dashboardLayout, tabs string) string {
	width := max(1, layout.agentWidth-4)
	if layout.compact {
		return m.compactAgentsPanel(layout, width)
	}
	if m.indicatorMode() {
		return m.indicatorPanel(layout, width, tabs)
	}
	lines := []string{tabs}
	rows := m.visibleRowsFor(layout)
	end := min(m.rowCount(), m.listStart+rows)
	switch m.sidebarView {
	case viewSubChat:
		lines = append(lines, m.subChatLines(width)...)
	case viewUsage:
		lines = append(lines, m.usageLines(width)...)
	case viewTasks:
		tasks := m.sortedTasks()
		if len(tasks) == 0 {
			lines = append(lines, "No tasks yet.")
		}
		for i := m.listStart; i < end; i++ {
			lines = append(lines, m.taskRow(tasks[i], i == m.cursorIndex(), width)...)
		}
	case viewFlow:
		lines = append(lines, m.flowLines(width)...)
	case viewWorktrees:
		lines = append(lines, m.worktreeLines(width)...)
	case viewAgents:
		if len(m.agents) == 0 {
			lines = append(lines, "No agents received from hub.")
		}
		for _, agent := range m.agents[m.listStart:end] {
			lines = append(lines, m.agentRow(agent, width)...)
		}
	}
	lines = append(lines, muted.Render(strings.Repeat("─", width)), m.details.View())
	working := 0
	for _, agent := range m.agents {
		if agent.Status == "WORKING" || agent.Status == "PLANNING" {
			working++
		}
	}
	title := fmt.Sprintf("Agents  %d (%d active)", len(m.agents), working)
	if m.sidebarView == viewSubChat {
		target := "SubChat"
		if a := m.selectedAgent(); a != nil {
			target = "SubChat @" + a.ID
		}
		title = target
	} else if m.sidebarView == viewUsage {
		title = "Usage & Tokens"
	} else if m.sidebarView == viewTasks {
		title = fmt.Sprintf("Tasks  %d", len(m.tasks))
	} else if m.sidebarView == viewFlow {
		title = fmt.Sprintf("Fases  %d", len(m.flow))
	} else if m.sidebarView == viewWorktrees {
		title = fmt.Sprintf("Worktrees  %d", len(m.worktrees))
	}
	return renderPanel(title, strings.Join(lines, "\n"), layout.agentWidth, layout.bodyHeight, m.sidebarFocused)
}

func (m DashboardModel) agentRow(agent *hub.AgentState, width int) []string {
	isSelected := agent.ID == m.selectedAgentID
	marker := "  "
	if isSelected {
		marker = "> "
	}
	busy := m.connected && (agent.Status == "WORKING" || agent.Status == "PLANNING")
	statusLabel := strings.ToLower(safeText(agent.Status))
	if busy {
		statusLabel = m.spinner() + " working"
	} else if agent.Attached {
		statusLabel = "attached"
	}
	summary := "  " + effortWord(agent)
	if agent.Kind != "" {
		summary += " · " + safeText(agent.Kind)
	}
	if agent.Priority > 0 {
		summary += fmt.Sprintf(" · #%d", agent.Priority)
	}
	summary += " / " + connectionLabel(agent.Connection)
	name := agentName(agent) + " (" + safeText(agent.Model) + ")"
	label := marker + name + " " + agentGlyph(agent) + "  " + statusLabel
	if isSelected {
		return []string{selected.Render(padLine(label, width)), selected.Render(padLine(summary, width))}
	}
	switch {
	case agent.Status == "LIMITED" || agent.Status == "NEEDS_HUMAN":
		glyph, text := unavailable(agent)
		label = marker + name + " " + agentGlyph(agent) + "  " + warning.Render(glyph+" "+text)
	case agent.Status == "ERROR":
		label = marker + name + " " + agentGlyph(agent) + "  " + danger.Render("󰅚 error")
	case busy:
		label = marker + name + " " + agentGlyph(agent) + "  " + warning.Render(statusLabel)
	}
	return []string{label, muted.Render(summary)}
}

