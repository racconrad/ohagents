package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func (m DashboardModel) headerHeight(compact bool) int {
	h := 3
	if !compact {
		h = 4
	}
	if m.err != nil || m.connectionErr != nil {
		h++
	}
	return h
}

func (m DashboardModel) headerLines(compact bool) []string {
	title := active.Bold(true).Render("kagents")
	if m.planning {
		title += "  " + warning.Render(m.spinner()+" planning")
	}
	if !m.planStartedAt.IsZero() {
		elapsed := time.Since(m.planStartedAt).Round(time.Second)
		title += "  " + accent.Render(fmt.Sprintf("󱑂 %02d:%02d", int(elapsed.Minutes()), int(elapsed.Seconds())%60))
	} else if m.planDuration != "" {
		title += "  " + muted.Render("󱑂 "+m.planDuration)
	}
	lines := append([]string{title}, strings.Split(companionBadge(m.frame, m.hasActivity(), m.connected, m.circuitTripped), "\n")...)
	if !compact {
		tokens := fmt.Sprintf("Σ %s/%s", fmtTokens(m.totalTokens), limitShort(m.maxTokens))
		if m.circuitTripped {
			tokens = "󰅚 BUDGET BLOCKED"
		}
		hubState := "Hub ok"
		if !m.connected {
			hubState = "Hub offline"
		} else if m.streamDown {
			hubState = "Hub stream reconnecting"
		}
		status := muted.Render(hubState + " │ " + tokens)
		path := m.pathLine()
		gap := max(2, m.width-ansi.StringWidth(path)-ansi.StringWidth(status))
		lines = append(lines, path+strings.Repeat(" ", gap)+status)
	}
	if m.err != nil {
		lines = append(lines, danger.Render("Action failed: "+strings.ReplaceAll(safeText(m.err.Error()), "\n", " ")))
	} else if m.connectionErr != nil {
		lines = append(lines, danger.Render("󰅚 Hub offline: "+strings.ReplaceAll(safeText(m.connectionErr.Error()), "\n", " ")+" │ Soluciones: [1] kagents launch [2] kagents doctor [r] reconectar"))
	}
	return lines
}
