package provider

import (
	"errors"
	"strings"

	"github.com/racconrad/ohagents/internal/config"
)

type customDriver struct{}

func (customDriver) DefaultCommand() string { return "" }
func (customDriver) SupportsPlan() bool     { return false }

func (customDriver) Invocation(agent config.AgentConfig, prompt, model string, planOnly bool) (string, []string, error) {
	if planOnly {
		return "", nil, errors.New("custom planner cannot enforce read-only execution")
	}
	command := agent.Command
	if command == "" {
		return "", nil, errors.New("agent requires a command")
	}
	args := append([]string(nil), agent.Args...)
	hasPrompt := false
	for i, arg := range args {
		if strings.Contains(arg, "{prompt}") {
			hasPrompt = true
		}
		args[i] = strings.NewReplacer("{prompt}", prompt, "{model}", model).Replace(arg)
	}
	if !hasPrompt {
		return "", nil, errors.New("custom provider args must contain {prompt}")
	}
	return command, args, nil
}

func (customDriver) Decode(data []byte) (Result, error) {
	return Result{Output: string(data)}, nil
}
