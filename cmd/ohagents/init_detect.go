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
	for _, a := range config.DefaultConfig().Agents {
		if _, err := lookPath(a.Command); err == nil {
			found = append(found, a)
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

// configFromAgents keeps the default settings and swaps in the picked agents; the first claude/codex/agy becomes leader.
func configFromAgents(agents []config.AgentConfig) *config.Config {
	cfg := config.DefaultConfig()
	if len(agents) == 0 {
		return cfg
	}
	for i := range agents {
		role := "worker"
		if i == 0 && agents[i].App != "custom" {
			role = "leader"
		}
		agents[i].Role = role
		agents[i].Env["ROLE"] = role
	}
	cfg.Agents = agents
	if agents[0].Role == "leader" {
		cfg.Orchestrator.AgentID = agents[0].ID
	}
	return cfg
}
