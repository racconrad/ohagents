package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"os/exec"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/safefile"
)

func cmdInit(args []string) {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	outPath := fs.String("out", "agents.yaml", "Path to output configuration file")
	isGlobal := fs.Bool("global", false, "Initialize user-wide global configuration in ~/.config/ohagents/agents.yaml")
	yes := fs.Bool("yes", false, "Include every detected agent CLI without prompting")
	providersFlag := fs.String("providers", "", "Comma-separated providers to enable ("+providerIDList()+"); the rest are written disabled. Default: detected")
	force := fs.Bool("force", false, "Overwrite an existing file, keeping a timestamped backup")
	template := fs.String("template", "", "Copy this agents.yaml instead of generating one")
	dryRun := fs.Bool("dry-run", false, "Print the files that would change without writing them")
	_ = fs.Parse(args)
	safefile.SetDryRun(*dryRun)

	dest := *outPath
	if *isGlobal {
		dest = config.GlobalConfigPath()
		if dest == "" {
			fmt.Fprintf(os.Stderr, "Error: could not determine user home directory for global config\n")
			os.Exit(1)
		}
	}
	if _, err := os.Stat(dest); err == nil && !*force {
		fmt.Fprintf(os.Stderr, "Error: file %s already exists (use --force or 'ohagents providers')\n", dest)
		os.Exit(1)
	}

	selected, err := parseProviderIDs(*providersFlag)
	exitOn(err)
	if *template != "" {
		data, err := os.ReadFile(*template)
		exitOn(err)
		exitOn(safefile.Write(dest, data, 0o600))
		if len(selected) > 0 {
			in := setOf(selected)
			notes, err := config.UpdateProviders(dest, func(app string, _ bool) bool { return in[app] }, selected)
			printNotes(notes)
			exitOn(err)
		}
	} else {
		cfg, err := initConfig(selected, *yes)
		exitOn(err)
		exitOn(cfg.Save(dest))
	}
	printFileChanges()
	if *dryRun {
		return
	}

	if *isGlobal {
		fmt.Printf("Created global agent mesh configuration in %s\n", dest)
		fmt.Println("Projects will now automatically inherit these agents unless overridden in local agents.yaml.")
	} else {
		fmt.Printf("Created agent mesh configuration in %s\n", dest)
		fmt.Println("Review agents.yaml and run 'ohagents launch' or 'ohagents mcp serve' to start.")
	}
}

// initConfig enables the explicit providers, or the detected ones the user confirms.
func initConfig(selected []string, assumeYes bool) (*config.Config, error) {
	found := detectCLIs(exec.LookPath, firstOllamaModel)
	enabled := setOf(selected)
	var extras []config.AgentConfig
	if len(selected) == 0 {
		if len(found) == 0 {
			fmt.Println("No agent CLI detected on PATH; writing the default configuration.")
			return config.DefaultConfig(), nil
		}
		for _, a := range confirmAgents(bufio.NewReader(os.Stdin), os.Stdout, found, assumeYes) {
			if a.App == "custom" {
				extras = append(extras, a)
			}
			enabled[a.App] = true
		}
		if len(enabled) == 0 {
			fmt.Println("No agent selected; writing the default configuration.")
			return config.DefaultConfig(), nil
		}
	}
	for _, id := range selected {
		if _, ok := config.ProviderTemplate(id); !ok {
			fmt.Printf("note: provider %s has no default agent; add one to agents.yaml\n", id)
		}
	}
	return configFromProviders(enabled, extras)
}

func loadConfigOrExit(path string) (*config.Config, error) {
	cfg, err := config.Load(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error loading %s: %v\n", path, err)
		return nil, err
	}
	return cfg, nil
}
