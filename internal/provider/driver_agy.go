package provider

import (
	"errors"

	"github.com/racconrad/ohagents/internal/config"
)

type agyDriver struct{}

func (agyDriver) DefaultCommand() string { return "agy" }
func (agyDriver) SupportsPlan() bool     { return true }

func (agyDriver) Invocation(agent config.AgentConfig, prompt, model string, planOnly bool) (string, []string, error) {
	command := agent.Command
	if command == "" || command == "bash" || command == "sh" {
		command = "agy"
	}
	var args []string
	if planOnly {
		if len(agent.Args) > 0 {
			return "", nil, errors.New("planner args are unsupported because they can override read-only restrictions")
		}
		args = []string{"--mode", "plan"}
	} else {
		args = append([]string(nil), agent.Args...)
	}
	if !planOnly {
		flags, err := profileFlag(agent, "--agent")
		if err != nil {
			return "", nil, err
		}
		args = append(args, flags...)
	}
	args = append(args, "--dangerously-skip-permissions")
	args = append(args, "--print="+withInstructions(agent, prompt), "--output-format", "stream-json")
	if model != "" && model != "default" {
		args = append(args, "--model", model)
	}
	args = append(args, effortArgs(agent, model, "agy")...)
	return command, args, nil
}

func (agyDriver) Decode(data []byte) (Result, error) {
	return decodeAgy(data)
}
