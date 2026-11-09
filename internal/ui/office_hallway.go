package ui

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/racconrad/ohagents/internal/hub"
)

const (
	hallwayTasks    = 12 // newest tasks and messages scanned for hand-offs
	hallwayMessages = 30
)

type handoff struct {
	at       time.Time
	from, to string
	text     string
}

// handoffs lists recent exchanges between agents, oldest first: tasks handed out, their outcomes, and
// workers asking the orchestrator on the team channel. It reads only the lists the model already holds.
func (m DashboardModel) handoffs(limit int) []handoff {
	var out []handoff
	for _, t := range m.tasks[max(0, len(m.tasks)-hallwayTasks):] {
		if t.From == "" || t.To == "" {
			continue
		}
		out = append(out, handoff{t.CreatedAt, t.From, t.To, firstLine(t.Task)})
		if !hub.TaskOpen(t) {
			out = append(out, handoff{t.CompletedAt, t.To, t.From, taskOutcome(t)})
		}
	}
	for _, c := range m.chatHistory[max(0, len(m.chatHistory)-hallwayMessages):] {
		if c.Channel == "team" && c.Kind == "final" && c.Sender == "worker" && c.AgentID != "" {
			out = append(out, handoff{c.CreatedAt, c.AgentID, m.activeLeaderID, firstLine(strings.Replace(c.Text, "asks the orchestrator: ", "asks: ", 1))})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].at.Before(out[j].at) })
	return out[max(0, len(out)-limit):]
}

// taskOutcome is how a task came back: its status and duration, then the first line of what it returned.
func taskOutcome(t hub.TaskRecord) string {
	text := t.Status
	if t.Duration != "" {
		text += " " + t.Duration
	}
	detail := t.Error
	if detail == "" {
		detail = t.Output
	}
	if line := firstLine(detail); line != "" {
		text += " · " + line
	}
	return text
}

func (m DashboardModel) hallway(width, lines int) []string {
	out := []string{heading.Render("Hallway") + "  " + muted.Render("latest hand-offs, newest last")}
	feed := m.handoffs(lines)
	if len(feed) == 0 {
		return append(out, muted.Render("No hand-offs yet. Delegated work and replies show up here."))
	}
	for _, h := range feed {
		stamp := "     "
		if !h.at.IsZero() {
			stamp = h.at.Format("15:04")
		}
		route := fmt.Sprintf("%s → %s", m.displayName(h.from), m.displayName(h.to))
		out = append(out, muted.Render(stamp+"  ")+route+"  "+muted.Render(h.text))
	}
	return out
}
