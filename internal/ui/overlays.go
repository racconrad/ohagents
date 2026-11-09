package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
)

func (m *DashboardModel) formKey(msg tea.KeyMsg) tea.Cmd {
	if m.form.submitting && msg.Type != tea.KeyEsc {
		return nil
	}
	cancel, submit := m.form.key(msg)
	if cancel {
		m.form = nil
		return nil
	}
	if !submit {
		return nil
	}
	payload, err := m.form.payload()
	if err != nil {
		m.err = err
		return nil
	}
	m.err, m.form.submitting = nil, true
	return addNewAgent(m.hubURL, payload)
}

func (m *DashboardModel) pickerKey(msg tea.KeyMsg) tea.Cmd {
	closed, chosen := m.picker.key(msg)
	if !closed {
		return nil
	}
	p := m.picker
	m.picker = nil
	if chosen == nil {
		return nil
	}
	switch p.kind {
	case "model":
		if chosen.value != "" {
			return configureAgentModel(m.hubURL, p.target, chosen.value)
		}
		m.inputMode, m.modelTarget, m.sidebarFocused = "model", p.target, false
		m.textInput.Placeholder = "Model name for " + p.target + ":"
		m.textInput.SetValue("")
		return m.textInput.Focus()
	case "leader-model":
		return switchLeader(m.hubURL, p.target, chosen.value)
	case "leader":
		if agent := m.agentByID(chosen.value); agent != nil && len(agent.AvailableModels) > 1 {
			m.modelPicker(agent, "leader-model")
			return nil
		}
		return switchLeader(m.hubURL, chosen.value, "")
	case "skill":
		m.sidebarFocused = false
		m.applyCompletion("/" + chosen.value + " ")
		return m.textInput.Focus()
	case "mcp":
		m.sidebarFocused = false
		m.applyCompletion("mcp:" + chosen.value + " ")
		return m.textInput.Focus()
	case "complete-file":
		m.sidebarFocused = false
		val := chosen.value
		if !strings.HasSuffix(val, "/") {
			if isImageFile(val) {
				val = "[imagen: " + val + "] "
			} else {
				val = "[archivo: " + val + "] "
			}
		}
		m.applyCompletion(val)
		return m.textInput.Focus()
	case "help":
		m.sidebarFocused = false
		if chosen.value != "" {
			if handled, cmd := m.handleSlashCommand(chosen.value); handled {
				return cmd
			}
			m.textInput.SetValue(chosen.value + " ")
			m.textInput.CursorEnd()
		}
		return m.textInput.Focus()
	case "copy":
		if chosen.value != "" {
			return copyText(chosen.value, chosen.label)
		}
		return nil
	case "search":
		m.sidebarFocused = false
		if chosen.value != "" {
			return copyText(chosen.value, chosen.label)
		}
		return m.textInput.Focus()
	case "complete-agent", "complete-cmd", "complete-mcp":
		m.sidebarFocused = false
		val := chosen.value
		if !strings.HasSuffix(val, "/") {
			val += " "
		}
		m.applyCompletion(val)
		return m.textInput.Focus()
	}
	return nil
}

func (m *DashboardModel) applyCompletion(val string) {
	text := m.textInput.Value()
	runes := []rune(text)
	if m.completeStart >= 0 && m.completeEnd >= m.completeStart && m.completeEnd <= len(runes) {
		newRunes := append(runes[:m.completeStart], append([]rune(val), runes[m.completeEnd:]...)...)
		m.textInput.SetValue(string(newRunes))
		m.textInput.SetCursor(m.completeStart + len([]rune(val)))
	} else {
		m.textInput.SetValue(val)
		m.textInput.CursorEnd()
	}
	m.completeStart = -1
	m.completeEnd = -1
}

func (m *DashboardModel) modelPicker(agent *hub.AgentState, kind string) {
	if agent == nil {
		m.err = fmt.Errorf("no agent selected")
		return
	}
	p := &picker{kind: kind, title: "Model for " + agentName(agent), target: agent.ID}
	for i, id := range agent.AvailableModels {
		detail := "configured"
		for _, model := range agent.Catalog {
			if model.ID == id {
				detail = model.Tier
				if model.Effort != "" {
					detail += " · effort " + model.Effort
				}
				if model.InputCostPerMillion > 0 || model.OutputCostPerMillion > 0 {
					detail += fmt.Sprintf(" · $%.2f in / $%.2f out per M", model.InputCostPerMillion, model.OutputCostPerMillion)
				}
			}
		}
		label := id
		if id == agent.Model {
			label, p.cursor = "● "+id, i
		}
		p.items = append(p.items, pickItem{label: label, detail: detail, value: id})
	}
	if kind == "model" {
		p.items = append(p.items, pickItem{label: "Custom model…", detail: "type any model name", value: ""})
	}
	m.picker = p
}

// leaderPicker lists agents in hub order (priority first) with provider availability.
func (m *DashboardModel) leaderPicker() {
	if len(m.agents) == 0 {
		m.err = fmt.Errorf("no configured agents; check agents.yaml")
		return
	}
	p := &picker{kind: "leader", title: "Orchestrator"}
	for i, agent := range m.agents {
		parts := []string{agent.App}
		if agent.Kind != "" {
			parts = append(parts, agent.Kind)
		}
		if agent.Priority > 0 {
			parts = append(parts, fmt.Sprintf("#%d", agent.Priority))
		}
		parts = append(parts, connectionLabel(agent.Connection))
		if agent.ID == m.activeLeaderID {
			parts = append(parts, "(current)")
			p.cursor = i
		}
		unavailable := agent.Connection == "unavailable" || agent.Connection == "disabled"
		p.items = append(p.items, pickItem{label: agentGlyph(agent) + " " + agentName(agent), detail: strings.Join(parts, " · "), value: agent.ID, disabled: unavailable})
	}
	m.picker = p
}

func skillPicker(skills []hub.Skill) *picker {
	p := &picker{kind: "skill", title: "Skills and plugins"}
	for _, skill := range skills {
		p.items = append(p.items, pickItem{label: "/" + skill.Name, detail: "[" + skill.Kind + "] " + skill.Description, value: skill.Name})
	}
	if len(p.items) == 0 {
		p.items = []pickItem{{label: "no skills found", detail: "add some under ~/.claude/skills", disabled: true}}
	}
	return p
}

func mcpPicker(items []hub.MCPItem, filter string) *picker {
	p := &picker{kind: "complete-mcp", title: "MCP servers and tools", filter: filter}
	p.items = mcpItemsList(items)
	if len(p.items) == 0 {
		p.items = []pickItem{{label: "no MCP tools found", detail: "configure MCP in ~/.codex or ~/.gemini", disabled: true}}
	}
	return p
}

func commandAndSkillPicker(skills []hub.Skill, filter string) *picker {
	p := &picker{kind: "complete-cmd", title: "Commands and skills", filter: filter}
	p.items = commandAndSkillItems(skills)
	return p
}

func agentPicker(agents []*hub.AgentState, filter string) *picker {
	p := &picker{kind: "complete-agent", title: "Select agent (@)", filter: filter}
	p.items = agentItems(agents)
	return p
}

func filePicker(rootDir, filter string) *picker {
	p := &picker{kind: "complete-file", title: "Select file or directory", filter: filter}
	p.items = fileItems(rootDir, filter)
	if len(p.items) == 0 {
		p.items = []pickItem{{label: "no matching files", detail: rootDir, disabled: true}}
	}
	return p
}

func isImageFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSuffix(path, "/")))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico":
		return true
	}
	return false
}

func helpPicker() *picker {
	p := &picker{kind: "help", title: "Help & Commands Overlay"}
	for _, cmd := range builtInCommands {
		p.items = append(p.items, pickItem{label: cmd.name, detail: cmd.description, value: cmd.name})
	}
	shortcuts := []struct{ key, desc string }{
		{"Tab", "Autocomplete command/agent/file, or toggle focus"},
		{"Ctrl+C", "Exit cleanly from any state"},
		{"Ctrl+P", "Emergency panic stop (halt tasks, clear queue)"},
		{"Ctrl+L", "Clear chat session and context"},
		{"Ctrl+Y", "Copy selected message to clipboard"},
		{"Ctrl+F", "Search conversation history (/search)"},
		{"Ctrl+T", "Copy full conversation transcript"},
		{"Alt+Up / Alt+Down", "Navigate and select conversation messages to copy"},
		{"F1", "Open this Help and shortcuts overlay"},
		{"F2", "Switch active orchestrator / leader"},
		{"F3", "Change orchestrator model"},
		{"F4", "Change selected worker agent model"},
		{"F5", "Cycle reasoning effort (auto/low/medium/high/max)"},
		{"F7", "Open or close the office view (arrows move, Enter opens a chat, Esc goes back)"},
	}
	for _, sc := range shortcuts {
		p.items = append(p.items, pickItem{label: "[" + sc.key + "]", detail: sc.desc, value: ""})
	}
	return p
}

func copyPicker(messages []hub.ChatMessage, transcriptText string) *picker {
	p := &picker{kind: "copy", title: "Select Message to Copy"}
	if transcriptText != "" {
		p.items = append(p.items, pickItem{
			label:  "󰈔 [Full Transcript]",
			detail: "Copy entire conversation transcript as Markdown",
			value:  transcriptText,
		})
	}
	visible := visibleMessages(messages)
	for i := len(visible) - 1; i >= 0; i-- {
		msg := visible[i]
		who := "Assistant"
		if isUserMessage(msg) {
			who = "You"
		} else if msg.AgentID != "" {
			who = msg.AgentID
		}
		preview := strings.ReplaceAll(safeText(msg.Text), "\n", " ")
		if len(preview) > 60 {
			preview = preview[:57] + "..."
		}
		label := fmt.Sprintf("#%d %s", i+1, who)
		p.items = append(p.items, pickItem{
			label:  label,
			detail: preview,
			value:  msg.Text,
		})
	}
	if len(p.items) == 0 {
		p.items = append(p.items, pickItem{label: "No messages yet", detail: "Conversation is empty", disabled: true})
	}
	return p
}

func searchPicker(messages []hub.ChatMessage, initialQuery string) *picker {
	p := &picker{kind: "search", title: "Search Conversation History (/search or Ctrl+F)", filter: initialQuery}
	visible := visibleMessages(messages)
	for i := len(visible) - 1; i >= 0; i-- {
		msg := visible[i]
		who := "Assistant"
		if isUserMessage(msg) {
			who = "You"
		} else if msg.AgentID != "" {
			who = msg.AgentID
		}
		preview := strings.ReplaceAll(safeText(msg.Text), "\n", " ")
		if len(preview) > 60 {
			preview = preview[:57] + "..."
		}
		label := fmt.Sprintf("#%d %s", i+1, who)
		p.items = append(p.items, pickItem{
			label:  label,
			detail: preview,
			value:  msg.Text,
		})
	}
	if len(p.items) == 0 {
		p.items = append(p.items, pickItem{label: "No messages yet", detail: "Conversation is empty", disabled: true})
	}
	return p
}
