package provider

import (
	"encoding/json"
	"strings"
)

type agyActionEvent struct {
	Event string `json:"event"`
	Step  struct {
		State    string `json:"state"`
		Type     string `json:"step_type"`
		Tool     string `json:"tool_name"`
		Delta    string `json:"text_delta"`
		ToolInfo struct {
			Parameters map[string]any `json:"parameters"`
		} `json:"tool_info"`
	} `json:"step_update"`
}

// Action reads agy's stream-json. run_command and read_file were captured from a real run; other tool
// names and their parameter keys are matched loosely. agy exposes no thinking step, so thinking is
// inferred from the gaps: after the prompt is accepted and after each tool finishes.
func (agyDriver) Action(line []byte) (Action, bool) {
	var event agyActionEvent
	if json.Unmarshal(line, &event) != nil || event.Event != "step_update" {
		return Action{}, false
	}
	step := event.Step
	switch {
	case step.Type == "user_input" && step.State == "DONE", step.Type == "tool" && step.State == "DONE":
		return Action{ActionThinking, ""}, true
	case step.Type == "tool" && step.State == "ACTIVE":
		return agyToolAction(step.Tool, step.ToolInfo.Parameters), true
	case step.Type == "agent_response" && step.Delta != "":
		return Action{ActionWorking, "writing the answer"}, true
	}
	return Action{}, false
}

func agyToolAction(tool string, params map[string]any) Action {
	if command := firstArg(params, "CommandLine"); command != "" {
		return Action{ActionCommand, clipLine(command, labelLimit)}
	}
	arg := firstArg(params, "Url", "Query", "Pattern")
	if path := firstArg(params, "Path", "AbsolutePath", "TargetFile", "SearchPath"); path != "" {
		arg = shortPath(path)
	}
	name := strings.ToLower(tool)
	if strings.Contains(name, "write") || strings.Contains(name, "edit") || strings.Contains(name, "replace") {
		return Action{ActionEdit, arg}
	}
	return Action{ActionTool, clipLine(strings.TrimSpace(tool+" "+arg), labelLimit)}
}
