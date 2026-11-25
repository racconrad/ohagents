package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/hub"
)

// deskState is the state word and glyph; each differs in shape and text, so color is never the only cue.
func (m DashboardModel) deskState(agent *hub.AgentState) (string, lipgloss.Style) {
	busy := agent.Status == "WORKING" || agent.Status == "PLANNING"
	switch {
	case agent.Attached:
		return "◆ attached", active
	case agent.Status == "LIMITED" || agent.Status == "NEEDS_HUMAN":
		glyph, label := unavailable(agent)
		return glyph + " " + label, warning
	case agent.Status == "ERROR":
		return " error", danger
	case busy && agent.Attention:
		return "! attention", warning.Bold(true)
	case agent.Status == "PLANNING":
		return m.spinner() + " planning", accent
	case busy:
		return m.spinner() + " working", warning
	case agent.Connection == "unavailable":
		return "– no CLI", warning
	}
	return "○ idle", muted
}

// desk renders one agent as deskH lines. The last lines (output tail, workspace) are the first to go on short terminals.
func (m DashboardModel) desk(index, width, height int) []string {
	agent := m.agents[index]
	task := m.deskTask(agent)
	busy := agent.Status == "WORKING" || agent.Status == "PLANNING"
	word, wordStyle := m.deskState(agent)

	marker := "  "
	if agent.ID == m.selectedAgentID {
		marker = "> "
	}
	role := safeText(agent.Role)
	if agent.ID == m.activeLeaderID || role == "leader" {
		role = "leader"
	}
	if agent.Kind != "" && role != "leader" {
		role += " · " + safeText(agent.Kind)
	}
	left := marker + agentName(agent) + "  " + role
	head := joinEnds(left, word, width)
	if agent.ID == m.selectedAgentID {
		head = selected.Render(padLine(head, width))
	} else {
		head = heading.Render(agentName(agent)) + muted.Render("  "+role)
		head = joinEnds(marker+head, wordStyle.Render(word), width)
	}

	used := agent.TokensUsed + agent.ReservedTokens + agent.UnverifiedTokens
	tokens := fmtTokens(used)
	if agent.TokenLimit > 0 {
		tokens += "/" + fmtTokens(agent.TokenLimit)
	}
	meta := fmt.Sprintf("%s · %s · %s tok", safeText(agent.Model), effortWord(agent), tokens)

	phrase, style := m.deskActivity(agent, task)
	clock := ""
	switch {
	case busy && agent.Attention && !agent.LastActivityAt.IsZero():
		clock = "quiet " + elapsed(agent.LastActivityAt)
	case busy && !agent.Activity.Since.IsZero():
		clock = elapsed(agent.Activity.Since)
	}

	lines := []string{
		head,
		"  " + muted.Render(meta),
		joinEnds("  "+style.Render(phrase), muted.Render(clock), width),
		deskTaskLine(task, agent, busy, width),
		"  " + muted.Render(m.deskRequester(agent, task, busy)),
	}
	tail := deskTail(m.deskOutput(agent, task), 2)
	for i := range 2 {
		line := "  "
		if i < len(tail) {
			line += muted.Render("› " + tail[i])
		}
		lines = append(lines, line)
	}
	lines = append(lines, "  "+muted.Render(m.deskWorkspace(agent)))
	return lines[:height]
}

// deskActivity says in plain words what the agent is doing, from the hub's activity record.
func (m DashboardModel) deskActivity(agent *hub.AgentState, task *hub.TaskRecord) (string, lipgloss.Style) {
	act := agent.Activity
	switch {
	case agent.Attached:
		return "A person is using this agent's own CLI", active
	case agent.Status == "LIMITED" || agent.Status == "NEEDS_HUMAN":
		_, label := unavailable(agent)
		return "Skipped by routing (" + label + "): " + oneLine(agent.Unavailable), warning
	case agent.Status == "ERROR":
		if task != nil && task.Error != "" {
			return "Failed: " + oneLine(task.Error), danger
		}
		return "Last run failed", danger
	case agent.Status != "WORKING" && agent.Status != "PLANNING":
		return "Idle", muted
	}
	label := oneLine(act.Label)
	switch act.Kind {
	case "thinking":
		return "Thinking", warning
	case "tool":
		return "Using " + label, warning
	case "edit":
		return "Editing " + label, warning
	case "command":
		return "Running " + label, warning
	case "working":
		return "Working: " + label, warning
	case "waiting":
		return capitalize(label), muted
	}
	return "Working", warning
}

func deskTaskLine(task *hub.TaskRecord, agent *hub.AgentState, busy bool, width int) string {
	if task == nil {
		return "  " + muted.Render("No task yet")
	}
	title := firstLine(task.Task)
	if busy {
		clock := ""
		if !agent.TaskStartTime.IsZero() {
			clock = elapsed(agent.TaskStartTime)
		}
		return joinEnds("  "+muted.Render("Task ")+title, muted.Render(clock), width)
	}
	outcome := task.Status
	if task.Duration != "" {
		outcome += " " + task.Duration
	}
	return "  " + muted.Render("Last task ") + title + muted.Render(" ("+outcome+")")
}

// deskRequester names who asked for the task and the plan step it belongs to, if any.
func (m DashboardModel) deskRequester(agent *hub.AgentState, task *hub.TaskRecord, busy bool) string {
	if task == nil || !busy {
		return ""
	}
	text := "Asked by " + m.displayName(task.From)
	for i, step := range m.flow {
		if step.Agent == agent.ID && step.Status == "running" {
			text += fmt.Sprintf(" · step %d of %d", i+1, len(m.flow))
			break
		}
	}
	return text
}

func (m DashboardModel) displayName(id string) string {
	switch id {
	case "", "user":
		return "you"
	}
	if a := m.agentByID(id); a != nil {
		return agentName(a)
	}
	return safeText(id)
}

// deskTask is the running task, or the latest one for an idle agent.
func (m DashboardModel) deskTask(agent *hub.AgentState) *hub.TaskRecord {
	if agent.ActiveTaskID != "" {
		for i := len(m.tasks) - 1; i >= 0; i-- {
			if m.tasks[i].ID == agent.ActiveTaskID {
				return &m.tasks[i]
			}
		}
	}
	return m.latestTaskFor(agent.ID)
}

// deskOutput prefers the streamed text, which is newer than the polled task record.
func (m DashboardModel) deskOutput(agent *hub.AgentState, task *hub.TaskRecord) string {
	if lt, ok := m.live[agent.ID]; ok && (task == nil || lt.taskID == task.ID) && strings.TrimSpace(lt.text) != "" {
		return lt.text
	}
	if task == nil {
		return ""
	}
	if task.LiveOutput != "" && isLive(*task) {
		return task.LiveOutput
	}
	return task.Output
}

func (m DashboardModel) deskWorkspace(agent *hub.AgentState) string {
	ws := safeText(agent.Workspace)
	switch {
	case ws == "":
		return ""
	case ws == m.projectRoot:
		return "project root"
	case m.projectRoot != "" && strings.HasPrefix(ws, m.projectRoot+"/"):
		return "worktree " + strings.TrimPrefix(ws, m.projectRoot+"/")
	}
	return "worktree " + ws
}

func deskTail(text string, n int) []string {
	var out []string
	lines := strings.Split(safeText(text), "\n")
	for i := len(lines) - 1; i >= 0 && len(out) < n; i-- {
		if line := oneLine(lines[i]); line != "" {
			out = append([]string{line}, out...)
		}
	}
	return out
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func oneLine(s string) string { return strings.Join(strings.Fields(safeText(s)), " ") }

func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if line = oneLine(line); line != "" {
			return line
		}
	}
	return ""
}

// joinEnds puts right at the far edge of width, truncating left first so the state word is never lost.
func joinEnds(left, right string, width int) string {
	room := width - ansi.StringWidth(right) - 1
	if right == "" {
		return ansi.Truncate(left, width, "…")
	}
	left = ansi.Truncate(left, max(0, room), "…")
	return left + strings.Repeat(" ", max(1, width-ansi.StringWidth(left)-ansi.StringWidth(right))) + right
}
