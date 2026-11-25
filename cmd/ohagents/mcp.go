package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

	"github.com/racconrad/ohagents/internal/mcp"
)

func cmdMCP(args []string) {
	if len(args) == 0 {
		cmdMCPServe(nil)
		return
	}
	switch args[0] {
	case "serve":
		cmdMCPServe(args[1:])
	case "config":
		cmdMCPConfig(args[1:])
	case "list":
		cmdMCPList(args[1:])
	default:
		// Keep backwards compatibility for flags like `ohagents mcp --refresh`
		cmdMCPList(args)
	}
}

func cmdMCPServe(args []string) {
	fs := flag.NewFlagSet("mcp serve", flag.ExitOnError)
	confPath := fs.String("config", "", "Path to agents.yaml (optional, uses global if omitted)")
	hubAddr := fs.String("hub", "", "Attach to an existing hub URL instead of auto-starting one")
	_ = fs.Parse(args)

	hubURL := *hubAddr
	stop := func() {}
	if hubURL == "" {
		var err error
		_, hubURL, stop, err = startHub(*confPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ohagents mcp serve: %v\n", err)
			os.Exit(1)
		}
	}
	stop = once(stop)
	defer stop()

	ctx, stopSignals := signal.NotifyContext(context.Background(), endSignals...)
	defer stopSignals()

	srv := mcp.NewServer(hubURL, version)
	if err := srv.Serve(ctx, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "ohagents mcp serve error: %v\n", err)
		os.Exit(1)
	}
}

func cmdMCPConfig(args []string) {
	fs := flag.NewFlagSet("mcp config", flag.ExitOnError)
	confPath := fs.String("config", "", "Optional explicit path to agents.yaml")
	_ = fs.Parse(args)

	bin, err := os.Executable()
	if err != nil || bin == "" {
		bin = "ohagents"
	} else if resolved, rerr := filepath.EvalSymlinks(bin); rerr == nil {
		bin = resolved
	}

	cmdArgs := []string{"mcp", "serve"}
	if *confPath != "" {
		abs, err := filepath.Abs(*confPath)
		if err == nil {
			cmdArgs = append(cmdArgs, "--config", abs)
		} else {
			cmdArgs = append(cmdArgs, "--config", *confPath)
		}
	}

	jsonSnippet, _ := json.MarshalIndent(map[string]any{
		"mcpServers": map[string]any{
			"ohagents": map[string]any{
				"command": bin,
				"args":    cmdArgs,
			},
		},
	}, "", "  ")

	quotedArgs := make([]string, len(cmdArgs))
	for i, a := range cmdArgs {
		quotedArgs[i] = fmt.Sprintf("%q", a)
	}
	fmt.Println("# Claude Code / Antigravity / OpenCode / Cursor (.mcp.json or settings):")
	fmt.Println(string(jsonSnippet))
	fmt.Println()
	fmt.Println("# Codex (~/.codex/config.toml):")
	fmt.Printf("[mcp_servers.ohagents]\ncommand = %q\nargs = [%s]\n", bin, strings.Join(quotedArgs, ", "))
}
