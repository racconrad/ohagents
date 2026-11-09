package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/racconrad/ohagents/internal/hub"
)

func (m DashboardModel) agentDetails() string {
	agent := m.selectedAgent()
	if agent == nil {
		return "Select an agent above.\n\nCLI readiness does not verify provider sign-in."
	}
	lines := []string{heading.Render(agentGlyph(agent) + " " + safeText(agent.Title))}
	if agent.ID == m.activeLeaderID {
		lines = append(lines, active.Render("Main orchestrator"))
	}
	if agent.Workspace != "" {
		lines = append(lines, "Folder: "+safeText(agent.Workspace))
	}
	if agent.Kind != "" || agent.Priority > 0 {
		lines = append(lines, fmt.Sprintf("Type: %s │ Order: %d │ Role: %s", safeText(agent.Kind), agent.Priority, safeText(agent.Role)))
	}
	if agent.Summary != "" {
		lines = append(lines, safeText(agent.Summary))
	}
	if len(agent.Tasks) > 0 {
		lines = append(lines, "Tasks: "+safeText(strings.Join(agent.Tasks, ", ")))
	}
	stateStr := safeText(agent.Status)
	if agent.Status == "ERROR" {
		stateStr = danger.Render("󰅚 ERROR (unusable until reset)")
	} else if agent.Status == "WORKING" || agent.Status == "PLANNING" {
		stateStr = warning.Render("󰑮 " + safeText(agent.Status))
	} else {
		stateStr = "󰄬 " + safeText(agent.Status)
	}
	lines = append(lines, "State: "+stateStr, "Connection: "+connectionLabel(agent.Connection))
	process := safeText(agent.ProcessState)
	if process == "" {
		process = "not reported"
	}
	if agent.PID > 0 {
		lines = append(lines, fmt.Sprintf("Process: %d / %s", agent.PID, process))
	} else {
		lines = append(lines, "Process: "+process)
	}
	limit := "unlimited"
	if agent.TokenLimit > 0 {
		limit = fmt.Sprint(agent.TokenLimit)
	}
	lines = append(lines, fmt.Sprintf("Reported: %d/%s tokens", agent.TokensUsed, limit), fmt.Sprintf("Reserved estimate: %d", agent.ReservedTokens), fmt.Sprintf("Unknown estimate: %d", agent.UnverifiedTokens))
	if agent.TokenLimit > 0 {
		usedTotal := agent.TokensUsed + agent.ReservedTokens + agent.UnverifiedTokens
		pct := int((usedTotal * 100) / agent.TokenLimit)
		if pct > 100 {
			pct = 100
		}
		barWidth := 10
		filled := (pct * barWidth) / 100
		bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
		lines = append(lines, fmt.Sprintf("Budget: [%s] %d%%", bar, pct))
	}
	if len(agent.AvailableModels) > 0 {
		lines = append(lines, "Models: "+strings.Join(agent.AvailableModels, ", "))
	}
	if !agent.TaskStartTime.IsZero() && (agent.Status == "WORKING" || agent.Status == "PLANNING") {
		lines = append(lines, "Elapsed: "+elapsed(agent.TaskStartTime))
	}
	if !agent.UsageKnown {
		lines = append(lines, muted.Render("󰀦 Provider usage is incomplete."))
	}
	if agent.Attention {
		lines = append(lines, warning.Render("󰀦 Quiet run; check its progress.\nSilence alone does not prove a stall."))
	}
	if !agent.LastActivityAt.IsZero() {
		lines = append(lines, "Last activity: "+elapsed(agent.LastActivityAt)+" ago")
	}
	lines = append(lines, m.taskLines(m.selectedTask())...)
	if m.cancelTaskID != "" {
		lines = append([]string{warning.Bold(true).Render("󰀦 Cancel this task? y / n"), ""}, lines...)
	}
	lines = append(lines, "", muted.Render("Enter opens the Kitty monitor.\nUse /cancel to request task cancellation.\nCLI ready does not mean signed in."))
	return m.cache.wrap(strings.Join(lines, "\n"), max(1, m.details.Width))
}
func elapsed(start time.Time) string {
	duration := time.Since(start)
	if duration < 0 {
		duration = 0
	}
	return duration.Round(time.Second).String()
}

func (m DashboardModel) detailsContent() string {
	switch m.sidebarView {
	case viewTasks:
		lines := m.taskLines(m.selectedTask())
		if m.cancelTaskID != "" {
			lines = append([]string{warning.Bold(true).Render("󰀦 Cancel this task? y / n"), ""}, lines...)
		}
		lines = append(lines, "", muted.Render("Enter opens the Kitty monitor.\nUse /cancel to request task cancellation."))
		return m.cache.wrap(strings.Join(lines, "\n"), max(1, m.details.Width))
	case viewFlow:
		lines := m.flowDetails()
		return m.cache.wrap(strings.Join(lines, "\n"), max(1, m.details.Width))
	case viewWorktrees:
		lines := m.worktreeDetails()
		return m.cache.wrap(strings.Join(lines, "\n"), max(1, m.details.Width))
	case viewUsage:
		return m.cache.wrap(m.usageDetails(), max(1, m.details.Width))
	}
	return m.agentDetails()
}

func (m DashboardModel) flowDetails() []string {
	if len(m.flow) == 0 {
		return []string{"", "No plan phases active."}
	}
	idx := min(m.taskCursor, max(0, len(m.flow)-1))
	step := m.flow[idx]
	lines := []string{
		"",
		heading.Render("Plan Phase: " + safeText(step.ID)),
		"Status: " + safeText(step.Status),
		"Assigned Agent: @" + safeText(step.Agent),
		"Task: " + clip(safeText(step.Task), 300),
	}
	if step.Note != "" {
		lines = append(lines, "Note: "+safeText(step.Note))
	}
	return lines
}

func (m DashboardModel) worktreeDetails() []string {
	if len(m.worktrees) == 0 {
		return []string{"", "No worktrees detected."}
	}
	idx := min(m.taskCursor, max(0, len(m.worktrees)-1))
	wt := m.worktrees[idx]
	branch := wt.Branch
	if branch == "" {
		branch = "main"
	}
	lines := []string{
		"",
		heading.Render("󰙅 Worktree: " + safeText(wt.Path)),
		"Branch: " + safeText(branch),
		fmt.Sprintf("Active running: %t", wt.Active),
	}
	if wt.Head != "" {
		lines = append(lines, "HEAD: "+safeText(wt.Head))
	}
	if len(wt.Agents) > 0 {
		lines = append(lines, "Configured Agents: "+strings.Join(wt.Agents, ", "))
	}
	lines = append(lines, "", muted.Render("Press 'd' or Enter to inspect git diff"))

	if diff, ok := m.worktreeDiffs[wt.Path]; ok && strings.TrimSpace(diff) != "" {
		lines = append(lines, "", heading.Render("󰊢 Git Diff:"), muted.Render(strings.Repeat("─", max(10, m.details.Width-4))))
		for _, line := range strings.Split(diff, "\n") {
			if strings.HasPrefix(line, "+") && !strings.HasPrefix(line, "+++") {
				lines = append(lines, active.Render(line))
			} else if strings.HasPrefix(line, "-") && !strings.HasPrefix(line, "---") {
				lines = append(lines, danger.Render(line))
			} else if strings.HasPrefix(line, "@@") {
				lines = append(lines, accent.Render(line))
			} else if strings.HasPrefix(line, "diff ") || strings.HasPrefix(line, "index ") || strings.HasPrefix(line, "Files modified") {
				lines = append(lines, heading.Render(line))
			} else {
				lines = append(lines, line)
			}
		}
	}
	return lines
}

func listOrNone(items []string) string {
	if len(items) == 0 {
		return "none called"
	}
	return safeText(strings.Join(items, ", "))
}

func clip(text string, limit int) string {
	if r := []rune(text); len(r) > limit {
		return string(r[:limit]) + "…"
	}
	return text
}

func (m DashboardModel) taskLines(task *hub.TaskRecord) []string {
	if task == nil {
		return []string{"", "No task has run on this agent yet."}
	}
	lines := []string{"", heading.Render("Latest task"), clip(safeText(task.Task), 400), "Status: " + safeText(task.Status)}
	if !task.CompletedAt.IsZero() {
		lines = append(lines, "Finished: "+task.CompletedAt.Format("15:04:05"))
	}
	if task.Duration != "" {
		lines = append(lines, "Duration: "+safeText(task.Duration))
	}
	if task.RoutingReason != "" {
		lines = append(lines, "Route: "+safeText(task.RoutingReason))
	}
	lines = append(lines, fmt.Sprintf("Tokens: %d in / %d out%s", task.InputTokens, task.OutputTokens, map[bool]string{true: "", false: " (estimated)"}[task.UsageKnown]))
	lines = append(lines, "Skills: "+listOrNone(task.Skills), "MCP tools: "+listOrNone(task.MCP))
	lines = append(lines, activityLines(task)...)
	if task.Error != "" {
		lines = append(lines, danger.Render("󰅚 Error: "+safeText(task.Error)))
	}
	output := task.LiveOutput
	if task.Output != "" {
		output = task.Output
	}
	if output != "" {
		lines = append(lines, "", heading.Render("Output"), safeText(output))
	} else if task.Status == "running" {
		lines = append(lines, "", "No output yet; the process may still be working.")
	}
	if task.OutputBytes > 0 {
		lines = append(lines, fmt.Sprintf("Output received: %d bytes", task.OutputBytes))
	}
	return lines
}
