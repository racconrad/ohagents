package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// actionsPicker creates a comprehensive visual action menu overlay.
func actionsPicker() *picker {
	p := &picker{
		kind:        "actions",
		title:       "⚡ Action Menu — Select action and press Enter",
		placeholder: "Filter actions...",
	}

	p.items = []pickItem{
		// 🚀 Orchestration & Workflows
		{
			label:  "📋 Plan Workflow",
			detail: "Draft and coordinate a multi-agent plan with the orchestrator (/plan)",
			group:  "🚀 Orchestration",
			value:  "cmd:/plan ",
		},
		{
			label:  "⚡ Full Autonomous Orchestration",
			detail: "Decompose, dispatch, and execute a multi-agent workflow (/orchestrate)",
			group:  "🚀 Orchestration",
			value:  "cmd:/orchestrate ",
		},
		{
			label:  "🏢 2D Virtual Office (Floor Simulation)",
			detail: "Interactive spatial map with moving agents, coffee lounge, and workstations",
			group:  "🚀 Orchestration",
			value:  "action:floor",
		},
		{
			label:  "🏬 Classic Office (Desk Grid)",
			detail: "Detailed grid view of all agent desks and hallway handoffs (/office)",
			group:  "🚀 Orchestration",
			value:  "action:office",
		},

		// 👥 Agents & Communication
		{
			label:  "💬 Direct 1:1 Chat with Agent",
			detail: "Select an agent to open an isolated private chat session (/chat)",
			group:  "👥 Agents & Team",
			value:  "action:chat",
		},
		{
			label:  "👑 Switch Lead Orchestrator",
			detail: "Change the active orchestrator leader agent (F2)",
			group:  "👥 Agents & Team",
			value:  "action:leader",
		},
		{
			label:  "💻 Attach Interactive Terminal",
			detail: "Connect interactive CLI session to the selected agent (/attach)",
			group:  "👥 Agents & Team",
			value:  "action:attach",
		},
		{
			label:  "🔄 Reactivate / Reset Agent",
			detail: "Reset a failed or blocked agent back to IDLE status (/reactivate)",
			group:  "👥 Agents & Team",
			value:  "action:reactivate",
		},
		{
			label:  "➕ Add New Agent",
			detail: "Configure a new agent in the orchestration hub (/add)",
			group:  "👥 Agents & Team",
			value:  "action:add",
		},

		// 🧠 Models & Capabilities
		{
			label:  "🧠 Change Leader Model",
			detail: "Select model for the orchestrator leader (F3 / /model)",
			group:  "🧠 Models & Tools",
			value:  "action:leader_model",
		},
		{
			label:  "🔧 Change Worker Model",
			detail: "Select model for the currently highlighted worker agent (F4)",
			group:  "🧠 Models & Tools",
			value:  "action:worker_model",
		},
		{
			label:  "⚡ Cycle Reasoning Effort",
			detail: "Cycle thinking effort: auto → low → medium → high → max (F5)",
			group:  "🧠 Models & Tools",
			value:  "action:effort",
		},
		{
			label:  "󰈔 Skills Palette (#skills)",
			detail: "Browse available agent skills and inject into prompt (/skills)",
			group:  "🧠 Models & Tools",
			value:  "action:skills",
		},
		{
			label:  "🔌 MCP Tools & Servers",
			detail: "Inspect connected Model Context Protocol servers and schemas (/mcp)",
			group:  "🧠 Models & Tools",
			value:  "action:mcp",
		},

		// 🧹 Session & Views
		{
			label:  "󰚩 Toggle Chat Channel (Direct vs Team)",
			detail: "Switch between 1:1 Leader conversation and global Team feed (F6)",
			group:  "🧹 Session & Tools",
			value:  "action:channel",
		},
		{
			label:  "📊 Token Usage & Subscriptions",
			detail: "Inspect token quotas, model consumption, and reset windows (View 6)",
			group:  "🧹 Session & Tools",
			value:  "action:usage",
		},
		{
			label:  "🔍 Search Conversation History",
			detail: "Fuzzy search across past messages and outputs (Ctrl+F / /search)",
			group:  "🧹 Session & Tools",
			value:  "action:search",
		},
		{
			label:  "📋 Copy Message / Transcript",
			detail: "Select and copy past assistant messages or full transcript (Ctrl+Y)",
			group:  "🧹 Session & Tools",
			value:  "action:copy",
		},
		{
			label:  "🔁 Sync Obsidian Tasks",
			detail: "Synchronize active plan and tasks with Obsidian vault (/obsidian sync)",
			group:  "🧹 Session & Tools",
			value:  "cmd:/obsidian sync",
		},
		{
			label:  "🧹 Clear Session Context",
			detail: "Reset conversational context and clear UI viewport (/clear)",
			group:  "🧹 Session & Tools",
			value:  "action:clear",
		},
	}
	return p
}

func (m *DashboardModel) openActionsMenu() {
	m.picker = actionsPicker()
}

func (m *DashboardModel) executeAction(val string) tea.Cmd {
	if strings.HasPrefix(val, "cmd:") {
		cmdStr := strings.TrimPrefix(val, "cmd:")
		if strings.HasSuffix(cmdStr, " ") {
			m.textInput.SetValue(cmdStr)
			m.textInput.CursorEnd()
			return m.textInput.Focus()
		}
		_, cmd := m.handleSlashCommand(cmdStr)
		return cmd
	}

	switch val {
	case "action:floor":
		m.office = true
		m.officeFloor = true
		return nil
	case "action:office":
		m.office = true
		m.officeFloor = false
		return nil
	case "action:leader":
		m.leaderPicker()
		return nil
	case "action:leader_model":
		m.modelPicker(m.agentByID(m.activeLeaderID), "leader-model")
		return nil
	case "action:worker_model":
		m.modelPicker(m.selectedAgent(), "model")
		return nil
	case "action:effort":
		if agent := m.agentByID(m.activeLeaderID); agent != nil {
			return configureAgentEffort(m.hubURL, agent.ID, nextEffort(agent.EffortOverride))
		}
		return nil
	case "action:skills":
		return fetchSkills(m.hubURL)
	case "action:mcp":
		return fetchMCP(m.hubURL)
	case "action:attach":
		if a := m.selectedAgent(); a != nil {
			return postAction(m.hubURL, "/agents/attach", map[string]any{"agent_id": a.ID, "resume": true})
		}
		return nil
	case "action:reactivate":
		if a := m.selectedAgent(); a != nil {
			m.notice = "Reactivating agent " + a.ID + "..."
			return resetAgent(m.hubURL, a.ID)
		}
		return nil
	case "action:add":
		m.form = newAgentForm()
		return nil
	case "action:channel":
		if m.chatScope == "team" {
			m.chatScope = "direct"
			m.notice = "Switched to Direct Chat (Leader Orchestrator)"
		} else {
			m.chatScope = "team"
			m.notice = "Switched to Team Collaboration Chat (All agents)"
		}
		return nil
	case "action:usage":
		m.setView(viewUsage)
		return nil
	case "action:search":
		m.picker = searchPicker(m.chatHistory, "")
		return nil
	case "action:copy":
		m.picker = copyPicker(m.chatHistory, m.transcript())
		return nil
	case "action:clear":
		m.chatHistory = nil
		m.viewport.SetContent("")
		m.viewport.GotoTop()
		m.msgCursor = -1
		m.notice = "UI and session cleared"
		return clearSession(m.hubURL)
	case "action:chat":
		p := &picker{kind: "chat-select", title: "Select Agent for Direct Chat", placeholder: "Choose agent..."}
		for _, a := range m.agents {
			p.items = append(p.items, pickItem{
				label:  "@" + a.ID + " (" + agentName(a) + ")",
				detail: safeText(a.Role) + " · " + safeText(a.Model),
				value:  a.ID,
			})
		}
		m.picker = p
		return nil
	}
	return nil
}

func (m *DashboardModel) agentChatPicker() {
	p := &picker{kind: "chat-select", title: "Select Agent for Direct Chat", placeholder: "Choose agent..."}
	for _, a := range m.agents {
		p.items = append(p.items, pickItem{
			label:  "@" + a.ID + " (" + agentName(a) + ")",
			detail: safeText(a.Role) + " · " + safeText(a.Model),
			value:  a.ID,
		})
	}
	m.picker = p
}
