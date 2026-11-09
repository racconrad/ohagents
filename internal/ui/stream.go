package ui

import (
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
)

const liveTextLimit = 8192

const liveGracePolls = 3 // status polls a finished task's live text may outlive, when no final message ever names it

type liveText struct {
	taskID, text string
	cut          bool   // the start of the answer fell off the tail cap
	lastID       uint64 // newest stream event applied, so a replayed event is not applied twice
	idle         int    // consecutive polls that saw the task not running
}

type streamStartedMsg struct{ events <-chan tea.Msg }
type streamEventMsg hub.StreamEvent

// startStream keeps one SSE connection to the hub alive, reconnecting until the process exits.
func startStream(hubURL string) tea.Cmd {
	return func() tea.Msg {
		events := make(chan tea.Msg, 256)
		go newStreamClient(hubURL, events).run()
		return streamStartedMsg{events}
	}
}

func waitStream(events <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg { return <-events }
}

func (m *DashboardModel) applyStream(ev streamEventMsg) {
	if ev.Done {
		return
	}
	if m.live == nil {
		m.live = map[string]liveText{}
	}
	cur := m.live[ev.AgentID]
	if cur.taskID != ev.TaskID {
		cur = liveText{taskID: ev.TaskID}
	}
	if ev.ID != 0 && ev.ID <= cur.lastID {
		return
	}
	cur.lastID = max(cur.lastID, ev.ID)
	cur.text += ev.Text
	if len(cur.text) > liveTextLimit {
		cur.cut = true
		tail := cur.text[len(cur.text)-liveTextLimit:]
		for len(tail) > 0 && !utf8.RuneStart(tail[0]) {
			tail = tail[1:]
		}
		cur.text = tail
	}
	m.live[ev.AgentID] = cur
}

// dropFinishedLive removes streamed text only once the final message for its task is in the model, so a
// poll that races ahead of the message never blanks an answer. Tasks that never get a final message
// (plan steps) are dropped after liveGracePolls polls.
func (m *DashboardModel) dropFinishedLive() {
	for id, lt := range m.live {
		task := m.taskByID(lt.taskID)
		if task != nil && task.Status == "running" {
			lt.idle = 0
		} else if lt.idle++; lt.idle >= liveGracePolls || (task != nil && m.finalShown(*task)) {
			delete(m.live, id)
			continue
		}
		m.live[id] = lt
	}
}

func (m DashboardModel) taskByID(id string) *hub.TaskRecord {
	for i := range m.tasks {
		if m.tasks[i].ID == id {
			return &m.tasks[i]
		}
	}
	return nil
}

// finalShown reports whether the hub's final message for a finished task has arrived.
func (m DashboardModel) finalShown(task hub.TaskRecord) bool {
	if task.CompletedAt.IsZero() {
		return false
	}
	for i := len(m.chatHistory) - 1; i >= 0 && !m.chatHistory[i].CreatedAt.Before(task.CompletedAt); i-- {
		if c := m.chatHistory[i]; c.Kind == "final" && c.AgentID == task.To {
			return true
		}
	}
	return false
}

func (m DashboardModel) liveLines() string {
	var out []string
	for _, agent := range m.agents {
		lt, ok := m.live[agent.ID]
		if !ok || strings.TrimSpace(lt.text) == "" {
			continue
		}
		if m.focusedChatAgentID != "" && agent.ID != m.focusedChatAgentID {
			continue
		}
		header := accent.Bold(true).Render("● " + agentName(agent))
		var note string
		if lt.cut {
			note = muted.Render("  ... earlier output truncated; the full answer appears when the task ends") + "\n"
		}
		body := renderMarkdown(safeText(lt.text), max(10, m.viewport.Width-6), m.projectRoot)
		out = append(out, "  "+header+"\n"+note+indentText(body, "  ")+muted.Render(" ▍"))
	}
	return strings.Join(out, "\n\n")
}
