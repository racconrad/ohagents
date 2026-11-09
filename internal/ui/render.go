package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/hub"
)

var (
	heading  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{Light: "#0F172A", Dark: "#F8FAFC"})
	muted    = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#64748B", Dark: "#94A3B8"})
	warning  = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#D97706", Dark: "#FBBF24"})
	danger   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#DC2626", Dark: "#F87171"})
	active   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#0284C7", Dark: "#38BDF8"})
	accent   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#7C3AED", Dark: "#A78BFA"})
	selected = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#FFFFFF", Dark: "#FFFFFF"}).Background(lipgloss.AdaptiveColor{Light: "#0284C7", Dark: "#0369A1"}).Bold(true)
)

type dashboardLayout struct {
	chatWidth, agentWidth, bodyHeight, top int
	twoColumns, compact                    bool
}

func (m DashboardModel) layout() dashboardLayout {
	compact := m.width >= 32 && m.width < 70
	twoColumns := (m.width >= 70 || compact) && !m.sidebarHidden
	layout := dashboardLayout{chatWidth: m.width, agentWidth: m.width, top: len(m.headerLines(compact)), twoColumns: twoColumns, compact: compact}
	layout.bodyHeight = max(3, m.height-layout.top-1)
	if twoColumns {
		if compact {
			layout.agentWidth = 18
			layout.chatWidth = m.width - layout.agentWidth - 1
		} else {
			layout.agentWidth = min(40, max(39, m.width*38/100))
			layout.chatWidth = m.width - layout.agentWidth - 1
		}
	} else {
		layout.chatWidth = m.width
		layout.agentWidth = 0
	}
	return layout
}
func safeText(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, strings.ReplaceAll(ansi.Strip(text), "\t", "    "))
}

func (m DashboardModel) View() string {
	if !m.isLoaded {
		return "Connecting to the orchestration hub..."
	}
	layout := m.layout()
	lines := m.headerLines(layout.compact)
	chat := m.chatPanel(layout)
	agents := m.agentsPanel(layout)
	body := chat
	if layout.twoColumns {
		body = lipgloss.JoinHorizontal(lipgloss.Top, agents, " ", chat)
	} else if m.sidebarFocused {
		body = agents
	}
	if m.office {
		body = m.officeView(layout)
	}
	if overlay := m.overlay(layout); overlay != "" {
		body = overlay
	}
	lines = append(lines, body, muted.Render(m.hint()))
	return fitView(strings.Join(lines, "\n"), m.width, m.height)
}
func (m DashboardModel) overlay(layout dashboardLayout) string {
	width := min(m.width, 76)
	var box string
	switch {
	case m.form != nil:
		box = m.form.view(width, layout.bodyHeight)
	case m.picker != nil:
		box = m.picker.view(width, layout.bodyHeight)
	default:
		return ""
	}
	return lipgloss.Place(m.width, layout.bodyHeight, lipgloss.Center, lipgloss.Top, box)
}

func (m DashboardModel) pathLine() string {
	root := m.projectRoot
	if root == "" {
		root = m.localRoot
	}
	if w := ansi.StringWidth(root); w > max(1, m.width-4) {
		root = "…" + ansi.TruncateLeft(root, w-max(1, m.width-5), "")
	}
	line := "" + safeText(root)
	if m.projectRoot != "" && m.localRoot != "" && !sameDir(m.projectRoot, m.localRoot) {
		line += "  " + warning.Render("󰀦 hub runs here, not in "+safeText(m.localRoot))
	}
	return muted.Render(line)
}

func sameDir(a, b string) bool {
	resolve := func(p string) string {
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	return resolve(a) == resolve(b)
}

func (m DashboardModel) hint() string {
	if m.office && m.notice == "" && m.picker == nil {
		return officeHint()
	}
	if m.layout().compact && m.cancelTaskID == "" && m.notice == "" && m.form == nil && m.picker == nil {
		if m.sidebarFocused {
			return "Tab chat │ ↑↓ navigate │ /help"
		}
		return "Tab agents │ Enter send │ /help"
	}
	switch {
	case m.cancelTaskID != "":
		return "󰀦 Cancel selected task? Press y to confirm or n to keep it running."
	case m.notice != "":
		return "󰄬 " + m.notice
	case m.form != nil || m.picker != nil:
		return "Esc closes this window"
	case m.sidebarFocused:
		return "Tab chat │ ↑↓ select │ /help"
	}
	return "Tab sidebar │ Enter send │ /help"
}

func (m DashboardModel) flowHeader() string {
	if len(m.flow) == 0 {
		return ""
	}
	var steps []string
	for i, step := range m.flow {
		glyph := "·"
		switch step.Status {
		case "done":
			glyph = "✓"
		case "running":
			glyph = m.spinner()
		case "failed":
			glyph = "✗"
		case "retry":
			glyph = "󰑓"
		}
		agent := step.Agent
		if agent == "" {
			agent = "auto"
		}
		steps = append(steps, fmt.Sprintf("[%d. %s %s]", i+1, agent, glyph))
	}
	return active.Render("󰚩 Flow: ") + muted.Render(strings.Join(steps, " ──> ")) + "\n"
}

func (m DashboardModel) renderDropdown(width, height int) string {
	if m.dropdown == nil || !m.dropdown.active || len(m.dropdown.items) == 0 || height < 3 || width < 5 {
		return ""
	}
	boxWidth := min(width, 72)
	var lines []string
	header := active.Render("╭" + padLine("─ Autocomplete (↑↓ move, Tab select, Esc cancel)", boxWidth-2) + "╮")
	lines = append(lines, header)

	maxItems := min(5, height-2)
	start := 0
	if m.dropdown.selected >= maxItems {
		start = m.dropdown.selected - maxItems + 1
	}
	end := min(len(m.dropdown.items), start+maxItems)

	for i := start; i < end; i++ {
		item := m.dropdown.items[i]
		marker := "  "
		lineContent := item.label
		if item.detail != "" {
			lineContent += " " + muted.Render(item.detail)
		}
		if i == m.dropdown.selected {
			marker = active.Bold(true).Render("▸ ")
			lineContent = selected.Render(ansi.Truncate(item.label, boxWidth-8, ""))
			if item.detail != "" {
				lineContent += " " + active.Render(ansi.Truncate(item.detail, max(0, boxWidth-ansi.StringWidth(item.label)-10), ""))
			}
		}
		truncated := ansi.Truncate(marker+lineContent, boxWidth-4, "")
		padding := strings.Repeat(" ", max(0, boxWidth-4-ansi.StringWidth(truncated)))
		lines = append(lines, active.Render("│ ")+truncated+padding+active.Render(" │"))
	}
	lines = append(lines, active.Render("╰"+strings.Repeat("─", max(0, boxWidth-2))+"╯"))
	return strings.Join(lines, "\n")
}

func (m DashboardModel) chatState() string {
	state := ""
	if m.inputMode == "model" {
		state = "Enter to apply the model, Esc to cancel"
	} else if m.sending {
		state = "Sending to orchestrator..."
		if m.focusedChatAgentID != "" {
			state = "Sending to " + safeText(m.focusedChatAgentID) + "..."
		}
	} else if !m.connected {
		state = "󰀦 Hub offline · escribe '/retry' para reconectar"
	} else if strings.HasPrefix(m.textInput.Value(), "/") {
		if suggestions := commandSuggestions(m.textInput.Value()); len(suggestions) > 0 {
			state = "󰘳 " + strings.Join(suggestions, "  ") + " (Tab)"
		}
	}
	return state
}

func (m DashboardModel) chatFooter(layout dashboardLayout) string {
	parts := []string{muted.Render(strings.Repeat("─", max(1, layout.chatWidth-4)))}
	state := m.chatState()
	available := layout.bodyHeight - 4 - strings.Count(m.flowHeader(), "\n") - m.textInput.Height()
	if state != "" {
		available--
	}
	if dropdown := m.renderDropdown(layout.chatWidth-4, available); dropdown != "" {
		parts = append(parts, dropdown)
	}
	parts = append(parts, m.targetBadge(), m.textInput.View())
	if state != "" {
		parts = append(parts, muted.Render(state))
	}
	return strings.Join(parts, "\n")
}

func (m DashboardModel) chatPanel(layout dashboardLayout) string {
	content := m.flowHeader()
	if m.viewport.Height > 0 {
		content += m.viewport.View() + "\n"
	}
	content += m.chatFooter(layout)
	return renderPanel(m.chatTitle(), content, layout.chatWidth, layout.bodyHeight, !m.sidebarFocused)
}

// agentName is the label shown to the user; the ID stays the stable key.
func agentName(agent *hub.AgentState) string {
	if agent.Name != "" {
		return safeText(agent.Name)
	}
	return safeText(agent.ID)
}

func agentIcon(agent *hub.AgentState) string {
	if agent == nil {
		return ""
	}
	if agent.Role == "leader" {
		return "󰚩"
	}
	switch strings.ToLower(agent.App) {
	case "claude":
		return "󰛄"
	case "codex":
		return ""
	case "agy", "antigravity":
		return "󰊭"
	case "custom":
		return "󰒓"
	default:
		return ""
	}
}

func connectionLabel(connection string) string {
	switch connection {
	case "cli_ready":
		return "󰄬 CLI ready"
	case "unchecked":
		return "󰁦 not checked"
	case "disabled":
		return "󰄮 disabled"
	case "unavailable":
		return "󰅚 unavailable"
	default:
		return " unknown"
	}
}
func (m DashboardModel) spinner() string { return []string{"|", "/", "-", "\\"}[m.frame%4] }

func renderPanel(title, content string, width, height int, focused bool) string {
	if width < 5 || height < 3 {
		return fitView(content, width, height)
	}
	border := muted
	if focused {
		border = active
	}
	title = ansi.Truncate(title, width-6, "")
	top := "╭─ " + title + " " + strings.Repeat("─", max(0, width-5-ansi.StringWidth(title))) + "╮"
	lines := []string{border.Render(top)}
	body := strings.Split(content, "\n")
	for row := 0; row < height-2; row++ {
		line := ""
		if row < len(body) {
			line = body[row]
		}
		lines = append(lines, border.Render("│")+" "+padLine(line, width-4)+" "+border.Render("│"))
	}
	lines = append(lines, border.Render("╰"+strings.Repeat("─", width-2)+"╯"))
	return strings.Join(lines, "\n")
}
func padLine(line string, width int) string {
	line = ansi.Truncate(line, max(0, width), "")
	return line + strings.Repeat(" ", max(0, width-ansi.StringWidth(line)))
}
func fitView(view string, width, height int) string {
	lines := strings.Split(view, "\n")
	if len(lines) > height {
		lines = lines[:max(0, height)]
	}
	for index, line := range lines {
		lines[index] = ansi.Truncate(line, max(0, width), "")
	}
	return strings.Join(lines, "\n")
}

// chatTitle says who the messages go to, with its model and effort, so replies from workers are never a surprise.
func (m DashboardModel) chatTitle() string {
	if m.focusedChatAgentID != "" {
		if agent := m.agentByID(m.focusedChatAgentID); agent != nil {
			return fmt.Sprintf("Agent Chat -> %s (%s) [Esc: volver al orquestador]", agentName(agent), safeText(agent.Model))
		}
		return "Agent Chat -> " + safeText(m.focusedChatAgentID) + " [Esc: volver al orquestador]"
	}
	agent := m.agentByID(m.activeLeaderID)
	if agent == nil {
		return "Chat"
	}
	model := safeText(m.activeLeaderModel)
	if model == "" {
		model = safeText(agent.Model)
	}
	app := ""
	if agent.App != "" {
		app = " (" + safeText(agent.App) + ")"
	}
	return fmt.Sprintf("Chat → %s%s · %s · effort %s", agentName(agent), app, model, effortWord(agent))
}
