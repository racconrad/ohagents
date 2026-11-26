package main

import (
	"bufio"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/racconrad/ohagents/internal/config"
)

// detectCLIs lists default agent entries whose CLI is on PATH, in leader-preference order.
// lookPath and ollamaModel are injected so tests need no real binaries.
func detectCLIs(lookPath func(string) (string, error), ollamaModel func() string) []config.AgentConfig {
	var found []config.AgentConfig
	for _, p := range config.Providers {
		if a, ok := config.ProviderTemplate(p.ID); ok {
			if _, err := lookPath(a.Command); err == nil {
				found = append(found, a)
			}
		}
	}
	if _, err := lookPath("ollama"); err == nil {
		// custom driver needs an explicit model; skip ollama when none is pulled
		if m := ollamaModel(); m != "" {
			found = append(found, config.AgentConfig{
				ID: "ollama", Title: "Worker: Ollama", Role: "worker", App: "custom",
				Command: "ollama", Args: []string{"run", "{model}", "{prompt}"}, Model: m,
				Cwd: ".", Env: map[string]string{"ROLE": "worker", "AGENT_ID": "ollama"},
			})
		}
	}
	return found
}

func firstOllamaModel() string {
	out, err := exec.Command("ollama", "list").Output()
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) < 2 {
		return ""
	}
	return strings.Fields(lines[1])[0]
}

// confirmAgents asks once per detected agent; an empty answer means yes.
func confirmAgents(in *bufio.Reader, out io.Writer, found []config.AgentConfig, assumeYes bool) []config.AgentConfig {
	var picked []config.AgentConfig
	for _, a := range found {
		if !assumeYes {
			fmt.Fprintf(out, "Detected %s. Include it? [Y/n] ", a.Command)
			ans, _ := in.ReadString('\n')
			if s := strings.ToLower(strings.TrimSpace(ans)); s == "n" || s == "no" {
				continue
			}
		}
		picked = append(picked, a)
	}
	return picked
}

// detectedProviders reports which providers have their CLI on PATH.
func detectedProviders(lookPath func(string) (string, error)) map[string]bool {
	found := map[string]bool{}
	for _, p := range config.Providers {
		if p.Binary != "" {
			_, err := lookPath(p.Binary)
			found[p.ID] = err == nil
		}
	}
	return found
}

// configFromProviders writes one default agent per provider, disabled unless its app is in
// enabled, plus extras (custom agents such as ollama). The first enabled provider agent leads.
func configFromProviders(enabled map[string]bool, extras []config.AgentConfig) (*config.Config, error) {
	cfg := config.DefaultConfig()
	var agents []config.AgentConfig
	for _, p := range config.Providers {
		if a, ok := config.ProviderTemplate(p.ID); ok {
			if !enabled[p.ID] {
				off := false
				a.Enabled = &off
			}
			agents = append(agents, a)
		}
	}
	agents = append(agents, extras...)
	leader := -1
	for i := range agents {
		if agents[i].IsEnabled() && (leader < 0 || agents[leader].App == "custom" && agents[i].App != "custom") {
			leader = i
		}
	}
	if leader < 0 {
		return nil, fmt.Errorf("no agent available for the selected providers")
	}
	for i := range agents {
		role := "worker"
		if i == leader {
			role = "leader"
		}
		agents[i].Role = role
		agents[i].Env["ROLE"] = role
	}
	cfg.Agents = agents
	cfg.Orchestrator.AgentID = agents[leader].ID
	return cfg, nil
}
