package ui

import (
	"fmt"
	"strings"

	"github.com/racconrad/ohagents/internal/hub"
)

func helpPicker() *picker {
	p := &picker{kind: "help", title: "Help and commands", placeholder: "Search commands and shortcuts"}
	for _, cmd := range builtInCommands {
		p.items = append(p.items, pickItem{label: cmd.name, detail: cmd.description, meta: commandKeys[cmd.name], value: cmd.name, group: "Commands"})
	}
	shortcuts := []struct{ key, desc string }{
		{"Ctrl+K", "Open the command palette: commands, agents, models, views, skills"},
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
		p.items = append(p.items, pickItem{label: sc.key, detail: sc.desc, group: "Shortcuts"})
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
