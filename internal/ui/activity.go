package ui

import (
	"strings"

	"github.com/racconrad/ohagents/internal/hub"
)

// activityLines shows which skills and MCP servers a task called, and whether they were loaded at all.
func activityLines(task *hub.TaskRecord) []string {
	var lines []string
	if task.Mode == "lean" {
		lines = append(lines, muted.Render("Mode: lean (skills and MCP not loaded)"))
	} else if task.Mode == "full" {
		lines = append(lines, "Mode: full (skills and MCP loaded)")
	}
	if len(task.Skills) > 0 {
		lines = append(lines, "Skills used: "+safeText(strings.Join(task.Skills, ", ")))
	}
	if len(task.MCP) > 0 {
		lines = append(lines, "MCP used: "+safeText(strings.Join(task.MCP, ", ")))
	}
	return lines
}
