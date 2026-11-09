package provider

import "github.com/racconrad/ohagents/internal/config"

func modelFlag(model string) []string {
	if model == "" || model == "default" {
		return nil
	}
	return []string{"--model", model}
}

// Claude: --continue reopens the latest conversation of the workspace; the role prompt is a system-prompt flag.
func (claudeDriver) Attach(agent config.AgentConfig, model string, resume bool) (string, []string, error) {
	args := append([]string(nil), agent.Args...)
	if resume {
		args = append(args, "--continue")
	}
	args = append(args, modelFlag(model)...)
	args = append(args, effortArgs(agent, model, "claude")...)
	flags, err := profileFlag(agent, "--agent")
	if err != nil {
		return "", nil, err
	}
	args = append(args, flags...)
	if agent.Instructions != "" {
		args = append(args, "--append-system-prompt", agent.Instructions)
	}
	return commandOr(agent, "claude"), args, nil
}

// Codex has no system-prompt flag, so the role prompt is not applied interactively.
func (codexDriver) Attach(agent config.AgentConfig, model string, resume bool) (string, []string, error) {
	var args []string
	if resume {
		args = append(args, "resume", "--last")
	}
	args = append(args, agent.Args...)
	args = append(args, modelFlag(model)...)
	args = append(args, effortArgs(agent, model, "codex")...)
	flags, err := profileFlag(agent, "--profile")
	if err != nil {
		return "", nil, err
	}
	return commandOr(agent, "codex"), append(args, flags...), nil
}

func (agyDriver) Attach(agent config.AgentConfig, model string, resume bool) (string, []string, error) {
	args := append([]string(nil), agent.Args...)
	if resume {
		args = append(args, "--continue")
	}
	args = append(args, modelFlag(model)...)
	args = append(args, effortArgs(agent, model, "agy")...)
	flags, err := profileFlag(agent, "--agent")
	if err != nil {
		return "", nil, err
	}
	return commandOr(agent, "agy"), append(args, flags...), nil
}
