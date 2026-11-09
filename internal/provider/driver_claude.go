package provider

import (
	"errors"

	"github.com/racconrad/ohagents/internal/config"
)

type claudeDriver struct{}

func (claudeDriver) DefaultCommand() string { return "claude" }
func (claudeDriver) SupportsPlan() bool     { return true }

func (claudeDriver) Invocation(agent config.AgentConfig, prompt, model string, planOnly bool) (string, []string, error) {
	command := agent.Command
	if command == "" || command == "bash" || command == "sh" {
		command = "claude"
	}
	var args []string
	if planOnly {
		if len(agent.Args) > 0 {
			return "", nil, errors.New("planner args are unsupported because they can override read-only restrictions")
		}
		args = []string{"--permission-mode", "plan", "--tools", "", "--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`}
	} else {
		args = append([]string(nil), agent.Args...)
		hasPerm := false
		for _, a := range args {
			if a == "--permission-mode" || a == "--dangerously-skip-permissions" {
				hasPerm = true
				break
			}
		}
		if !hasPerm {
			args = append(args, "--permission-mode", "acceptEdits")
		}
	}
	if !planOnly { // a profile may widen tools, which a read-only planner must not get
		flags, err := profileFlag(agent, "--agent")
		if err != nil {
			return "", nil, err
		}
		args = append(args, flags...)
	}
	if agent.Instructions != "" {
		args = append(args, "--append-system-prompt", agent.Instructions)
	}
	if Lean(agent) {
		args = append(args, "--disable-slash-commands")
		if !planOnly { // the planner already runs with no MCP servers
			args = append(args, "--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`)
		}
	}
	args = append(args, "--print", "--output-format", "stream-json", "--verbose")
	if model != "" && model != "default" {
		args = append(args, "--model", model)
	}
	args = append(args, effortArgs(agent, model, "claude")...)
	args = append(args, "--", prompt)
	return command, args, nil
}

func (claudeDriver) Decode(data []byte) (Result, error) {
	return decodeClaude(data)
}
