package provider

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/racconrad/ohagents/internal/config"
)

// Driver handles CLI-specific arguments, restrictions, and result parsing.
type Driver interface {
	DefaultCommand() string
	Invocation(agent config.AgentConfig, prompt, model string, planOnly bool) (string, []string, error)
	Decode(data []byte) (Result, error)
	SupportsPlan() bool
}

// DirectRunner is implemented by providers that execute in-process rather than launching an external CLI.
type DirectRunner interface {
	RunDirect(ctx context.Context, req Request) (Result, error)
}

// Attacher is implemented by drivers that can open their CLI interactively.
type Attacher interface {
	Attach(agent config.AgentConfig, model string, resume bool) (string, []string, error)
}

// AttachInvocation returns the command that opens the agent's CLI as an interactive session.
func AttachInvocation(agent config.AgentConfig, model string, resume bool) (string, []string, error) {
	driver, err := GetDriver(agent.App)
	if err != nil {
		return "", nil, err
	}
	attacher, ok := driver.(Attacher)
	if !ok {
		return "", nil, fmt.Errorf("provider %q has no interactive mode", agent.App)
	}
	return attacher.Attach(agent, model, resume)
}

func commandOr(agent config.AgentConfig, fallback string) string {
	if agent.Command == "" || agent.Command == "bash" || agent.Command == "sh" {
		return fallback
	}
	return agent.Command
}

var drivers = map[string]Driver{
	"claude":      claudeDriver{},
	"codex":       codexDriver{},
	"agy":         agyDriver{},
	"antigravity": agyDriver{},
	"custom":      customDriver{},
	"openai":      httpDriver{defaultEndpoint: "https://api.openai.com/v1"},
	"ollama":      httpDriver{defaultEndpoint: "http://localhost:11434/v1"},
	"http":        httpDriver{defaultEndpoint: "http://localhost:11434/v1"},
	"acp":         acpDriver{defaultCommand: "opencode"},
	"opencode":    acpDriver{defaultCommand: "opencode"},
}

var profileName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,63}$`)

// profileFlag returns the provider flag pair for the agent profile, or nil when unset.
func profileFlag(agent config.AgentConfig, flag string) ([]string, error) {
	if agent.Profile == "" {
		return nil, nil
	}
	if !profileName.MatchString(agent.Profile) {
		return nil, fmt.Errorf("invalid profile %q for agent %s", agent.Profile, agent.ID)
	}
	return []string{flag, agent.Profile}, nil
}

// withInstructions prefixes the role prompt for CLIs without a system-prompt flag.
func withInstructions(agent config.AgentConfig, prompt string) string {
	if agent.Instructions == "" {
		return prompt
	}
	return "Role instructions:\n" + agent.Instructions + "\n\nTask:\n" + prompt
}

// GetDriver returns the driver for the given application name.
func GetDriver(app string) (Driver, error) {
	name := strings.ToLower(strings.TrimSpace(app))
	if d, ok := drivers[name]; ok {
		return d, nil
	}
	return nil, fmt.Errorf("unsupported provider %q; configure app custom with explicit args", app)
}

// RegisterDriver allows adding or overriding a provider driver dynamically.
func RegisterDriver(name string, d Driver) {
	drivers[strings.ToLower(strings.TrimSpace(name))] = d
}
