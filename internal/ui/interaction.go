package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *DashboardModel) handleKey(msg tea.KeyMsg) (bool, tea.Cmd) {
	if msg.Type == tea.KeyCtrlC || msg.String() == "ctrl+c" {
		return true, tea.Quit
	}
	if m.cancelTaskID != "" {
		switch msg.String() {
		case "y", "Y":
			id := m.cancelTaskID
			m.cancelTaskID = ""
			return true, postAction(m.hubURL, "/tasks/cancel", map[string]string{"task_id": id})
		case "n", "N", "esc":
			m.cancelTaskID = ""
			m.notice = "Cancellation aborted"
			return true, nil
		default:
			return true, nil
		}
	}
	if m.form != nil {
		return true, m.formKey(msg)
	}
	if m.picker != nil {
		return true, m.pickerKey(msg)
	}
	if msg.Type == tea.KeyCtrlK {
		m.palettePicker()
		return true, nil
	}
	if msg.Type == tea.KeyCtrlA {
		m.openActionsMenu()
		return true, nil
	}
	if m.office {
		return m.officeKey(msg)
	}
	if msg.Type == tea.KeyCtrlB || msg.String() == "ctrl+b" {
		m.sidebarHidden = !m.sidebarHidden
		return true, nil
	}
	if m.dropdown != nil && m.dropdown.active {
		switch msg.Type {
		case tea.KeyEsc:
			m.dropdown = nil
			return true, nil
		case tea.KeyUp:
			m.dropdown.prev()
			return true, nil
		case tea.KeyDown:
			m.dropdown.next()
			return true, nil
		case tea.KeyTab:
			if item, ok := m.dropdown.current(); ok {
				val := item.value
				if m.dropdown.kind == "complete-file" {
					if !strings.HasSuffix(val, "/") {
						if isImageFile(val) {
							val = "[imagen: " + val + "] "
						} else {
							val = "[archivo: " + val + "] "
						}
					}
				} else if !strings.HasSuffix(val, "/") && !strings.HasSuffix(val, " ") {
					val += " "
				}
				m.applyCompletion(val)
			}
			m.dropdown = nil
			return true, nil
		}
	}
	if m.inputMode != "" {
		switch msg.Type {
		case tea.KeyEsc:
			m.endInputMode()
			return true, nil
		case tea.KeyEnter:
			val, target := strings.TrimSpace(m.textInput.Value()), m.modelTarget
			m.endInputMode()
			if val == "" || target == "" {
				return true, nil
			}
			return true, configureAgentModel(m.hubURL, target, val)
		}
	}
	switch msg.String() {
	case "alt+up":
		m.moveMessage(-1)
		return true, nil
	case "alt+down":
		m.moveMessage(1)
		return true, nil
	}
	switch msg.Type {
	case tea.KeyCtrlU:
		if !m.sidebarFocused && m.textInput.Value() != "" {
			m.textInput.Reset()
			m.notice = "Input cleared"
			return true, nil
		}
	case tea.KeyEsc:
		if m.focusedChatAgentID != "" {
			m.focusedChatAgentID, m.msgCursor = "", -1
			return true, nil
		}
		if !m.sidebarFocused && strings.TrimSpace(m.textInput.Value()) != "" {
			m.textInput.Reset()
			m.notice = "Input cleared"
			return true, nil
		}
		if m.hasActivity() || len(m.queue) > 0 {
			return true, triggerPanic(m.hubURL)
		}
		m.notice = "Use commands: /help /exit"
		return true, nil
	case tea.KeyTab:
		if !m.sidebarFocused && m.inputMode == "" && m.textInput.Value() != "" {
			return true, m.triggerAutocomplete()
		}
		m.sidebarFocused = !m.sidebarFocused
		if m.sidebarFocused {
			m.textInput.Blur()
			return true, nil
		}
		return true, m.textInput.Focus()
	case tea.KeyF1:
		m.picker = helpPicker()
		return true, nil
	case tea.KeyF2:
		m.openActionsMenu()
		return true, nil
	case tea.KeyF3:
		m.modelPicker(m.agentByID(m.activeLeaderID), "leader-model")
		return true, nil
	case tea.KeyF4:
		m.modelPicker(m.selectedAgent(), "model")
		return true, nil
	case tea.KeyF5:
		if agent := m.agentByID(m.activeLeaderID); agent != nil {
			return true, configureAgentEffort(m.hubURL, agent.ID, nextEffort(agent.EffortOverride))
		}
		return true, nil
	case tea.KeyF7:
		m.toggleOffice()
		return true, nil
	case tea.KeyF6:
		if m.chatScope == "team" {
			m.chatScope = "direct"
			m.notice = "Switched to Direct Chat (Leader Orchestrator)"
		} else {
			m.chatScope = "team"
			m.notice = "Switched to Team Collaboration Chat (All agents)"
		}
		return true, nil
	case tea.KeyCtrlR:
		return true, resetTokens(m.hubURL)
	case tea.KeyCtrlP:
		return true, triggerPanic(m.hubURL)
	case tea.KeyCtrlL:
		m.chatHistory = nil
		m.viewport.SetContent("")
		m.viewport.GotoTop()
		m.msgCursor = -1
		m.notice = "UI and session cleared"
		return true, clearSession(m.hubURL)
	case tea.KeyCtrlY:
		if message, ok := m.selectedMessage(); ok {
			return true, copyText(message.Text, "message")
		}
		if len(visibleMessages(m.conversationHistory())) > 0 {
			m.picker = copyPicker(m.conversationHistory(), m.transcript())
			return true, nil
		}
		m.err = fmt.Errorf("no reply to copy yet")
		return true, nil
	case tea.KeyCtrlT:
		return true, copyText(m.transcript(), "conversation")
	case tea.KeyCtrlF:
		m.picker = searchPicker(m.conversationHistory(), "")
		return true, nil
	case tea.KeyCtrlX:
		if m.sidebarFocused {
			if task := m.selectedTask(); task != nil && isLive(*task) {
				m.cancelTaskID = task.ID
			} else {
				m.err = fmt.Errorf("selection has no running task to cancel")
			}
			return true, nil
		}
	case tea.KeyEnter:
		m.dropdown = nil
		if m.sidebarFocused {
			if m.sidebarView == viewWorktrees && len(m.worktrees) > 0 {
				idx := min(m.taskCursor, max(0, len(m.worktrees)-1))
				wt := m.worktrees[idx]
				return true, fetchWorktreeDiff(m.hubURL, wt.Path)
			}
			if id := m.focusTarget(); id != "" {
				return true, m.openAgentChat(id)
			}
			return true, nil
		}
		command, _, _ := strings.Cut(strings.TrimSpace(m.textInput.Value()), " ")
		if strings.EqualFold(command, "/chat") || strings.EqualFold(command, "/back") {
			_, cmd := m.handleSlashCommand(strings.TrimSpace(m.textInput.Value()))
			m.textInput.Reset()
			return true, cmd
		}
		if !m.connected {
			m.err = fmt.Errorf("hub disconnected; run kagents launch or check --hub; your message is kept")
			return true, nil
		}
		if value := strings.TrimSpace(m.textInput.Value()); value != "" && !m.sending {
			if strings.EqualFold(value, "panic") {
				m.textInput.Reset()
				return true, triggerPanic(m.hubURL)
			}
			if handled, cmd := m.handleSlashCommand(value); handled {
				m.textInput.Reset()
				return true, cmd
			}
			if !strings.HasPrefix(value, "/") && !strings.Contains(value, " ") {
				if strings.EqualFold(value, "help") || strings.EqualFold(value, "?") {
					m.textInput.Reset()
					m.notice = "Commands: /leader /model /effort /skills /mcp /attach /inspect /tasks /agents /flow /panels /clear /panic /history /restore /tokens /solve /reactivate /copy /transcript /cancel /exit"
					return true, nil
				}
				if handled, cmd := m.handleSlashCommand("/" + value); handled {
					m.textInput.Reset()
					return true, cmd
				}
			}
			value = formatSentFiles(value)
			m.sending, m.lastDraft, m.msgCursor = true, value, -1
			m.textInput.Reset()
			m.viewport.GotoBottom()
			if m.focusedChatAgentID != "" {
				return true, sendAgentMessage(m.hubURL, m.focusedChatAgentID, value)
			}
			return true, sendChatMessage(m.hubURL, value)
		}
		return true, nil
	}
	if m.sidebarFocused {
		switch msg.String() {
		case "x":
			m.openActionsMenu()
			return true, nil
		case "c":
			if task := m.selectedTask(); task != nil && isLive(*task) {
				m.cancelTaskID = task.ID
				return true, nil
			}
			return true, nil
		case "r":
			if agent := m.selectedAgent(); agent != nil {
				m.notice = "Reactivating agent " + agent.ID + "..."
				return true, resetAgent(m.hubURL, agent.ID)
			}
			return true, nil
		case "p":
			return true, triggerPanic(m.hubURL)
		case "m":
			m.modelPicker(m.selectedAgent(), "model")
			return true, nil
		case "a":
			m.form = newAgentForm()
			return true, nil
		case "i":
			m.inspect = !m.inspect
			return true, nil
		case "e":
			if agent := m.selectedAgent(); agent != nil {
				return true, configureAgentEffort(m.hubURL, agent.ID, nextEffort(agent.EffortOverride))
			}
			return true, nil
		case "o":
			if agent := m.selectedAgent(); agent != nil {
				return true, postAction(m.hubURL, "/agents/attach", map[string]any{"agent_id": agent.ID, "resume": true})
			}
			return true, nil
		case "1", "2", "3", "4", "5", "6":
			m.setView(int(msg.String()[0] - '1'))
			return true, nil
		case "7":
			m.toggleOffice()
			return true, nil
		case "s":
			m.setView(viewSubChat)
			return true, nil
		case "d", "D":
			if m.sidebarView == viewWorktrees && len(m.worktrees) > 0 {
				idx := min(m.taskCursor, max(0, len(m.worktrees)-1))
				wt := m.worktrees[idx]
				return true, fetchWorktreeDiff(m.hubURL, wt.Path)
			}
			return true, nil
		case "up", "k":
			m.moveRow(-1)
		case "down", "j":
			m.moveRow(1)
		case "pgup":
			m.details.HalfViewUp()
		case "pgdown":
			m.details.HalfViewDown()
		case "home":
			m.details.GotoTop()
		case "end":
			m.details.GotoBottom()
		default:
			if len(msg.String()) == 1 && msg.String() >= "a" && msg.String() <= "z" {
				m.notice = "Shortcuts: a (add), m (model), e (effort), 1-4 (views) or use /commands"
			}
		}
		return true, nil
	}
	return false, nil
}

