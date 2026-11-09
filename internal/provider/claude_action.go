package provider

import (
	"encoding/json"
	"strings"
)

type claudeActionEvent struct {
	Type    string `json:"type"`
	Message struct {
		Content []struct {
			Type  string         `json:"type"`
			Text  string         `json:"text"`
			Name  string         `json:"name"`
			Input map[string]any `json:"input"`
		} `json:"content"`
	} `json:"message"`
}

var claudeEditTools = map[string]bool{"Edit": true, "Write": true, "MultiEdit": true, "NotebookEdit": true}

// Action reads Claude's stream-json: a tool_use block names the tool and its input, a user event
// carries the tool result (the model is reading it), and thinking blocks arrive with empty text.
func (claudeDriver) Action(line []byte) (Action, bool) {
	var event claudeActionEvent
	if json.Unmarshal(line, &event) != nil {
		return Action{}, false
	}
	if event.Type == "user" {
		return Action{ActionThinking, ""}, true
	}
	if event.Type != "assistant" {
		return Action{}, false
	}
	var out Action
	found := false
	for _, b := range event.Message.Content {
		switch {
		case b.Type == "tool_use":
			return claudeToolAction(b.Name, b.Input), true
		case b.Type == "thinking":
			out, found = Action{ActionThinking, ""}, true
		case b.Type == "text" && strings.TrimSpace(b.Text) != "":
			out, found = Action{ActionWorking, clipLine(b.Text, labelLimit)}, true
		}
	}
	return out, found
}

func claudeToolAction(name string, input map[string]any) Action {
	arg := firstArg(input, "file_path", "notebook_path", "path", "command", "pattern", "url", "query", "skill", "description")
	switch {
	case claudeEditTools[name]:
		return Action{ActionEdit, shortPath(arg)}
	case name == "Bash":
		return Action{ActionCommand, clipLine(arg, labelLimit)}
	case strings.HasPrefix(name, "mcp__"):
		return Action{ActionTool, strings.ReplaceAll(strings.TrimPrefix(name, "mcp__"), "__", ".")}
	}
	if arg != "" && (input["file_path"] != nil || input["path"] != nil) {
		arg = shortPath(arg)
	}
	return Action{ActionTool, clipLine(strings.TrimSpace(name+" "+arg), labelLimit)}
}
