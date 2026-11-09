package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const panelRecent = 5

// panelMode draws a status board instead of the raw output stream. --log turns it off.
var panelMode = true

// renderPanel is a snapshot of one agent: what it does now, what it just did, and what it costs.
func renderPanel(snapshot statusSnapshot, agentID string, width int, now time.Time) string {
	width = max(40, width)
	dim := lipgloss.NewStyle().Faint(true)
	bold := lipgloss.NewStyle().Bold(true)
	clip := func(s string) string { return ansi.Truncate(terminalText(strings.Join(strings.Fields(s), " ")), width-4, "…") }
	var lines []string
	for _, a := range snapshot.Agents {
		if a.ID != agentID {
			continue
		}
		accent := lipgloss.NewStyle().Bold(true)
		if st, ok := providerStyles[strings.ToLower(a.App)]; ok {
			accent = st.accent.Bold(true)
		}
		state := a.Status
		if a.Attached {
			state = "ATTACHED"
		}
		name := a.ID
		if a.Name != "" {
			name = a.Name + " (" + a.ID + ")"
		}
		lines = append(lines, accent.Render("▌ "+terminalText(name))+"  "+bold.Render(terminalText(state)), dim.Render("  "+terminalText(a.App+" · "+a.Model+" · "+a.Connection)))
		if a.ActiveTask != "" {
			lines = append(lines, "", bold.Render("Now ")+clip(a.ActiveTask), dim.Render("  running "+since(a.TaskStartTime, now)+process(a.PID, a.ProcessState, a.LastActivityAt, now)))
		} else {
			lines = append(lines, "", dim.Render("Idle"))
		}
		if a.UsageKnown && a.TokenLimit > 0 {
			lines = append(lines, dim.Render(fmt.Sprintf("  tokens %d / %d", a.TokensUsed, a.TokenLimit)))
		}
	}
	if len(lines) == 0 {
		return fmt.Sprintf("agent %q not found in hub configuration\n", terminalText(agentID))
	}
	var mine []int
	for i, t := range snapshot.Tasks {
		if t.To == agentID {
			mine = append(mine, i)
		}
	}
	for n := len(mine) - 1; n >= 0; n-- {
		if t := snapshot.Tasks[mine[n]]; t.LiveOutput != "" && (t.Status == "running" || t.Status == "working") {
			lines = append(lines, "", dim.Render("Last output"))
			for _, l := range lastLines(t.LiveOutput, 4) {
				lines = append(lines, "  "+clip(l))
			}
			if used := activityText(t); used != "" {
				lines = append(lines, dim.Render("  "+clip(used)))
			}
			break
		}
	}
	lines = append(lines, "", dim.Render("Recent"))
	shown := 0
	for n := len(mine) - 1; n >= 0 && shown < panelRecent; n-- {
		t := snapshot.Tasks[mine[n]]
		mark := map[string]string{"completed": "✓", "failed": "✗", "canceled": "–"}[t.Status]
		if mark == "" {
			mark = "…"
		}
		lines = append(lines, fmt.Sprintf("  %s %s %s %s", mark, terminalText(t.ID), dim.Render(terminalText(t.Duration)), clip(t.Task)))
		shown++
	}
	if shown == 0 {
		lines = append(lines, dim.Render("  no tasks yet"))
	}
	lines = append(lines, "", dim.Render("press o to open the original CLI here; exit it to come back"))
	return strings.Join(lines, "\n") + "\n"
}

func since(start, now time.Time) string {
	if start.IsZero() {
		return "just now"
	}
	return now.Sub(start).Round(time.Second).String()
}

func process(pid int, state string, last, now time.Time) string {
	if pid == 0 {
		return ""
	}
	out := fmt.Sprintf(" · pid %d %s", pid, terminalText(state))
	if !last.IsZero() {
		out += " · active " + now.Sub(last).Round(time.Second).String() + " ago"
	}
	return out
}

func lastLines(text string, n int) []string {
	var out []string
	for _, l := range strings.Split(terminalText(text), "\n") {
		if strings.TrimSpace(l) != "" {
			out = append(out, l)
		}
	}
	return out[max(0, len(out)-n):]
}

// paintPanel redraws in place so the board does not scroll.
func paintPanel(out interface{ Write([]byte) (int, error) }, panel string) {
	body := strings.ReplaceAll(panel, "\n", "\x1b[K\n")
	_, _ = fmt.Fprint(out, "\x1b[H"+body+"\x1b[J")
}
