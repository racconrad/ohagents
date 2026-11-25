package ui

import "strings"

// logo spells "oh" and "agents" in half-block letters, three rows high.
var logoOh = []string{"█▀▀█ █   ", "█  █ █▀▀█", "▀▀▀▀ ▀  ▀"}
var logoAgents = []string{"█▀▀█ █▀▀▀ █▀▀▀ █▀▀▄ ▀█▀ █▀▀▀", "█▀▀█ █ ▀█ █▀▀  █  █  █  ▀▀▀█", "▀  ▀ ▀▀▀▀ ▀▀▀▀ ▀  ▀  ▀  ▀▀▀▀"}

const logoWidth = 38

// welcome is the empty-conversation screen: the logo when it fits, then how to start.
func welcome(width int) string {
	var b strings.Builder
	if width >= logoWidth+2 {
		for i := range logoOh {
			b.WriteString(" " + muted.Render(logoOh[i]) + " " + heading.Render(logoAgents[i]) + "\n")
		}
	} else {
		b.WriteString(heading.Render(" ohagents") + "\n")
	}
	b.WriteString(muted.Render(" multi-agent orchestration for your terminal") + "\n\n")
	tips := [][2]string{
		{"", "Write a message to talk with the lead agent"},
		{"", "@agent <task> sends work to one agent"},
		{"", "/orchestrate <goal> plans and runs it across agents"},
		{"", "/ for commands, ctrl+k to search, ctrl+a for actions"},
	}
	for _, t := range tips {
		b.WriteString(" " + accent.Render(t[0]) + "  " + muted.Render(t[1]) + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}
