package ui

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

// builtInCommands lists slash commands available in the chat input.
var builtInCommands = []struct {
	name        string
	description string
}{
	{"/panic", "Trigger emergency panic stop (halt tasks, clear queue)"},
	{"/plan", "Generate a structured multi-agent execution plan"},
	{"/orchestrate", "Plan and execute a multi-agent workflow"},
	{"/clear", "Reset conversation context and session history"},
	{"/clear-ui", "Immediately clear UI conversation viewport and reset session"},
	{"/reset", "Alias for /clear"},
	{"/history", "List saved conversations (saved by /clear)"},
	{"/restore", "Restore a saved conversation and its pending plan"},
	{"/clear-input", "Clear the input text box"},
	{"/summary", "Generate an executive summary of current chat and session"},
	{"/resume", "Alias for /summary (chat & session summary)"},
	{"/reset-agent", "Reset an agent from ERROR to IDLE status"},
	{"/reactivate", "Reactivate a failed agent and verify its CLI"},
	{"/solve", "Provide user solution/guidance to a failed task"},
	{"/retry", "Retry connection to hub or re-fetch status"},
	{"/tokens", "Reset token counters"},
	{"/leader", "Switch or view orchestrator leader"},
	{"/model", "Change active leader model"},
	{"/agent-model", "Change selected worker agent model"},
	{"/effort", "Cycle or set reasoning effort"},
	{"/skills", "Open skills and plugins palette"},
	{"/mcp", "Browse MCP servers and tools"},
	{"/attach", "Attach to agent CLI in workspace"},
	{"/inspect", "Toggle details/inspector view"},
	{"/add", "Add a new agent configuration"},
	{"/agents", "Switch sidebar to Agents view"},
	{"/channel", "Toggle or switch chat channel (/channel direct, /channel team)"},
	{"/direct", "Switch to Direct Chat (Leader Orchestrator only)"},
	{"/team", "Switch to Team Collaboration Chat (All agents)"},
	{"/chat", "Open direct agent chat: /chat <agent-id>"},
	{"/back", "Return to orchestrator chat"},
	{"/office", "Open the office view: every agent at a glance (F7, or 7 in the sidebar)"},
	{"/floor", "Open the 2D interactive virtual office floor plan"},
	{"/menu", "Open the Quick Action Menu overlay (F2 or Ctrl+A)"},
	{"/actions", "Alias for /menu (Quick Action Menu)"},
	{"/sub", "Open SubChat inspector or dispatch direct action: /sub @<agent> [task]"},
	{"/sidebar", "Toggle sidebar collapse/fullscreen mode (Ctrl+B)"},
	{"/tasks", "Switch sidebar to Tasks view"},
	{"/obsidian", "Synchronize Obsidian vault notes and tasks (/obsidian sync [project])"},
	{"/fases", "Switch sidebar to Plan Phases view"},
	{"/flow", "Alias for /fases (multi-agent plan pipeline)"},
	{"/worktrees", "Switch sidebar to Worktrees view"},
	{"/panels", "Switch sidebar to Panels/Usage view"},
	{"/search", "Search conversation history (/search [query] or Ctrl+F)"},
	{"/copy", "Copy selected message to clipboard"},
	{"/transcript", "Copy conversation transcript"},
	{"/cancel", "Cancel currently selected task"},
	{"/doctor", "Show diagnostic readiness info"},
	{"/status", "Display agent and token summary"},
	{"/version", "Display kagents version"},
	{"/palette", "Open the command palette: commands, agents, models, views, skills"},
	{"/help", "List all available commands"},
	{"/exit", "Safely exit kagents application"},
	{"/quit", "Alias for /exit"},
}

func (m *DashboardModel) handleSlashCommand(input string) (bool, tea.Cmd) {
	if !strings.HasPrefix(input, "/") {
		return false, nil
	}
	parts := strings.SplitN(strings.TrimSpace(input), " ", 2)
	cmdName := strings.ToLower(parts[0])
	arg := ""
	if len(parts) > 1 {
		arg = strings.TrimSpace(parts[1])
	}

	switch cmdName {
	case "/clear-input", "/clean-input", "/reset-input":
		m.textInput.Reset()
		m.notice = "Input cleared"
		return true, nil
	case "/summary", "/resume", "/resumen":
		return true, postAction(m.hubURL, "/chat/summary", map[string]any{})
	case "/reset-agent":
		target := arg
		if target == "" && m.selectedAgent() != nil {
			target = m.selectedAgent().ID
		}
		if target != "" {
			m.notice = "Resetting agent " + target + "..."
			return true, resetAgent(m.hubURL, target)
		}
		m.err = fmt.Errorf("specify agent id to reset: /reset-agent <id>")
		return true, nil
	case "/retry":
		m.notice = "Retrying connection to hub..."
		return true, fetchStatus(m.hubURL)
	case "/panic":
		return true, triggerPanic(m.hubURL)
	case "/clear", "/reset", "/limpiar", "/clean", "/clear-ui", "/ui-clear", "/clean-ui":
		m.chatHistory = nil
		m.viewport.SetContent("")
		m.viewport.GotoTop()
		m.msgCursor = -1
		m.notice = "UI and session cleared"
		return true, clearSession(m.hubURL)
	case "/tokens", "/reset-tokens":
		return true, resetTokens(m.hubURL)
	case "/leader", "/orchestrator":
		if arg != "" {
			return true, switchLeader(m.hubURL, arg, "")
		}
		m.leaderPicker()
		return true, nil
	case "/model", "/leader-model":
		if arg != "" {
			return true, switchLeader(m.hubURL, m.activeLeaderID, arg)
		}
		m.modelPicker(m.agentByID(m.activeLeaderID), "leader-model")
		return true, nil
	case "/agent-model", "/models":
		if arg != "" {
			target, model, hasModel := strings.Cut(arg, " ")
			if hasModel && target != "" && model != "" {
				return true, configureAgentModel(m.hubURL, target, model)
			}
			if a := m.agentByID(target); a != nil {
				m.modelPicker(a, "model")
				return true, nil
			}
		}
		m.modelPicker(m.selectedAgent(), "model")
		return true, nil
	case "/effort":
		if agent := m.agentByID(m.activeLeaderID); agent != nil {
			if arg != "" {
				return true, configureAgentEffort(m.hubURL, agent.ID, arg)
			}
			return true, configureAgentEffort(m.hubURL, agent.ID, nextEffort(agent.EffortOverride))
		}
		return true, nil
	case "/skills", "/skill":
		return true, fetchSkills(m.hubURL)
	case "/mcp":
		return true, fetchMCP(m.hubURL)
	case "/attach":
		target := arg
		if target == "" && m.selectedAgent() != nil {
			target = m.selectedAgent().ID
		}
		if target != "" {
			return true, postAction(m.hubURL, "/agents/attach", map[string]any{"agent_id": target, "resume": true})
		}
		return true, nil
	case "/inspect":
		m.inspect = !m.inspect
		return true, nil
	case "/add", "/agent-add":
		m.form = newAgentForm()
		return true, nil
	case "/agents":
		m.setView(viewAgents)
		return true, nil
	case "/chat":
		return true, m.openAgentChat(strings.TrimPrefix(arg, "@"))
	case "/back":
		m.focusedChatAgentID, m.msgCursor = "", -1
		return true, nil
	case "/direct":
		m.chatScope = "direct"
		m.notice = "Switched to Direct Chat (Leader Orchestrator only)"
		return true, nil
	case "/team", "/general":
		m.chatScope = "team"
		m.notice = "Switched to Team Collaboration Chat (All agents)"
		return true, nil
	case "/channel":
		if arg == "direct" {
			m.chatScope = "direct"
			m.notice = "Switched to Direct Chat (Leader Orchestrator only)"
		} else if arg == "team" || arg == "general" || arg == "all" {
			m.chatScope = "team"
			m.notice = "Switched to Team Collaboration Chat (All agents)"
		} else if m.chatScope == "direct" {
			m.chatScope = "team"
			m.notice = "Switched to Team Collaboration Chat (All agents)"
		} else {
			m.chatScope = "direct"
			m.notice = "Switched to Direct Chat (Leader Orchestrator only)"
		}
		return true, nil
	case "/tasks":
		m.setView(viewTasks)
		return true, nil
	case "/flow", "/pipeline", "/fases", "/phases":
		m.setView(viewFlow)
		return true, nil
	case "/worktrees", "/worktree":
		m.setView(viewWorktrees)
		return true, nil
	case "/sub", "/subchat":
		m.setView(viewSubChat)
		m.sidebarHidden = false
		if arg != "" {
			target, task, hasTask := strings.Cut(arg, " ")
			target = strings.TrimPrefix(target, "@")
			if a := m.agentByID(target); a != nil {
				m.selectAgent(a.ID)
			}
			if hasTask && strings.TrimSpace(task) != "" {
				m.notice = "Dispatching direct action to @" + target
				return true, postAction(m.hubURL, "/delegate", map[string]any{
					"from": "user",
					"to":   target,
					"task": task,
				})
			}
		}
		return true, nil
	case "/office":
		if arg == "floor" {
			m.officeFloor = true
			if !m.office {
				m.toggleOffice()
			}
		} else if arg == "grid" {
			m.officeFloor = false
			if !m.office {
				m.toggleOffice()
			}
		} else {
			m.toggleOffice()
		}
		return true, nil
	case "/floor":
		m.officeFloor = true
		if !m.office {
			m.toggleOffice()
		}
		return true, nil
	case "/menu", "/actions":
		m.openActionsMenu()
		return true, nil
	case "/sidebar":
		m.sidebarHidden = !m.sidebarHidden
		if m.sidebarHidden {
			m.notice = "Sidebar collapsed (Ctrl+B or /sidebar to restore)"
		} else {
			m.notice = "Sidebar restored"
		}
		return true, nil
	case "/panels", "/monitors", "/usage":
		m.setView(viewUsage)
		return true, nil
	case "/reactivate", "/reactivar":
		target := arg
		if target == "" && m.selectedAgent() != nil {
			target = m.selectedAgent().ID
		}
		if target != "" {
			m.notice = "Reactivating agent " + target + "..."
			return true, postAction(m.hubURL, "/agents/reactivate", map[string]string{"agent_id": target})
		}
		m.err = fmt.Errorf("specify agent id to reactivate: /reactivate <id>")
		return true, nil
	case "/solve", "/fix", "/solucion":
		if arg == "" {
			m.err = fmt.Errorf("specify solution instructions: /solve <instructions>")
			return true, nil
		}
		m.notice = "Applying solution to failed task..."
		return true, postAction(m.hubURL, "/tasks/solve", map[string]string{"solution": arg})
	case "/exit", "/quit", "/salir":
		return true, tea.Quit
	case "/search":
		m.picker = searchPicker(m.chatHistory, arg)
		return true, nil
	case "/copy":
		if arg == "select" || arg == "pick" || arg == "list" || arg == "all" {
			m.picker = copyPicker(m.chatHistory, m.transcript())
			return true, nil
		}
		if message, ok := m.selectedMessage(); ok {
			return true, copyText(message.Text, "message")
		}
		if len(visibleMessages(m.chatHistory)) > 0 {
			m.picker = copyPicker(m.chatHistory, m.transcript())
			return true, nil
		}
		m.err = fmt.Errorf("no reply to copy yet")
		return true, nil
	case "/copy-picker", "/copy-select":
		m.picker = copyPicker(m.chatHistory, m.transcript())
		return true, nil
	case "/transcript":
		return true, copyText(m.transcript(), "conversation")
	case "/cancel":
		if task := m.selectedTask(); task != nil && isLive(*task) {
			m.cancelTaskID = task.ID
		} else {
			m.err = fmt.Errorf("selection has no running task to cancel")
		}
		return true, nil
	case "/doctor":
		m.notice = "Doctor check: use 'kagents doctor' from shell for live CLI protocol tests."
		return true, nil
	case "/status":
		m.notice = fmt.Sprintf("Leader: %s · Tasks: %d · Tokens: %d/%d", m.activeLeaderID, len(m.tasks), m.totalTokens, m.maxTokens)
		return true, nil
	case "/version":
		m.notice = "kagents version 0.4.0"
		return true, nil
	case "/obsidian", "/obsidian-sync":
		parts := strings.Fields(arg)
		action := "sync"
		project := ""
		if len(parts) > 0 {
			action = strings.ToLower(parts[0])
			if len(parts) > 1 {
				project = parts[1]
			}
		}
		switch action {
		case "sync":
			m.notice = "Synchronizing Obsidian vault..."
			return true, syncObsidian(m.hubURL, project)
		case "tasks":
			m.setView(1)
			return true, nil
		default:
			m.notice = "Synchronizing Obsidian vault..."
			return true, syncObsidian(m.hubURL, action)
		}
	case "/palette":
		m.palettePicker()
		return true, nil
	case "/help", "/?", "/ayuda":
		m.picker = helpPicker()
		m.notice = "Commands: /leader /model /effort /skills /mcp /attach /inspect /tasks /obsidian /agents /flow /panels /clear /panic /history /restore /tokens /solve /reactivate /copy /transcript /cancel /exit"
		return true, nil
	}
	return false, nil
}
