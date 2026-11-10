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
	return m.pickerDone(m.picker.key(msg))
}

// pickerDone closes the picker when asked and runs what the chosen item stands for.
func (m *DashboardModel) pickerDone(closed bool, chosen *pickItem) tea.Cmd {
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
	case "palette":
		if chosen.group == groupSkills {
			m.sidebarFocused = false
			m.applyCompletion(chosen.value + " ")
			return m.textInput.Focus()
		}
		_, cmd := m.handleSlashCommand(chosen.value)
		return cmd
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
	case "actions":
		return m.executeAction(chosen.value)
	case "chat-select":
		m.sidebarFocused = false
		if chosen.value != "" {
			return m.openAgentChat(chosen.value)
		}
		return m.textInput.Focus()
	case "complete-mcp":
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
	p := &picker{kind: kind, title: "Model for " + agentName(agent), target: agent.ID, placeholder: "Search models"}
	for i, id := range agent.AvailableModels {
		current := id == agent.Model
		if current {
			p.cursor = i
		}
		p.items = append(p.items, pickItem{label: id, detail: modelDetail(agent, id), meta: safeText(agent.App), value: id, current: current})
	}
	if kind == "model" {
		p.items = append(p.items, pickItem{label: "Custom model…", detail: "type any model name", value: ""})
	}
	m.picker = p
}

// modelDetail is the secondary line for a model: tier, effort and price when the catalog knows them.
func modelDetail(agent *hub.AgentState, id string) string {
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
	return detail
}

// leaderPicker lists agents in hub order (priority first) with provider availability.
func (m *DashboardModel) leaderPicker() {
	if len(m.agents) == 0 {
		m.err = fmt.Errorf("no configured agents; check agents.yaml")
		return
	}
	p := &picker{kind: "leader", title: "Orchestrator", placeholder: "Search agents"}
	for i, agent := range m.agents {
		var parts []string
		if agent.Kind != "" {
			parts = append(parts, agent.Kind)
		}
		if agent.Priority > 0 {
			parts = append(parts, fmt.Sprintf("#%d", agent.Priority))
		}
		parts = append(parts, connectionLabel(agent.Connection))
		current := agent.ID == m.activeLeaderID
		if current {
			p.cursor = i
		}
		unavailable := agent.Connection == "unavailable" || agent.Connection == "disabled"
		p.items = append(p.items, pickItem{label: agentGlyph(agent) + " " + agentName(agent), detail: strings.Join(parts, " · "), meta: safeText(agent.App), value: agent.ID, disabled: unavailable, current: current})
	}
	m.picker = p
}

func skillPicker(skills []hub.Skill) *picker {
	p := &picker{kind: "skill", title: "Skills and plugins", placeholder: "Search skills"}
	for _, skill := range skills {
		p.items = append(p.items, pickItem{label: "/" + skill.Name, detail: skill.Description, meta: skill.Kind, value: skill.Name})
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

func isImageFile(path string) bool {
	ext := strings.ToLower(filepath.Ext(strings.TrimSuffix(path, "/")))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico":
		return true
	}
	return false
}
