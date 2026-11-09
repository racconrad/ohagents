package ui

import (
	"fmt"
	"sort"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/hub"
)

func (m *DashboardModel) openAgentChat(id string) tea.Cmd {
	if m.agentByID(id) == nil {
		m.err = fmt.Errorf("unknown agent %q; use /chat <agent-id>", id)
		return nil
	}
	m.focusedChatAgentID, m.msgCursor, m.sidebarFocused = id, -1, false
	m.viewport.GotoBottom()
	return m.textInput.Focus()
}

func (m DashboardModel) conversationHistory() []hub.ChatMessage {
	if m.focusedChatAgentID != "" {
		var messages []hub.ChatMessage
		// Counted, not a set: two identical replies are two messages, each cancelling one task output.
		responses := make(map[string]int)
		for _, message := range m.chatHistory {
			if message.AgentID == m.focusedChatAgentID {
				messages = append(messages, message)
				if !isUserMessage(message) {
					responses[message.Text]++
				}
			}
		}
		for _, task := range m.tasks {
			if task.To != m.focusedChatAgentID {
				continue
			}
			request := hub.ChatMessage{Kind: "user", Sender: task.From, AgentID: task.To, Text: task.Task, CreatedAt: task.CreatedAt}
			messages = append(messages, request)
			output := task.Output
			if output == "" {
				output = task.LiveOutput
			}
			completedAt := task.CompletedAt
			if completedAt.IsZero() {
				completedAt = task.CreatedAt
			}
			for _, text := range []string{output, task.Error} {
				if text == "" {
					continue
				}
				if responses[text] > 0 {
					responses[text]--
					continue
				}
				messages = append(messages, hub.ChatMessage{Kind: "chat", AgentID: task.To, Text: text, CreatedAt: completedAt})
			}
		}
		sort.SliceStable(messages, func(i, j int) bool { return messages[i].CreatedAt.Before(messages[j].CreatedAt) })
		return messages
	}

	if m.chatScope == "direct" {
		var messages []hub.ChatMessage
		for _, message := range m.chatHistory {
			if message.Channel == "team" {
				continue
			}
			// A worker reply the hub put on the direct channel is addressed to the user; older history without a channel stays hidden.
			if message.AgentID != "" && message.AgentID != m.activeLeaderID && !isUserMessage(message) && message.Channel != "direct" {
				continue
			}
			messages = append(messages, message)
		}
		return messages
	}

	return m.chatHistory
}

func (m DashboardModel) targetBadge() string {
	label, unread := m.targetLabel(), m.unreadSummary()
	if unread == "" {
		return label
	}
	// Keep the unread marker on the same row as the label.
	if room := m.viewport.Width - ansi.StringWidth(unread) - 2; m.viewport.Width > 0 && ansi.StringWidth(label) > room {
		label = ansi.Truncate(label, max(1, room), "…")
	}
	return label + "  " + warning.Render(unread)
}

func (m DashboardModel) targetLabel() string {
	id, label := m.activeLeaderID, "Orchestrator"
	if m.focusedChatAgentID != "" {
		id, label = m.focusedChatAgentID, "Agent Chat"
	}
	agent := m.agentByID(id)
	if agent == nil {
		return heading.Render(label + ": waiting for hub")
	}
	model := agent.Model
	if m.focusedChatAgentID == "" && m.activeLeaderModel != "" {
		model = m.activeLeaderModel
	}
	if m.focusedChatAgentID != "" {
		return heading.Render(fmt.Sprintf("%s: %s · %s · effort %s", label, agentName(agent), safeText(model), effortWord(agent)))
	}
	scopeBadge := "󰚩 Direct"
	if m.chatScope == "team" {
		scopeBadge = "󰒋 Team"
	}
	return heading.Render(fmt.Sprintf("[%s] %s: %s · %s · effort %s", scopeBadge, label, agentName(agent), safeText(model), effortWord(agent)))
}
