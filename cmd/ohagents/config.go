package main

import (
	"bufio"
	"flag"
	"fmt"
	"github.com/racconrad/ohagents/internal/config"
	"os"
	"os/exec"
	"path/filepath"
)

func cmdInit(args []string) {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	outPath := fs.String("out", "agents.yaml", "Path to output configuration file")
	isGlobal := fs.Bool("global", false, "Initialize user-wide global configuration in ~/.config/ohagents/agents.yaml")
	yes := fs.Bool("yes", false, "Include every detected agent CLI without prompting")
	_ = fs.Parse(args)

	dest := *outPath
	if *isGlobal {
		dest = config.GlobalConfigPath()
		if dest == "" {
			fmt.Fprintf(os.Stderr, "Error: could not determine user home directory for global config\n")
			os.Exit(1)
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
			fmt.Fprintf(os.Stderr, "Error creating global config directory: %v\n", err)
			os.Exit(1)
		}
	}

	if _, err := os.Stat(dest); err == nil {
		fmt.Fprintf(os.Stderr, "Error: file %s already exists\n", dest)
		os.Exit(1)
	}

	found := detectCLIs(exec.LookPath, firstOllamaModel)
	if len(found) == 0 {
		fmt.Println("No agent CLI detected on PATH; writing the default configuration.")
	}
	cfg := configFromAgents(confirmAgents(bufio.NewReader(os.Stdin), os.Stdout, found, *yes))
	if err := cfg.Save(dest); err != nil {
		fmt.Fprintf(os.Stderr, "Error saving config: %v\n", err)
		os.Exit(1)
	}

	if *isGlobal {
		fmt.Printf("Created global agent mesh configuration in %s\n", dest)
		fmt.Println("Projects will now automatically inherit these agents unless overridden in local agents.yaml.")
	} else {
		fmt.Printf("Created default agent mesh configuration in %s\n", dest)
		fmt.Println("Review agents.yaml and run 'ohagents launch' or 'ohagents mcp serve' to start.")
	}
}

func loadConfigOrExit(path string) (*config.Config, error) {
	cfg, err := config.Load(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading %s: %v\n", path, err)
		return nil, err
	}
	return cfg, nil
}
