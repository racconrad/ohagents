package ui

import (
	"github.com/racconrad/ohagents/internal/hub"
)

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
