package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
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
	case tea.KeyCtrlU, tea.KeyCtrlK:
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
		m.leaderPicker()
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

func (m *DashboardModel) endInputMode() {
	m.inputMode, m.modelTarget = "", ""
	m.textInput.Placeholder = "Ask or orchestrate... (/help, @agent, #skill)"
	m.textInput.SetValue("")
}

func (m *DashboardModel) setView(view int) {
	m.sidebarView, m.listStart, m.office = view, 0, false
	m.details.GotoTop()
	m.cancelTaskID = ""
}

func (m *DashboardModel) moveRow(delta int) {
	if m.projectView() {
		if n := m.rowCount(); n > 0 {
			m.taskCursor = (m.taskCursor + delta + n) % n
			m.details.GotoTop()
			m.cancelTaskID = ""
		}
		return
	}
	m.moveSelection(delta)
}

// focusTarget is the agent whose conversation Enter opens in the sidebar.
func (m DashboardModel) focusTarget() string {
	if m.sidebarView == viewTasks {
		if task := m.selectedTask(); task != nil {
			return task.To
		}
		return ""
	}
	if agent := m.selectedAgent(); agent != nil {
		return agent.ID
	}
	return ""
}

func (m DashboardModel) agentByID(id string) *hub.AgentState {
	for _, agent := range m.agents {
		if agent.ID == id {
			return agent
		}
	}
	return nil
}

func (m *DashboardModel) handleMouse(msg tea.MouseMsg) {
	if m.picker != nil || m.form != nil || m.office {
		return
	}
	layout := m.layout()
	if msg.Y < layout.top || msg.Y >= layout.top+layout.bodyHeight {
		return
	}
	sidebar := layout.twoColumns && msg.X <= layout.agentWidth
	if !layout.twoColumns {
		sidebar = m.sidebarFocused
	}
	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		delta := 3
		if msg.Button == tea.MouseButtonWheelUp {
			delta = -3
		}
		target := &m.viewport
		if sidebar {
			target = &m.details
		}
		if delta < 0 {
			target.LineUp(-delta)
		} else {
			target.LineDown(delta)
		}
		return
	}
	if msg.Button != tea.MouseButtonLeft || msg.Action != tea.MouseActionPress {
		return
	}
	m.sidebarFocused = sidebar
	if !sidebar {
		m.textInput.Focus()
		return
	}
	m.textInput.Blur()
	if top, bottom := m.sidebarHeights(layout); bottom > 0 {
		if msg.Y >= layout.top+top {
			row := msg.Y - layout.top - top - 2
			if !m.projectView() {
				row--
				m.setView(viewTasks)
			}
			if row >= 0 && row < m.visibleRows()*2 {
				m.selectRow(m.listStart + row/2)
			}
			return
		}
		if m.projectView() {
			m.setView(viewAgents)
			m.resize()
		}
	}
	row := msg.Y - layout.top - 1 - strings.Count(m.tabs(), "\n") - 1
	if m.cancelTaskID != "" && m.indicatorMode() {
		row--
	}
	rowHeight := 2
	if layout.compact {
		row = msg.Y - layout.top - 2
		rowHeight = 1
	}
	if row >= 0 && row < m.visibleRows()*rowHeight {
		if index := m.listStart + row/rowHeight; index < m.rowCount() {
			m.selectRow(index)
		}
	}
}

func (m DashboardModel) selectedIndex() int {
	for index, agent := range m.agents {
		if agent.ID == m.selectedAgentID {
			return index
		}
	}
	return 0
}
func (m DashboardModel) selectedAgent() *hub.AgentState {
	for _, agent := range m.agents {
		if agent.ID == m.selectedAgentID {
			return agent
		}
	}
	return nil
}
func (m *DashboardModel) selectAgent(id string) {
	if id != m.selectedAgentID {
		m.selectedAgentID = id
		m.details.GotoTop()
		m.cancelTaskID = ""
	}
}
func (m *DashboardModel) moveSelection(delta int) {
	if len(m.agents) == 0 {
		return
	}
	index := (m.selectedIndex() + delta + len(m.agents)) % len(m.agents)
	m.selectAgent(m.agents[index].ID)
}
func (m DashboardModel) selectedTask() *hub.TaskRecord {
	if m.sidebarView == viewTasks {
		if tasks := m.sortedTasks(); m.taskCursor < len(tasks) {
			return &tasks[m.taskCursor]
		}
		return nil
	}
	agent := m.selectedAgent()
	if agent == nil {
		return nil
	}
	for index := len(m.tasks) - 1; index >= 0; index-- {
		task := &m.tasks[index]
		if task.ID == agent.ActiveTaskID || (agent.ActiveTaskID == "" && task.To == agent.ID) {
			return task
		}
	}
	return nil
}

func formatSentFiles(text string) string {
	trimmed := strings.TrimSpace(text)
	if strings.HasPrefix(trimmed, "[imagen:") || strings.HasPrefix(trimmed, "[archivo:") ||
		strings.HasPrefix(trimmed, "[image:") || strings.HasPrefix(trimmed, "[file:") {
		return text
	}

	lines := strings.Split(text, "\n")
	formattedLines := make([]string, len(lines))
	changed := false

	for i, line := range lines {
		lTrimmed := strings.TrimSpace(line)
		if lTrimmed == "" {
			formattedLines[i] = line
			continue
		}
		if strings.HasPrefix(lTrimmed, "[imagen:") || strings.HasPrefix(lTrimmed, "[archivo:") ||
			strings.HasPrefix(lTrimmed, "[image:") || strings.HasPrefix(lTrimmed, "[file:") {
			formattedLines[i] = line
			continue
		}

		parts := strings.SplitN(lTrimmed, " ", 2)
		first := parts[0]
		cleanFirst := strings.Trim(first, `"'`)

		if FileExists(cleanFirst) || LooksLikeFilePath(cleanFirst) {
			rest := ""
			if len(parts) > 1 {
				rest = " " + parts[1]
			}
			badge := FormatPathBadge(cleanFirst)
			formattedLines[i] = badge + rest
			changed = true
		} else {
			formattedLines[i] = line
		}
	}

	if changed {
		return strings.Join(formattedLines, "\n")
	}
	return text
}

func looksLikeFilePath(s string) bool {
	return LooksLikeFilePath(s)
}
