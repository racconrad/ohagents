package provider

import (
	"encoding/json"
	"strings"
)

type codexEvent struct {
	Type string `json:"type"`
	Item struct {
		Type    string `json:"type"`
		Text    string `json:"text"`
		Command string `json:"command"`
		Server  string `json:"server"`
		Tool    string `json:"tool"`
	} `json:"item"`
}

// Filter keeps what decodeCodex needs plus slim tool events; command output and reasoning are dropped.
func (codexDriver) Filter(line []byte) (keep []byte, progress string) {
	var event codexEvent
	if json.Unmarshal(line, &event) != nil {
		return nil, ""
	}
	item := event.Item
	switch {
	case event.Type == "thread.started" || event.Type == "turn.completed" || event.Type == "turn.failed" || event.Type == "error":
		return line, ""
	case event.Type == "item.started" && item.Type == "command_execution":
		return nil, "$ " + clipLine(item.Command, 160)
	case event.Type == "item.started" && item.Type == "mcp_tool_call":
		return nil, "mcp " + item.Server + "." + item.Tool
	case event.Type == "item.completed" && item.Type == "agent_message":
		return line, clipLine(item.Text, 160)
	case event.Type == "item.completed" && (item.Type == "command_execution" || item.Type == "mcp_tool_call"):
		slim, _ := json.Marshal(map[string]any{"type": event.Type, "item": map[string]string{"type": item.Type, "command": item.Command, "server": item.Server, "tool": item.Tool}})
		return slim, ""
	}
	return nil, ""
}

// codexUse counts MCP servers called and skills read (Codex reads a skill by opening its SKILL.md).
func (a *activity) addCodex(event codexEvent) {
	switch event.Item.Type {
	case "mcp_tool_call":
		if a.mcp == nil {
			a.mcp = map[string]int{}
		}
		a.mcp[event.Item.Server]++
	case "command_execution":
		a.addSkill(skillFromCommand(event.Item.Command))
	}
}

func (a *activity) addSkill(name string) {
	if name == "" {
		return
	}
	if a.skills == nil {
		a.skills = map[string]int{}
	}
	a.skills[name]++
}

// skillFromCommand returns the skill directory name when a shell command reads a SKILL.md.
func skillFromCommand(command string) string {
	i := strings.Index(command, "/SKILL.md")
	if i < 0 {
		return ""
	}
	dir := command[:i]
	if j := strings.LastIndexAny(dir, "/ '\""); j >= 0 {
		dir = dir[j+1:]
	}
	return dir
}

func (a *activity) lines() (skills, mcp []string) { return names(a.skills), names(a.mcp) }
