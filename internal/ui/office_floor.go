package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/hub"
)

// officeFloorView renders the 2D interactive virtual office floorplan.
func (m DashboardModel) officeFloorView(layout dashboardLayout) string {
	width, height := m.width, layout.bodyHeight
	lines := []string{m.officeFloorHeader(width), ""}

	if len(m.agents) == 0 {
		lines = append(lines, m.officeEmpty()...)
		return fitView(strings.Join(lines, "\n"), width, height)
	}

	idleAgents, planningAgents, workingAgents := m.categorizeAgents()

	// Top Section: Lounge (Left) + Conference (Right) side-by-side or stacked
	halfW := max(30, (width-3)/2)
	loungeLines := m.renderLoungeZone(idleAgents, halfW)
	confLines := m.renderConferenceZone(planningAgents, halfW)

	maxTopH := max(len(loungeLines), len(confLines))
	for i := 0; i < maxTopH; i++ {
		left := ""
		if i < len(loungeLines) {
			left = loungeLines[i]
		}
		right := ""
		if i < len(confLines) {
			right = confLines[i]
		}
		if width >= 70 {
			lines = append(lines, padLine(left, halfW)+"   "+padLine(right, halfW))
		} else {
			if left != "" {
				lines = append(lines, left)
			}
			if right != "" && i == maxTopH-1 {
				lines = append(lines, confLines...)
			}
		}
	}

	lines = append(lines, "")
	// Corridor / Transit Section
	lines = append(lines, m.renderCorridorZone(width)...)
	lines = append(lines, "")

	// Lower Section: Workstations Desks
	lines = append(lines, m.renderWorkstationsZone(workingAgents, width)...)

	return fitView(strings.Join(lines, "\n"), width, height)
}

func (m DashboardModel) officeFloorHeader(width int) string {
	var working, idle, planning int
	for _, a := range m.agents {
		switch {
		case a.Status == "WORKING":
			working++
		case a.Status == "PLANNING":
			planning++
		default:
			idle++
		}
	}

	left := heading.Render(" Virtual Office") + " " + active.Render("[Floor View]") + "  " +
		muted.Render(fmt.Sprintf("%d total · %d working · %d lounge · %d conference", len(m.agents), working, idle, planning))

	right := accent.Render("[v]") + muted.Render(" toggle grid │ ") +
		accent.Render("[Tab]") + muted.Render(" select │ ") +
		accent.Render("[Enter]") + muted.Render(" chat │ ") +
		accent.Render("[Esc]") + muted.Render(" exit")

	if gap := width - ansi.StringWidth(left) - ansi.StringWidth(right); gap >= 2 {
		return left + strings.Repeat(" ", gap) + right
	}
	return left
}

func (m DashboardModel) categorizeAgents() (idle, planning, working []*hub.AgentState) {
	for _, a := range m.agents {
		switch {
		case a.Status == "WORKING":
			working = append(working, a)
		case a.Status == "PLANNING":
			planning = append(planning, a)
		default:
			idle = append(idle, a)
		}
	}
	return
}

func (m DashboardModel) renderLoungeZone(agents []*hub.AgentState, width int) []string {
	var out []string
	topBorder := "┌─  Coffee & Break Lounge "
	if pad := width - ansi.StringWidth(topBorder) - 1; pad > 0 {
		topBorder += strings.Repeat("─", pad) + "┐"
	} else {
		topBorder += "┐"
	}
	out = append(out, heading.Render(topBorder))
	out = append(out, "│ "+muted.Render(" Watercooler   Espresso Bar")+padToEdge(width-3-ansi.StringWidth(muted.Render(" Watercooler   Espresso Bar")))+"│")

	if len(agents) == 0 {
		out = append(out, "│ "+muted.Render("Quiet break room — all agents are at work")+padToEdge(width-3-ansi.StringWidth(muted.Render("Quiet break room — all agents are at work")))+"│")
	} else {
		for _, a := range agents {
			sprite := m.floorSprite(a)
			marker := "  "
			if a.ID == m.selectedAgentID {
				marker = "> "
			}
			label := fmt.Sprintf("%s%s @%s · %s", marker, sprite, agentName(a), safeText(a.Role))
			line := "│ "
			if a.ID == m.selectedAgentID {
				line += selected.Render(padLine(label, width-4))
			} else {
				line += padLine(label, width-4)
			}
			line += " │"
			out = append(out, line)
		}
	}

	botBorder := "└" + strings.Repeat("─", max(2, width-2)) + "┘"
	out = append(out, muted.Render(botBorder))
	return out
}

func (m DashboardModel) renderConferenceZone(agents []*hub.AgentState, width int) []string {
	var out []string
	topBorder := "┌─  Conference & Planning Table "
	if pad := width - ansi.StringWidth(topBorder) - 1; pad > 0 {
		topBorder += strings.Repeat("─", pad) + "┐"
	} else {
		topBorder += "┐"
	}
	out = append(out, heading.Render(topBorder))
	out = append(out, "│ "+muted.Render(" Central Strategy & Design Table")+padToEdge(width-3-ansi.StringWidth(muted.Render(" Central Strategy & Design Table")))+"│")

	if len(agents) == 0 {
		out = append(out, "│ "+muted.Render("Table clear — no active planning sessions")+padToEdge(width-3-ansi.StringWidth(muted.Render("Table clear — no active planning sessions")))+"│")
	} else {
		for _, a := range agents {
			sprite := m.floorSprite(a)
			marker := "  "
			if a.ID == m.selectedAgentID {
				marker = "> "
			}
			label := fmt.Sprintf("%s%s @%s · planning", marker, sprite, agentName(a))
			line := "│ "
			if a.ID == m.selectedAgentID {
				line += selected.Render(padLine(label, width-4))
			} else {
				line += padLine(label, width-4)
			}
			line += " │"
			out = append(out, line)
		}
	}

	botBorder := "└" + strings.Repeat("─", max(2, width-2)) + "┘"
	out = append(out, muted.Render(botBorder))
	return out
}

func (m DashboardModel) renderCorridorZone(width int) []string {
	title := "  Corridors & Active Transit "
	halfPad := max(0, (width-ansi.StringWidth(title))/2)
	border := strings.Repeat("═", halfPad) + title + strings.Repeat("═", max(0, width-halfPad-ansi.StringWidth(title)))

	lines := []string{muted.Render(border)}

	// Find active handoffs to animate runner
	feed := m.handoffs(2)
	if len(feed) > 0 {
		h := feed[len(feed)-1]
		runnerFrames := []string{"[ 󰒋 → ]", "[ → 󰒋 ]", "[ 󰒋 ─ ]", "[ ─ 󰒋 ]"}
		runner := runnerFrames[m.frame%len(runnerFrames)]
		transitText := fmt.Sprintf("  %s %s ──( task: %s )──> %s", runner, m.displayName(h.from), ansi.Truncate(h.text, max(10, width-45), "…"), m.displayName(h.to))
		lines = append(lines, active.Render(padLine(transitText, width)))
	} else {
		runnerFrames := []string{"      ... ", "      ... ", "      ... ", "      ... "}
		lines = append(lines, muted.Render(runnerFrames[m.frame%len(runnerFrames)]+"aisles clear · agents in motion between desks"))
	}
	return lines
}

func (m DashboardModel) renderWorkstationsZone(agents []*hub.AgentState, width int) []string {
	var lines []string
	lines = append(lines, heading.Render(" Workstations & Code Desks"))

	if len(agents) == 0 {
		lines = append(lines, muted.Render("  All desks currently unoccupied."))
		return lines
	}

	deskW := min(46, max(30, (width-2)/max(1, min(len(agents), 3))))
	cols := max(1, width/(deskW+2))

	rows := (len(agents) + cols - 1) / cols
	for r := 0; r < rows; r++ {
		var rowDesks [][]string
		for c := 0; c < cols; c++ {
			idx := r*cols + c
			if idx < len(agents) {
				rowDesks = append(rowDesks, m.renderWorkstationDesk(agents[idx], deskW))
			}
		}

		maxH := 0
		for _, d := range rowDesks {
			if len(d) > maxH {
				maxH = len(d)
			}
		}

		for lineIdx := 0; lineIdx < maxH; lineIdx++ {
			rowStr := ""
			for _, d := range rowDesks {
				cell := ""
				if lineIdx < len(d) {
					cell = d[lineIdx]
				}
				rowStr += padLine(cell, deskW) + "  "
			}
			lines = append(lines, strings.TrimRight(rowStr, " "))
		}
		lines = append(lines, "")
	}

	return lines
}

func (m DashboardModel) renderWorkstationDesk(a *hub.AgentState, width int) []string {
	var desk []string
	sprite := m.floorSprite(a)
	marker := "  "
	if a.ID == m.selectedAgentID {
		marker = "> "
	}

	top := fmt.Sprintf("┌─  %s%s ", marker, agentName(a))
	if pad := width - ansi.StringWidth(top) - 1; pad > 0 {
		top += strings.Repeat("─", pad) + "┐"
	} else {
		top += "┐"
	}

	if a.ID == m.selectedAgentID {
		desk = append(desk, selected.Render(top))
	} else {
		desk = append(desk, heading.Render(top))
	}

	// Status and sprite line
	stateLine := fmt.Sprintf("│ %s %s", sprite, warning.Render("working"))
	desk = append(desk, padLine(stateLine, width-1)+"│")

	// Task / activity line
	task := m.deskTask(a)
	taskLabel := "idle"
	if task != nil && task.Task != "" {
		taskLabel = ansi.Truncate(firstLine(task.Task), width-5, "…")
	}
	desk = append(desk, "│ "+muted.Render(taskLabel)+padToEdge(width-ansi.StringWidth(taskLabel)-3)+"│")

	// Live activity phrase
	phrase, pStyle := m.deskActivity(a, task)
	phraseLine := "│ " + pStyle.Render(ansi.Truncate(phrase, width-5, "…"))
	desk = append(desk, padLine(phraseLine, width-1)+"│")

	// Token usage
	used := a.TokensUsed + a.ReservedTokens + a.UnverifiedTokens
	tokLine := fmt.Sprintf("│ %s tok", fmtTokens(used))
	desk = append(desk, padLine(tokLine, width-1)+"│")

	bot := "└" + strings.Repeat("─", max(2, width-2)) + "┘"
	desk = append(desk, muted.Render(bot))
	return desk
}

func (m DashboardModel) floorSprite(a *hub.AgentState) string {
	switch {
	case a.Status == "LIMITED":
		return warning.Render("(-_-) ")
	case a.Status == "NEEDS_HUMAN":
		return warning.Bold(true).Render("(?.?) ")
	case a.Status == "ERROR":
		return danger.Render("(x.x) 󰅚")
	case a.Attached:
		return active.Render("(•.•) ◆")
	case a.Attention:
		return warning.Bold(true).Render("(!_!) 󰀦")
	case a.Status == "PLANNING":
		sprites := []string{"(•_•) 󰒋", "(•o•) 󰒋", "(•_•) 󰈔", "(•-•) 󰒋"}
		return accent.Render(sprites[m.frame%len(sprites)])
	case a.Status == "WORKING":
		sprites := []string{"(>.<)  ", "(o.o)  ", "(>.o)  ", "(o.<)  "}
		return warning.Render(sprites[m.frame%len(sprites)])
	default:
		sprites := []string{"(-.-) ", "(o.o) ", "(˘▽˘)旦", "(o_o) "}
		return muted.Render(sprites[m.frame%len(sprites)])
	}
}

func padToEdge(space int) string {
	if space <= 0 {
		return ""
	}
	return strings.Repeat(" ", space)
}
