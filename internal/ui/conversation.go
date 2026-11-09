package ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/racconrad/ohagents/internal/hub"
)

func (m DashboardModel) historyContent() string {
	content := m.historyBase()
	if live := m.liveLines(); live != "" {
		content += "\n" + live + "\n"
	}
	if typing := m.typingLines(); typing != "" {
		content += "\n" + typing
	}
	if queued := m.queueLines(); queued != "" {
		content += "\n" + queued
	}
	return content
}

// historyBase renders the stored conversation; it is cached because streaming tokens never change it.
func (m DashboardModel) historyBase() string {
	labels := m.senderLabels()
	key := histKey{m.visKey(), m.viewport.Width, m.projectRoot, m.msgCursor, m.labelsKey(labels)}
	if c := m.cache; c != nil && c.histOK && c.histKey == key {
		return c.hist
	}
	visible := m.visible()
	content := renderVisible(visible, m.viewport.Width, m.projectRoot, m.msgCursor, labels, m.cache)
	if m.focusedChatAgentID != "" && len(visible) == 0 {
		content = muted.Render("No interactions yet. Send a message to this agent.")
	}
	if m.cache != nil {
		m.cache.hist, m.cache.histKey, m.cache.histOK = content, key, true
	}
	return content
}

func (m DashboardModel) queueLines() string {
	var lines []string
	for index, item := range m.queue {
		if m.focusedChatAgentID != "" && item.To != m.focusedChatAgentID {
			continue
		}
		lines = append(lines, warning.Render(fmt.Sprintf("󰔟 queued %d/%d", index+1, len(m.queue)))+muted.Render(" "+safeText(item.To)+": "+safeText(item.Task)))
	}
	if len(lines) > 0 {
		lines = append(lines, muted.Render("Use /cancel to cancel queued tasks."))
	}
	return strings.Join(lines, "\n")
}

// visibleMessages are the messages shown in the conversation, in order.
func visibleMessages(messages []hub.ChatMessage) []hub.ChatMessage {
	var out []hub.ChatMessage
	for _, message := range messages {
		if conversationMessage(message) {
			out = append(out, message)
		}
	}
	return out
}

func isUserMessage(message hub.ChatMessage) bool {
	return message.Sender == "user" || message.Kind == "user"
}

func (m DashboardModel) typingLines() string {
	if !m.connected || m.pendingPlan {
		return ""
	}
	dots := []string{"·  ", "·· ", "···", "   "}[m.frame%4]
	var lines []string
	seen := map[string]bool{}
	for _, agent := range m.agents {
		if m.focusedChatAgentID != "" && agent.ID != m.focusedChatAgentID {
			continue
		}
		if strings.TrimSpace(m.live[agent.ID].text) != "" {
			seen[agent.ID] = true
			continue
		}
		isWorking := agent.Status == "WORKING" || agent.Status == "PLANNING"
		isLeaderPlanning := m.planning && agent.ID == m.activeLeaderID
		if isWorking || isLeaderPlanning {
			seen[agent.ID] = true
			lines = append(lines, accent.Render(agentGlyph(agent)+" "+agentName(agent))+muted.Render(" is typing "+dots))
		}
	}
	if m.planning && !seen[m.activeLeaderID] && m.activeLeaderID != "" && (m.focusedChatAgentID == "" || m.focusedChatAgentID == m.activeLeaderID) {
		name := safeText(m.activeLeaderID)
		if agent := m.agentByID(m.activeLeaderID); agent != nil {
			name = agentName(agent)
		}
		lines = append(lines, accent.Render(name)+muted.Render(" is typing "+dots))
	}
	return strings.Join(lines, "\n")
}

func indentText(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i := range lines {
		if lines[i] != "" {
			lines[i] = prefix + lines[i]
		}
	}
	return strings.Join(lines, "\n")
}

func renderChatHistory(messages []hub.ChatMessage, width int, root string, selected int, labels map[string]string) string {
	return renderVisible(visibleMessages(messages), width, root, selected, labels, nil)
}

func renderVisible(messages []hub.ChatMessage, width int, root string, selected int, labels map[string]string, cache *viewCache) string {
	var builder strings.Builder
	for index, message := range messages {
		marker := "  "
		if index == selected {
			marker = accent.Render("▌ ")
		}
		timestamp := ""
		if !message.CreatedAt.IsZero() {
			timestamp = "  " + message.CreatedAt.Format("15:04")
		}
		if message.Kind == "route" {
			header := active.Bold(true).Render("󰚩 [Orquestador → Asignación]")
			fmt.Fprintf(&builder, "%s%s ↳ %s\n\n", marker, header, safeText(message.Text))
			continue
		}
		if message.Kind == "flow" {
			header := accent.Bold(true).Render("󰄬 [Worker → Cierre de Proceso]")
			fmt.Fprintf(&builder, "%s%s %s\n\n", marker, header, safeText(message.Text))
			continue
		}
		if isUserMessage(message) {
			header := active.Bold(true).Render("❯ You") + muted.Render(timestamp)
			fmt.Fprintf(&builder, "%s%s\n%s\n\n", marker, header, cache.body(message.Text, width, root))
		} else {
			sender := "Assistant"
			if message.AgentID != "" {
				sender = safeText(message.AgentID)
				if label, ok := labels[message.AgentID]; ok {
					sender = label
				}
			}
			header := accent.Bold(true).Render("● "+sender) + muted.Render(timestamp)
			fmt.Fprintf(&builder, "%s%s\n%s\n\n", marker, header, cache.body(message.Text, width, root))
		}
	}
	if builder.Len() == 0 {
		return heading.Render("● kagents (OpenCode / Claude Code Mode)") + "\n\n" +
			muted.Render(" ❯ Ask or discuss architecture with the Lead Orchestrator\n ❯ Delegate subtasks with @<agent> #<skill> (e.g. @scout #codegraph, @scribe #archify)\n ❯ Type / for commands (/help, /clear, /skills, /flow, /tokens)")
	}
	return builder.String()
}

// taskTelemetry matches the hub's own "task-N -> agent" and "task-N completed:" notes, not prose that merely starts with "task-".
var taskTelemetry = regexp.MustCompile(`^task-\d+ +(->|completed:)`)

func conversationMessage(message hub.ChatMessage) bool {
	switch message.Kind {
	case "user", "chat", "final", "route", "flow", "result":
		return true
	case "planning", "telemetry":
		return false
	}
	if message.Sender == "user" {
		return true
	}
	text := strings.TrimSpace(message.Text)
	lower := strings.ToLower(text)
	if strings.HasPrefix(lower, "orchestrator online with") || strings.HasPrefix(lower, "completed ") && strings.Contains(lower, "planned steps") {
		return false
	}
	if taskTelemetry.MatchString(lower) {
		return false
	}
	var plan struct {
		Steps json.RawMessage `json:"steps"`
	}
	trimmed := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(text, "```json"), "```"), "```"))
	// Only a JSON object can carry steps, so most chat text skips the parse.
	if strings.HasPrefix(trimmed, "{") && json.Unmarshal([]byte(trimmed), &plan) == nil && bytes.HasPrefix(plan.Steps, []byte("[")) {
		return false
	}
	return true
}

// senderLabels names each agent with its role, e.g. "Scout · worker", so a reply says who gave it.
func (m DashboardModel) senderLabels() map[string]string {
	labels := make(map[string]string, len(m.agents))
	for _, agent := range m.agents {
		role := "worker"
		if agent.ID == m.activeLeaderID {
			role = "orchestrator"
		}
		labels[agent.ID] = agentName(agent) + " · " + role
	}
	return labels
}
