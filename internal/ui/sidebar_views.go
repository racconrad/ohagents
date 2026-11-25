package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/hub"
)

func (m DashboardModel) taskRow(task hub.TaskRecord, isSelected bool, width int) []string {
	glyph := map[string]string{"completed": "󰄬", "failed": "󰅚", "canceled": "󰜺"}[task.Status]
	if isLive(task) {
		glyph = m.spinner()
	}
	marker := "  "
	if isSelected {
		marker = "> "
	}
	text := strings.Join(strings.Fields(safeText(task.Task)), " ")
	detail := "  → " + safeText(task.To) + " · " + safeText(task.Model)
	if task.Duration != "" {
		detail += " · " + safeText(task.Duration)
	} else if !task.CreatedAt.IsZero() {
		detail += " · " + elapsed(task.CreatedAt)
	}
	first, second := marker+glyph+" "+text, detail
	if isSelected {
		return []string{selected.Render(padLine(first, width)), selected.Render(padLine(second, width))}
	}
	if task.Status == "failed" {
		first = danger.Render(padLine(first, width))
	}
	return []string{first, muted.Render(second)}
}

func (m DashboardModel) flowLines(width int) []string {
	if len(m.flow) == 0 {
		return []string{"No active plan phases."}
	}
	var lines []string
	start := min(m.listStart, len(m.flow))
	end := min(len(m.flow), start+m.visibleRows())
	for index, step := range m.flow[start:end] {
		i := start + index
		glyph := "·"
		switch step.Status {
		case "done", "completed":
			glyph = ""
		case "running":
			glyph = m.spinner()
		case "failed":
			glyph = ""
		case "retry":
			glyph = "󰑓"
		case "blocked":
			glyph = "󰅚"
		}
		agent := step.Agent
		if agent == "" {
			agent = "auto"
		}
		line := fmt.Sprintf("  %d. %s [%s] %s", i+1, glyph, agent, step.Task)
		if step.Status == "failed" || step.Status == "blocked" {
			lines = append(lines, danger.Render(padLine(line, width)))
		} else if step.Status == "done" || step.Status == "completed" {
			lines = append(lines, active.Render(padLine(line, width)))
		} else {
			lines = append(lines, padLine(line, width))
		}
		if step.Note != "" {
			lines = append(lines, muted.Render(padLine("     ↳ "+step.Note, width)))
		}
	}
	return lines
}

func (m DashboardModel) worktreeLines(width int) []string {
	if len(m.worktrees) == 0 {
		return []string{"No active worktrees."}
	}
	var lines []string
	start := min(m.listStart, len(m.worktrees))
	end := min(len(m.worktrees), start+m.visibleRows())
	for index, wt := range m.worktrees[start:end] {
		i := start + index
		glyph := "○"
		status := muted.Render("idle")
		if wt.Active {
			glyph = m.spinner()
			status = warning.Render("working")
		}
		marker := "  "
		if i == m.cursorIndex() {
			marker = "> "
		}
		branch := wt.Branch
		if branch == "" {
			branch = "main"
		}
		agents := strings.Join(wt.Agents, ", ")
		if agents == "" {
			agents = "unassigned"
		}
		diffIndicator := ""
		if diff, ok := m.worktreeDiffs[wt.Path]; ok && strings.TrimSpace(diff) != "" {
			diffIndicator = " · " + active.Render("󰊢 diff")
		}
		first := fmt.Sprintf("%s%s %s [%s]%s  %s", marker, glyph, safeText(wt.Path), safeText(branch), diffIndicator, status)
		second := fmt.Sprintf("    ↳ agents: %s", safeText(agents))
		if i == m.cursorIndex() {
			lines = append(lines, selected.Render(padLine(first, width)), selected.Render(padLine(second, width)))
		} else {
			lines = append(lines, padLine(first, width), muted.Render(padLine(second, width)))
		}
	}
	return lines
}

func agentGlyph(agent *hub.AgentState) string {
	if agent != nil && strings.TrimSpace(agent.Icon) != "" {
		return safeText(agent.Icon)
	}
	return agentIcon(agent)
}

func bar(used, limit int64, cells int) string {
	if limit <= 0 {
		return strings.Repeat("░", cells)
	}
	pct := min(100, int(used*100/limit))
	filled := pct * cells / 100
	return strings.Repeat("█", filled) + strings.Repeat("░", cells-filled)
}

// usageDetails shows provider quota windows plus per-provider and per-agent token usage.
func (m DashboardModel) usageDetails() string {
	lines := quotaLines(m.providerUsage)
	lines = append(lines, heading.Render("Session"), fmt.Sprintf("[%s] %d/%s tokens", bar(m.totalTokens+m.reservedTokens+m.unverifiedTokens, m.maxTokens, 10), m.totalTokens, limitText(m.maxTokens)), "")
	lines = append(lines, heading.Render("Agents"))
	for _, agent := range m.agents {
		used := agent.TokensUsed + agent.ReservedTokens + agent.UnverifiedTokens
		lines = append(lines, fmt.Sprintf("%s %s [%s] %d/%s  %s", agentGlyph(agent), agentName(agent), bar(used, agent.TokenLimit, 6), used, limitText(agent.TokenLimit), muted.Render(safeText(agent.App)+" · "+connectionLabel(agent.Connection))))
	}
	lines = append(lines, "")
	lines = append(lines, muted.Render("Limits: Claude via OAuth usage endpoint,\nCodex from its last session. Tokens: CLI output."))
	return strings.Join(lines, "\n")
}

func limitText(limit int64) string {
	if limit <= 0 {
		return "unlimited"
	}
	return fmt.Sprint(limit)
}

func (m DashboardModel) usageLines(width int) []string {
	var lines []string
	lines = append(lines, heading.Render("󰄫 Consumo de Tokens (Diagnóstico)"))
	lines = append(lines, muted.Render(strings.Repeat("─", width)))

	sessionTotal := m.totalTokens + m.reservedTokens + m.unverifiedTokens
	lines = append(lines, fmt.Sprintf("Total Sesión: %s tokens  [%s]", fmtTokens(sessionTotal), bar(sessionTotal, m.maxTokens, 10)))
	lines = append(lines, "")

	lines = append(lines, heading.Render("Por Modelo:"))
	if len(m.tokenBreakdown.ByModel) == 0 {
		lines = append(lines, muted.Render("  Sin consumo de modelos registrado aún."))
	} else {
		for model, tok := range m.tokenBreakdown.ByModel {
			pct := 0.0
			if sessionTotal > 0 {
				pct = float64(tok) * 100.0 / float64(sessionTotal)
			}
			barStr := bar(tok, sessionTotal, 8)
			lines = append(lines, fmt.Sprintf("  %-20s [%s] %s (%2.0f%%)", ansi.Truncate(model, 20, "…"), barStr, fmtTokens(tok), pct))
		}
	}
	lines = append(lines, "")

	lines = append(lines, heading.Render("Por Habilidades (#skills):"))
	if len(m.tokenBreakdown.BySkill) == 0 {
		lines = append(lines, muted.Render("  Sin habilidades ejecutadas aún."))
	} else {
		for sk, tok := range m.tokenBreakdown.BySkill {
			pct := 0.0
			if sessionTotal > 0 {
				pct = float64(tok) * 100.0 / float64(sessionTotal)
			}
			barStr := bar(tok, sessionTotal, 8)
			lines = append(lines, fmt.Sprintf("  #%-19s [%s] %s (%2.0f%%)", ansi.Truncate(sk, 19, "…"), barStr, fmtTokens(tok), pct))
		}
	}
	lines = append(lines, "")

	lines = append(lines, heading.Render("Prompt Base vs Respuestas:"))
	promptTok := m.tokenBreakdown.PromptTokens
	complTok := m.tokenBreakdown.CompletionTokens
	both := promptTok + complTok
	pPct, cPct := 0.0, 0.0
	if both > 0 {
		pPct = float64(promptTok) * 100.0 / float64(both)
		cPct = float64(complTok) * 100.0 / float64(both)
	}
	lines = append(lines, fmt.Sprintf("  Prompt Base / Entrada: [%s] %s (%2.0f%%)", bar(promptTok, both, 8), fmtTokens(promptTok), pPct))
	lines = append(lines, fmt.Sprintf("  Salida / Respuestas:   [%s] %s (%2.0f%%)", bar(complTok, both, 8), fmtTokens(complTok), cPct))
	lines = append(lines, "")

	if len(m.providerUsage) > 0 {
		lines = append(lines, heading.Render("Límites de Suscripción:"))
		for _, snap := range m.providerUsage {
			for _, w := range snap.Windows {
				lines = append(lines, fmt.Sprintf("  %-9s [%s] %3.0f%%  %s", w.Label, bar(int64(w.Percent), 100, 8), w.Percent, muted.Render(resetIn(w.ResetsAt))))
			}
		}
	}

	return lines
}

func (m DashboardModel) subChatLines(width int) []string {
	agent := m.selectedAgent()
	if agent == nil {
		return []string{muted.Render("No agent selected. Press 1 to pick an agent.")}
	}
	var lines []string
	header := active.Bold(true).Render(fmt.Sprintf("%s @%s", agentGlyph(agent), agent.ID))
	if agent.Name != "" {
		header += fmt.Sprintf(" (%s)", agent.Name)
	}
	header += " · " + muted.Render(agent.App)
	if agent.Role != "" {
		header += " · " + accent.Render(agent.Role)
	}
	lines = append(lines, header)

	statusLine := fmt.Sprintf("Status: %s │ Model: %s │ Tokens: %s", agent.Status, agent.Model, fmtTokens(agent.TokensUsed))
	if agent.Kind != "" {
		statusLine += fmt.Sprintf(" │ Kind: %s", agent.Kind)
	}
	lines = append(lines, muted.Render(statusLine))

	var agentTasks []hub.TaskRecord
	for i := len(m.tasks) - 1; i >= 0; i-- {
		if m.tasks[i].To == agent.ID {
			agentTasks = append(agentTasks, m.tasks[i])
		}
	}

	lines = append(lines, muted.Render(strings.Repeat("─", width)))
	if len(agentTasks) == 0 {
		lines = append(lines, muted.Render("No tasks assigned to this agent yet."))
	} else {
		lines = append(lines, heading.Render(fmt.Sprintf("Interactions / SubChat (%d):", len(agentTasks))))
		for i, t := range agentTasks {
			if i >= 4 {
				break
			}
			stIcon := ""
			stColor := muted
			switch t.Status {
			case "running", "dispatched":
				stIcon = m.spinner()
				stColor = active
			case "failed":
				stIcon = ""
				stColor = danger
			case "completed":
				stIcon = ""
				stColor = active
			}
			tLine := fmt.Sprintf("%s [%s] %s (%s)", stColor.Render(stIcon), t.ID, ansi.Truncate(t.Task, max(10, width-20), "…"), t.Duration)
			lines = append(lines, tLine)
			if t.Output != "" {
				outSnippet := ansi.Truncate(strings.ReplaceAll(t.Output, "\n", " "), max(10, width-6), "…")
				lines = append(lines, muted.Render("  ↳ "+outSnippet))
			}
			if t.Error != "" {
				errSnippet := ansi.Truncate(t.Error, max(10, width-6), "…")
				lines = append(lines, danger.Render("  ↳  "+errSnippet))
			}
		}
	}

	lines = append(lines, muted.Render(strings.Repeat("─", width)))
	lines = append(lines, active.Render("Action: ")+muted.Render("/sub @"+agent.ID+" <instructions>")+" "+muted.Render("or @"+agent.ID+" in chat"))
	return lines
}
