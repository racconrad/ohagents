package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/hub"
)

// effortCycle is the order the e key steps through; auto means "by task complexity".
var effortCycle = []string{"auto", "low", "medium", "high", "xhigh", "max"}

func nextEffort(current string) string {
	if current == "" {
		current = "auto"
	}
	for i, e := range effortCycle {
		if e == current {
			return effortCycle[(i+1)%len(effortCycle)]
		}
	}
	return effortCycle[0]
}

// effortWord is the agent's effort in one word: a fixed choice, auto, or "model" when the model id carries it.
func effortWord(agent *hub.AgentState) string {
	switch {
	case agent.EffortOverride != "":
		return agent.EffortOverride
	case strings.EqualFold(agent.App, "agy"):
		return "model"
	}
	return "auto"
}

func fmtTokens(n int64) string {
	switch {
	case n >= 1_000_000:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1e6), ".0") + "M"
	case n >= 1000:
		return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1e3), ".0") + "k"
	}
	return fmt.Sprint(n)
}

// indicatorMode is the default agents view: a short list of gauges, with no task output (that lives in the chat and the panes).
func (m DashboardModel) indicatorMode() bool {
	return !m.inspect && m.sidebarView != viewUsage && m.sidebarView != viewSubChat
}

func (m DashboardModel) latestTaskFor(agentID string) *hub.TaskRecord {
	for i := len(m.tasks) - 1; i >= 0; i-- {
		if m.tasks[i].To == agentID {
			return &m.tasks[i]
		}
	}
	return nil
}

func (m DashboardModel) indicatorRow(agent *hub.AgentState, width int) []string {
	marker := "  "
	if agent.ID == m.selectedAgentID {
		marker = "> "
	}
	state := muted.Render("idle")
	switch {
	case agent.Attached:
		state = active.Render("◆ own CLI")
	case agent.Status == "LIMITED" || agent.Status == "NEEDS_HUMAN":
		glyph, label := unavailable(agent)
		state = warning.Render(glyph + " " + label)
	case agent.Status == "ERROR":
		state = danger.Render(" error")
	case m.connected && (agent.Status == "WORKING" || agent.Status == "PLANNING"):
		state = warning.Render(m.spinner() + " working")
	case agent.Connection == "unavailable":
		state = warning.Render("no CLI")
	}
	left := marker + agentName(agent) + " (" + safeText(agent.Model) + ") " + agentGlyph(agent)
	gap := max(1, width-ansi.StringWidth(left)-ansi.StringWidth(state))
	used := agent.TokensUsed + agent.ReservedTokens + agent.UnverifiedTokens
	badge := ""
	if t := m.latestTaskFor(agent.ID); t != nil && len(t.Skills)+len(t.MCP) > 0 {
		badge = fmt.Sprintf(" 󰒓%d", len(t.Skills)+len(t.MCP))
	}
	gauges := fmt.Sprintf("  %-6s %s %s%s", effortWord(agent), bar(used, agent.TokenLimit, 6), fmtTokens(used), badge)
	first, second := left+strings.Repeat(" ", gap)+state, muted.Render(gauges)
	if agent.ID == m.selectedAgentID {
		return []string{selected.Render(padLine(left+strings.Repeat(" ", gap)+ansi.Strip(state), width)), selected.Render(padLine(gauges, width))}
	}
	return []string{first, second}
}

// quotaLines show each provider's subscription windows, the part of the API usage that limits work.
func (m DashboardModel) quotaLines(width int) []string {
	if len(m.providerUsage) == 0 {
		return nil
	}
	lines := []string{muted.Render(strings.Repeat("─", width)), heading.Render("API usage")}
	for _, snap := range m.providerUsage {
		var parts []string
		worst := 0.0
		for _, w := range snap.Windows[:min(len(snap.Windows), 2)] {
			parts = append(parts, fmt.Sprintf("%s %.0f%%", w.Label, w.Percent))
			worst = max(worst, w.Percent)
		}
		text := strings.Join(parts, " │ ")
		style := active
		switch {
		case len(parts) == 0:
			text, style = "n/a", muted
		case worst >= 90:
			style = danger
		case worst >= 70:
			style = warning
		}
		lines = append(lines, padLine(fmt.Sprintf("%-7s %s", safeText(snap.Provider), style.Render(text)), width))
	}
	return lines
}

func (m DashboardModel) totalsLine() string {
	working := 0
	for _, agent := range m.agents {
		if agent.Status == "WORKING" || agent.Status == "PLANNING" {
			working++
		}
	}
	return muted.Render(fmt.Sprintf("%d agents │ %d active", len(m.agents), working))
}

func limitShort(limit int64) string {
	if limit <= 0 {
		return "∞"
	}
	return fmtTokens(limit)
}

// indicatorPanel is the agents column as a gauge board.
func (m DashboardModel) indicatorPanel(layout dashboardLayout, width int, tabs string) string {
	lines := []string{tabs}
	if m.cancelTaskID != "" {
		lines = append(lines, warning.Render("Cancel this task? y / n"))
	}
	end := min(m.rowCount(), m.listStart+m.visibleRowsFor(layout))
	switch m.sidebarView {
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
	default:
		if len(m.agents) == 0 {
			lines = append(lines, "No agents received from hub.")
		}
		for _, agent := range m.agents[m.listStart:end] {
			lines = append(lines, m.indicatorRow(agent, width)...)
		}
		lines = append(lines, m.quotaLines(width)...)
	}
	lines = append(lines, "", m.totalsLine())
	title := fmt.Sprintf("Agents  %d", len(m.agents))
	if m.sidebarView == viewTasks {
		title = fmt.Sprintf("Tasks  %d", len(m.tasks))
	} else if m.sidebarView == viewFlow {
		title = fmt.Sprintf("Fases  %d", len(m.flow))
	} else if m.sidebarView == viewWorktrees {
		title = fmt.Sprintf("Worktrees  %d", len(m.worktrees))
	}
	return renderPanel(title, strings.Join(lines, "\n"), layout.agentWidth, layout.bodyHeight, m.sidebarFocused)
}

// quotaRows is how many lines the API usage block takes, so the agent list can leave room for it.
func (m DashboardModel) quotaRows() int {
	if len(m.providerUsage) == 0 {
		return 0
	}
	return 2 + len(m.providerUsage)
}
