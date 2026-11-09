package provider

import (
	"encoding/json"
	"strings"
)

type codexActionEvent struct {
	Type string `json:"type"`
	Item struct {
		Type    string `json:"type"`
		Text    string `json:"text"`
		Command string `json:"command"`
		Server  string `json:"server"`
		Tool    string `json:"tool"`
		Query   string `json:"query"`
		Changes []struct {
			Path string `json:"path"`
		} `json:"changes"`
	} `json:"item"`
}

// Action reads `codex exec --json`. Command and MCP calls were captured from a real run; the
// reasoning, file_change and web_search item types follow Codex's documented schema and were not captured.
func (codexDriver) Action(line []byte) (Action, bool) {
	var event codexActionEvent
	if json.Unmarshal(line, &event) != nil {
		return Action{}, false
	}
	item := event.Item
	switch event.Type {
	case "turn.started":
		return Action{ActionThinking, ""}, true
	case "item.started", "item.completed":
	default:
		return Action{}, false
	}
	started := event.Type == "item.started"
	switch item.Type {
	case "command_execution":
		if started {
			return Action{ActionCommand, clipLine(unwrapShell(item.Command), labelLimit)}, true
		}
		return Action{ActionThinking, ""}, true
	case "mcp_tool_call":
		if started {
			return Action{ActionTool, item.Server + "." + item.Tool}, true
		}
		return Action{ActionThinking, ""}, true
	case "web_search":
		return Action{ActionTool, clipLine("web search "+item.Query, labelLimit)}, true
	case "file_change":
		label := ""
		if len(item.Changes) > 0 {
			label = shortPath(item.Changes[0].Path)
		}
		return Action{ActionEdit, label}, true
	case "reasoning":
		return Action{ActionThinking, ""}, true
	case "agent_message":
		if !started && strings.TrimSpace(item.Text) != "" {
			return Action{ActionWorking, clipLine(item.Text, labelLimit)}, true
		}
	}
	return Action{}, false
}
