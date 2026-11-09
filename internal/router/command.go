package router

import (
	"github.com/racconrad/ohagents/internal/config"
	"strings"
)

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'" }

func FormatCommand(agent *config.AgentConfig, task, model string) string {
	command := agent.Command
	if command == "" {
		command = agent.App
	}
	if agent.CommandTemplate != "" {
		res := strings.ReplaceAll(agent.CommandTemplate, "{{.Cmd}}", shellQuote(command))
		res = strings.ReplaceAll(res, "{{.Prompt}}", shellQuote(task))
		return strings.ReplaceAll(res, "{{.Model}}", shellQuote(model))
	}
	var args []string
	switch strings.ToLower(agent.App) {
	case "codex":
		args = []string{"exec", task}
	case "claude":
		args = []string{"-p", task}
	case "agy":
		args = []string{"-p", task}
	case "opencode":
		args = []string{"run", task}
	case "pi":
		args = []string{"-p", task}
	default:
		for _, arg := range agent.Args {
			arg = strings.ReplaceAll(arg, "{prompt}", task)
			args = append(args, strings.ReplaceAll(arg, "{model}", model))
		}
	}
	if model != "" && model != "default" && agent.App != "custom" && len(agent.Args) == 0 {
		args = append(args, "--model", model)
	}
	quoted := []string{shellQuote(command)}
	for _, arg := range args {
		quoted = append(quoted, shellQuote(arg))
	}
	return strings.Join(quoted, " ")
}
