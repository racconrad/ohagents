package ui

import (
	"fmt"
	"strings"
)

// compactAgentsPanel is the slim agent list for a small Kitty panel: one line per agent, no details.
func (m DashboardModel) compactAgentsPanel(layout dashboardLayout, width int) string {
	tabs := make([]string, len(viewNames))
	for i := range viewNames {
		label := fmt.Sprint(i + 1)
		if i == m.sidebarView {
			tabs[i] = active.Bold(true).Render("[" + label + "]")
		} else {
			tabs[i] = muted.Render(" " + label + " ")
		}
	}
	lines := []string{strings.Join(tabs, "")}
	end := min(m.rowCount(), m.listStart+m.visibleRowsFor(layout))
	switch m.sidebarView {
	case viewAgents:
		for _, agent := range m.agents[m.listStart:end] {
			marker, state := " ", muted.Render("·")
			switch {
			case agent.Attached:
				state = active.Render("◆")
			case agent.Status == "LIMITED" || agent.Status == "NEEDS_HUMAN":
				glyph, _ := unavailable(agent)
				state = warning.Render(glyph)
			case agent.Status == "ERROR":
				state = danger.Render("")
			case m.connected && (agent.Status == "WORKING" || agent.Status == "PLANNING"):
				state = warning.Render(m.spinner())
			}
			line := padLine(marker+agentName(agent), width-2) + " " + state
			if agent.ID == m.selectedAgentID {
				line = selected.Render(padLine(">"+agentName(agent), width-2)) + " " + state
			}
			lines = append(lines, line)
		}
	case viewTasks:
		tasks := m.sortedTasks()
		for i := m.listStart; i < end; i++ {
			glyph := map[string]string{"completed": "", "failed": "", "canceled": "-"}[tasks[i].Status]
			if isLive(tasks[i]) {
				glyph = m.spinner()
			}
			lines = append(lines, padLine(glyph+" "+strings.Join(strings.Fields(safeText(tasks[i].Task)), " "), width))
		}
	default:
		lines = append(lines, muted.Render("open Usage in a wider panel"))
	}
	return renderPanel("Agents", strings.Join(lines, "\n"), layout.agentWidth, layout.bodyHeight, m.sidebarFocused)
}
