package provider

import (
	"errors"

	"github.com/racconrad/ohagents/internal/config"
)

type codexDriver struct{}

func (codexDriver) DefaultCommand() string { return "codex" }
func (codexDriver) SupportsPlan() bool     { return true }

func (codexDriver) Invocation(agent config.AgentConfig, prompt, model string, planOnly bool) (string, []string, error) {
	command := agent.Command
	if command == "" || command == "bash" || command == "sh" {
		command = "codex"
	}
	var args []string
	if planOnly {
		if len(agent.Args) > 0 {
			return "", nil, errors.New("planner args are unsupported because they can override read-only restrictions")
		}
		args = []string{"exec", "--skip-git-repo-check", "--json", "--color", "never", "--sandbox", "read-only"}
	} else {
		args = []string{"exec", "--skip-git-repo-check", "--json", "--color", "never"}
		hasSandbox := false
		for _, a := range agent.Args {
			if a == "--sandbox" || a == "--dangerously-bypass-approvals-and-sandbox" {
				hasSandbox = true
				break
			}
		}
		if !hasSandbox {
			args = append(args, "--sandbox", "workspace-write")
		}
		args = append(args, agent.Args...)
	}
	if !planOnly {
		flags, err := profileFlag(agent, "--profile")
		if err != nil {
			return "", nil, err
		}
		args = append(args, flags...)
	}
	if model != "" && model != "default" {
		args = append(args, "--model", model)
	}
	args = append(args, effortArgs(agent, model, "codex")...)
	args = append(args, "--", withInstructions(agent, prompt))
	return command, args, nil
}

func (codexDriver) Decode(data []byte) (Result, error) {
	return decodeCodex(data)
}
