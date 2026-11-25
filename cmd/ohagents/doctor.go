package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
)

func cmdDoctor(args []string) {
	fs := flag.NewFlagSet("doctor", flag.ExitOnError)
	confPath := fs.String("config", "agents.yaml", "Path to agents.yaml")
	_ = fs.Parse(args)
	cfg, err := loadConfigOrExit(*confPath)
	if err != nil {
		os.Exit(1)
	}
	if err := diagnose(cfg, os.Stdout, provider.Check); err != nil {
		os.Exit(1)
	}
}

func diagnose(cfg *config.Config, out io.Writer, check func(config.AgentConfig) error) error {
	fmt.Fprintln(out, "Executable/protocol readiness only; authentication is not checked.")
	fmt.Fprintln(out, "No provider prompts are sent and no model usage is requested.")
	model := cfg.Orchestrator.Model
	if model == "" {
		for _, a := range cfg.Agents {
			if a.ID == cfg.Orchestrator.AgentID {
				model = a.Model
			}
		}
	}
	if model == "" {
		model = "default"
	}
	fmt.Fprintf(out, "Orchestrator: %s | model: %s | enabled: %t | parallel: %d | steps: %d\n", cfg.Orchestrator.AgentID, model, cfg.Orchestrator.Enabled, cfg.Orchestrator.MaxParallel, cfg.Orchestrator.MaxSteps)
	var failures []error
	for _, a := range cfg.Agents {
		if !a.IsEnabled() {
			fmt.Fprintf(out, "[disabled] %s\n", a.ID)
			continue
		}
		if err := check(a); err != nil {
			fmt.Fprintf(out, "[unavailable] %s: %s\n", a.ID, terminalText(err.Error()))
			failures = append(failures, err)
			continue
		}
		fmt.Fprintf(out, "[ready] %s | provider: %s | model: %s\n", a.ID, a.App, a.Model)
	}
	if len(cfg.Rules.Tools) > 0 {
		fmt.Fprintln(out, "\nConfigured Tool Rules:")
		for _, tool := range cfg.Rules.Tools {
			status := "ready"
			if tool.Command != "" {
				if _, err := exec.LookPath(tool.Command); err != nil {
					status = "missing"
					if tool.Required {
						failures = append(failures, fmt.Errorf("required tool %s missing: %s", tool.Name, err))
					}
				}
			}
			desc := tool.Description
			if desc == "" {
				desc = tool.Rule
			}
			fmt.Fprintf(out, "[%s] %s - %s\n", status, tool.Name, desc)
		}
	}
	return errors.Join(failures...)
}
