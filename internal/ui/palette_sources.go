package ui

import (
	"strings"
)

const groupSkills = "Skills"

// commandKeys maps a slash command to the key that does the same thing.
var commandKeys = map[string]string{
	"/help": "F1", "/leader": "F2", "/model": "F3", "/agent-model": "F4", "/effort": "F5",
	"/channel": "F6", "/office": "F7", "/palette": "Ctrl+K", "/panic": "Ctrl+P", "/clear": "Ctrl+L",
	"/tokens": "Ctrl+R", "/copy": "Ctrl+Y", "/search": "Ctrl+F", "/transcript": "Ctrl+T",
	"/sidebar": "Ctrl+B", "/exit": "Ctrl+C", "/cancel": "Ctrl+X",
}

// commandGroups assigns each command a category; the rest are system commands.
var commandGroups = map[string]string{
	"/plan": "Orchestrate", "/orchestrate": "Orchestrate", "/solve": "Orchestrate", "/cancel": "Orchestrate",
	"/panic": "Orchestrate", "/leader": "Orchestrate", "/model": "Orchestrate", "/agent-model": "Orchestrate",
	"/effort": "Orchestrate", "/reactivate": "Orchestrate", "/reset-agent": "Orchestrate", "/attach": "Orchestrate",
	"/add":   "Orchestrate",
	"/clear": "Conversation", "/clear-ui": "Conversation", "/history": "Conversation", "/restore": "Conversation",
	"/clear-input": "Conversation", "/summary": "Conversation", "/search": "Conversation", "/copy": "Conversation",
	"/transcript": "Conversation", "/tokens": "Conversation", "/chat": "Conversation", "/back": "Conversation",
	"/channel": "Conversation", "/direct": "Conversation", "/team": "Conversation",
}

// paletteViews are the sidebar and screen switches; each runs its slash command.
var paletteViews = []struct{ label, detail, meta, command string }{
	{"Office", "Every agent at a glance", "F7", "/office"},
	{"Agents", "Sidebar: agents and their state", "sidebar 1", "/agents"},
	{"Tasks", "Sidebar: running and finished tasks", "sidebar 2", "/tasks"},
	{"Phases", "Sidebar: the multi-agent plan pipeline", "sidebar 3", "/fases"},
	{"Worktrees", "Sidebar: git worktrees and diffs", "sidebar 4", "/worktrees"},
	{"SubChat", "Sidebar: dispatch straight to an agent", "sidebar 5", "/sub"},
	{"Usage", "Sidebar: provider usage and token gauges", "sidebar 6", "/panels"},
	{"Sidebar", "Show or hide the sidebar", "Ctrl+B", "/sidebar"},
	{"Inspector", "Show the selected item's output and details", "", "/inspect"},
}

func isViewCommand(name string) bool {
	for _, v := range paletteViews {
		if v.command == name {
			return true
		}
	}
	return name == "/flow"
}

// palettePicker opens the general palette: one search over everything the app can do.
// Every item carries the slash command that does it, so choosing one runs the same code.
func (m *DashboardModel) palettePicker() {
	p := &picker{kind: "palette", title: "Command palette", placeholder: "Search commands, agents, models, views, skills"}
	for _, agent := range m.agents {
		role := safeText(agent.Role)
		if agent.ID == m.activeLeaderID {
			role = "leader"
		}
		var meta []string
		for _, part := range []string{role, strings.ToLower(safeText(agent.Status))} {
			if part != "" {
				meta = append(meta, part)
			}
		}
		var detail []string
		for _, part := range []string{agent.ID, agent.App, agent.Model} {
			if part != "" && part != agentName(agent) {
				detail = append(detail, safeText(part))
			}
		}
		p.items = append(p.items, pickItem{
			label: agentName(agent), detail: strings.Join(detail, " · "), meta: strings.Join(meta, " · "),
			value: "/chat " + agent.ID, group: "Agents", current: agent.ID == m.activeLeaderID,
		})
	}
	for _, v := range paletteViews {
		current := (v.command == "/office" && m.office) || (!m.office && v.command == viewCommands[m.sidebarView])
		p.items = append(p.items, pickItem{label: v.label, detail: v.detail, meta: v.meta, value: v.command, group: "Views", current: current})
	}
	for _, agent := range m.agents {
		for _, id := range agent.AvailableModels {
			command := "/agent-model " + agent.ID + " " + id
			if agent.ID == m.activeLeaderID {
				command = "/model " + id
			}
			p.items = append(p.items, pickItem{
				label: id, detail: modelDetail(agent, id), meta: safeText(agent.App), value: command,
				group: "Models · " + agentName(agent), current: id == agent.Model,
			})
		}
	}
	for _, category := range []string{"Orchestrate", "Conversation", "System"} {
		for _, cmd := range builtInCommands {
			group := commandGroups[cmd.name]
			if group == "" {
				group = "System"
			}
			if group != category || isViewCommand(cmd.name) || strings.HasPrefix(cmd.description, "Alias for") {
				continue
			}
			p.items = append(p.items, pickItem{label: cmd.name, detail: cmd.description, meta: commandKeys[cmd.name], value: cmd.name, group: "Commands · " + category})
		}
	}
	for _, skill := range m.cachedSkills {
		p.items = append(p.items, pickItem{label: "/" + skill.Name, detail: skill.Description, meta: skill.Kind, value: "/" + skill.Name, group: groupSkills})
	}
	m.picker = p
}

// viewCommands is the slash command of each sidebar view, indexed by view constant.
var viewCommands = []string{"/agents", "/tasks", "/fases", "/worktrees", "/sub", "/panels"}
