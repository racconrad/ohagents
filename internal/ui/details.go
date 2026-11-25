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

	var lines []string

	// Section 1: Profile & Identity
	lines = append(lines, heading.Render("▸  Agent Profile: "+agentGlyph(agent)+" "+safeText(agent.Title)))
	if agent.ID == m.activeLeaderID {
		lines = append(lines, active.Render("   Main orchestrator"))
	}
	if agent.Kind != "" || agent.Priority > 0 {
		lines = append(lines, fmt.Sprintf("  Type: %s │ Order: %d │ Role: %s", safeText(agent.Kind), agent.Priority, safeText(agent.Role)))
	}
	if agent.Workspace != "" {
		lines = append(lines, "  Folder: "+safeText(agent.Workspace))
	}
	if agent.Summary != "" {
		lines = append(lines, "  "+safeText(agent.Summary))
	}
	if len(agent.Tasks) > 0 {
		lines = append(lines, "  Tasks: "+safeText(strings.Join(agent.Tasks, ", ")))
	}
	lines = append(lines, "")

	// Section 2: Live Activity & State
	stateStr := safeText(agent.Status)
	if glyph, label := unavailable(agent); glyph != "" {
		stateStr = warning.Render(glyph + " " + label)
		if agent.Unavailable != "" {
			stateStr += muted.Render(" · " + safeText(agent.Unavailable))
		}
		if agent.Status == "NEEDS_HUMAN" {
			stateStr += muted.Render(" · /reactivate " + safeText(agent.ID) + " when fixed")
		}
	} else if agent.Status == "ERROR" {
		stateStr = danger.Render("󰅚 ERROR (unusable until reset)")
	} else if agent.Status == "WORKING" || agent.Status == "PLANNING" {
		stateStr = warning.Render("󰑮 " + safeText(agent.Status))
	} else {
		stateStr = "󰄬 " + safeText(agent.Status)
	}
	lines = append(lines, heading.Render("▸  Live Activity & State"))
	lines = append(lines, "  State: "+stateStr+" │ Connection: "+connectionLabel(agent.Connection))
	process := safeText(agent.ProcessState)
	if process == "" {
		process = "not reported"
	}
	if agent.PID > 0 {
		lines = append(lines, fmt.Sprintf("  Process: %d / %s", agent.PID, process))
	} else {
		lines = append(lines, "  Process: "+process)
	}
	if !agent.TaskStartTime.IsZero() && (agent.Status == "WORKING" || agent.Status == "PLANNING") {
		lines = append(lines, "  Elapsed: "+elapsed(agent.TaskStartTime))
	}
	if !agent.LastActivityAt.IsZero() {
		lines = append(lines, "  Last activity: "+elapsed(agent.LastActivityAt)+" ago")
	}
	if agent.Attention {
		lines = append(lines, warning.Render("  󰀦 Quiet run; check its progress.\n  Silence alone does not prove a stall."))
	}
	if !agent.UsageKnown {
		lines = append(lines, muted.Render("  󰀦 Provider usage is incomplete."))
	}
	lines = append(lines, "")

	// Section 3: Token Budget & Resources
	lines = append(lines, heading.Render("▸  Token Budget & Resources"))
	limit := "unlimited"
	if agent.TokenLimit > 0 {
		limit = fmt.Sprint(agent.TokenLimit)
	}
	lines = append(lines, fmt.Sprintf("  Reported: %d/%s tokens", agent.TokensUsed, limit), fmt.Sprintf("  Reserved estimate: %d │ Unknown estimate: %d", agent.ReservedTokens, agent.UnverifiedTokens))
	if agent.TokenLimit > 0 {
		usedTotal := agent.TokensUsed + agent.ReservedTokens + agent.UnverifiedTokens
		pct := int((usedTotal * 100) / agent.TokenLimit)
		if pct > 100 {
			pct = 100
		}
		barWidth := 10
		filled := (pct * barWidth) / 100
		bar := strings.Repeat("█", filled) + strings.Repeat("░", barWidth-filled)
		lines = append(lines, fmt.Sprintf("  Budget: [%s] %d%%", bar, pct))
	}
	if len(agent.AvailableModels) > 0 {
		lines = append(lines, "  Models: "+strings.Join(agent.AvailableModels, ", "))
	}
	lines = append(lines, "")

	// Section 4: Latest Task
	lines = append(lines, m.taskLines(m.selectedTask())...)
	if m.cancelTaskID != "" {
		lines = append([]string{warning.Bold(true).Render("󰀦 Cancel this task? y / n"), ""}, lines...)
	}
	lines = append(lines, "")

	// Section 5: Contextual Actions
	lines = append(lines, heading.Render("▸ 󰄫 Contextual Actions"))
	lines = append(lines, muted.Render("  [Enter] 1:1 Chat │ [F2] Action Menu │ [m] Model │ [c] Cancel"))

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
		lines := m.taskDetails()
		if m.cancelTaskID != "" {
			lines = append([]string{warning.Bold(true).Render("󰀦 Cancel this task? y / n"), ""}, lines...)
		}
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

func (m DashboardModel) taskDetails() []string {
	task := m.selectedTask()
	if task == nil {
		return []string{"No tasks available."}
	}

	var lines []string
	lines = append(lines, heading.Render("▸  Task Details: "+safeText(task.ID)))
	statusGlyph := map[string]string{"completed": "󰄬", "failed": "󰅚", "canceled": "󰜺"}[task.Status]
	if isLive(*task) {
		statusGlyph = m.spinner()
	}
	lines = append(lines, fmt.Sprintf("  Status: %s %s │ Route: @%s ──> @%s", statusGlyph, safeText(task.Status), safeText(task.From), safeText(task.To)))
	if task.Duration != "" {
		lines = append(lines, "  Duration: "+safeText(task.Duration))
	}
	if !task.CreatedAt.IsZero() {
		lines = append(lines, "  Created: "+task.CreatedAt.Format("15:04:05")+" ("+elapsed(task.CreatedAt)+" ago)")
	}
	lines = append(lines, "")

	lines = append(lines, heading.Render("▸  Instructions"))
	lines = append(lines, "  "+clip(safeText(task.Task), 400))
	lines = append(lines, "")

	lines = append(lines, heading.Render("▸  Output & Diagnostics"))
	output := task.LiveOutput
	if task.Output != "" {
		output = task.Output
	}
	if output != "" {
		lines = append(lines, "  "+safeText(output))
	} else if task.Status == "running" {
		lines = append(lines, "  No output yet; the process may still be working.")
	} else {
		lines = append(lines, muted.Render("  No output recorded yet."))
	}
	if task.Error != "" {
		lines = append(lines, danger.Render("  󰅚 Error: "+safeText(task.Error)))
	}
	if task.OutputBytes > 0 {
		lines = append(lines, fmt.Sprintf("  Output received: %d bytes", task.OutputBytes))
	}
	lines = append(lines, "")

	lines = append(lines, heading.Render("▸ 󰄫 Actions"))
	lines = append(lines, muted.Render("  [c] Cancel task │ [Enter] Chat with @"+safeText(task.To)+" │ [F2] Action Menu"))
	return lines
}

func (m DashboardModel) flowDetails() []string {
	if len(m.flow) == 0 {
		return []string{"", "No plan phases active."}
	}
	idx := min(m.taskCursor, max(0, len(m.flow)-1))
	step := m.flow[idx]

	var lines []string
	statusBadge := step.Status
	switch step.Status {
	case "done", "completed":
		statusBadge = active.Render(" " + step.Status)
	case "running":
		statusBadge = warning.Render(m.spinner() + " running")
	case "failed", "blocked":
		statusBadge = danger.Render(" " + step.Status)
	}
	agent := step.Agent
	if agent == "" {
		agent = "auto"
	}
	lines = append(lines, heading.Render("▸ 󰈔 Plan Phase: "+safeText(step.ID)))
	lines = append(lines, fmt.Sprintf("  Status: %s │ Assigned Worker: @%s", statusBadge, safeText(agent)))
	if step.Note != "" {
		lines = append(lines, "  Note: "+safeText(step.Note))
	}
	lines = append(lines, "")

	lines = append(lines, heading.Render("▸  Phase Instructions"))
	lines = append(lines, "  "+clip(safeText(step.Task), 400))
	lines = append(lines, "")

	lines = append(lines, heading.Render("▸ 󰄫 Phase Actions"))
	lines = append(lines, muted.Render("  [Enter] Chat with @"+safeText(agent)+" │ [/solve] Human Solve │ [/go] Resume │ [F2] Action Menu"))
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

	var lines []string
	lines = append(lines, heading.Render("▸ 󰙅 Worktree: "+safeText(wt.Path)))
	lines = append(lines, fmt.Sprintf("  Branch: %s │ Active running: %t", safeText(branch), wt.Active))
	if wt.Head != "" {
		lines = append(lines, "  HEAD: "+safeText(wt.Head))
	}
	if len(wt.Agents) > 0 {
		lines = append(lines, "  Assigned Agents: "+strings.Join(wt.Agents, ", "))
	}
	lines = append(lines, "")

	if diff, ok := m.worktreeDiffs[wt.Path]; ok && strings.TrimSpace(diff) != "" {
		lines = append(lines, heading.Render("▸ 󰊢 Git Diff Preview:"))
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
		lines = append(lines, "")
	}

	lines = append(lines, heading.Render("▸ 󰄫 Worktree Actions"))
	lines = append(lines, muted.Render("  [d] / [Enter] Inspect full Git diff │ [F2] Action Menu"))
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
		return []string{"", heading.Render("Latest task"), "No task has run on this agent yet."}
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
