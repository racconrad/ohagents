package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
)

type attachPlan struct {
	path string
	argv []string
	dir  string
	env  []string
}

// cmdAttach replaces this process with the agent's CLI in its workspace, so the terminal is the CLI's own.
func cmdAttach(args []string) {
	id := ""
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		id, args = args[0], args[1:]
	}
	fs := flag.NewFlagSet("attach", flag.ExitOnError)
	confPath := fs.String("config", "", "Path to agents.yaml (optional, uses global if omitted)")
	resume := fs.Bool("continue", false, "Reopen the agent's most recent session")
	model := fs.String("model", "", "Model override")
	hubFlag := fs.String("hub", os.Getenv("KAGENTS_HUB"), "Hub address, to mark the agent as busy while the CLI is open")
	_ = fs.Parse(args)
	if id == "" {
		fmt.Fprintln(os.Stderr, "Usage: kagents attach <agent-id> [--continue] [--model name]")
		os.Exit(1)
	}
	cfg, err := loadConfigOrExit(*confPath)
	if err != nil {
		os.Exit(1)
	}
	plan, err := buildAttach(cfg, id, *model, *resume)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Cannot attach: %v\n", err)
		os.Exit(1)
	}
	os.Exit(runAttached(hubAddress(*hubFlag), id, plan))
}

// runAttached runs the CLI as a child so the hub can be told when it opens, that it is still open, and when it closes.
// If the hub is not running the CLI still opens; only the busy marking is lost.
func runAttached(hubURL, id string, plan attachPlan) int {
	end := openHubSession(hubURL, id)
	defer end()
	cmd := exec.Command(plan.path, plan.argv[1:]...)
	cmd.Dir, cmd.Env = plan.dir, plan.env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	// Ctrl+C reaches the CLI through the terminal; this process must outlive it to release the lease.
	signals := make(chan os.Signal, 4)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(signals)
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "Cannot start %s: %v\n", plan.argv[0], err)
		return 1
	}
	go func() {
		for sig := range signals {
			if sig != os.Interrupt {
				_ = cmd.Process.Signal(sig)
			}
		}
	}()
	if err := cmd.Wait(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode()
		}
		return 1
	}
	return 0
}

func buildAttach(cfg *config.Config, id, model string, resume bool) (attachPlan, error) {
	for _, a := range cfg.Agents {
		if a.ID != id {
			continue
		}
		if !a.IsEnabled() {
			return attachPlan{}, errors.New("agent is disabled")
		}
		if model == "" {
			model = a.Model
		}
		command, args, err := provider.AttachInvocation(a, model, resume)
		if err != nil {
			return attachPlan{}, err
		}
		path, err := exec.LookPath(command)
		if err != nil {
			return attachPlan{}, fmt.Errorf("provider executable %q unavailable: %w", command, err)
		}
		// AGENT_ID is how the hub finds the monitor pane, so an attached terminal must not carry it.
		env := os.Environ()
		for key, value := range a.Env {
			if key != "AGENT_ID" {
				env = append(env, key+"="+value)
			}
		}
		env = append(env, "KAGENTS_ATTACHED="+id)
		return attachPlan{path: path, argv: append([]string{command}, args...), dir: config.WorkspacePath(cfg.Project.Root, a), env: env}, nil
	}
	return attachPlan{}, fmt.Errorf("agent %q not found", id)
}
