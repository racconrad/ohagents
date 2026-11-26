package main

import (
	"fmt"
	"os"
)

var version = "0.5.0"

func main() {
	if len(os.Args) < 2 {
		runUnifiedApp("")
		return
	}

	subcommand := os.Args[1]

	switch subcommand {
	case "help", "--help", "-h":
		printUsage()
	case "init":
		cmdInit(os.Args[2:])
	case "providers":
		cmdProviders(os.Args[2:])
	case "launch":
		cmdLaunch(os.Args[2:])
	case "serve":
		cmdMCPServe(os.Args[2:])
	case "mcp":
		cmdMCP(os.Args[2:])
	case "delegate":
		cmdDelegate(os.Args[2:])
	case "ui":
		cmdUI(os.Args[2:])
	case "hub":
		cmdHub(os.Args[2:])
	case "doctor":
		cmdDoctor(os.Args[2:])
	case "models":
		cmdModels(os.Args[2:])
	case "attach":
		cmdAttach(os.Args[2:])
	case "watch":
		cmdWatch(os.Args[2:])
	case "status":
		cmdStatus(os.Args[2:])
	case "panic":
		cmdPanic(os.Args[2:])
	case "clear", "reset":
		cmdClear(os.Args[2:])
	case "skills":
		cmdSkills(os.Args[2:])
	case "quota":
		cmdQuota(os.Args[2:])
	case "leader":
		cmdLeader(os.Args[2:])
	case "version", "--version", "-v":
		fmt.Printf("ohagents version %s\n", version)
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", subcommand)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println(`ohagents — Versatile MCP & TUI Multi-Agent Orchestrator

Usage:
  ohagents                      Start local hub and open unified TUI dashboard
  ohagents <command> [flags]

Primary Commands:
  serve       Start the MCP stdio server (auto-starts/attaches to local hub)
  mcp         MCP server & setup: serve | install | uninstall | clients | config | list
  providers   List or select agent providers: list | enable | disable | set <ids>
  launch      Start local hub and open TUI dashboard
  ui          Connect TUI dashboard to a running hub (--hub <url>)
  init        Generate agents.yaml (--global, --providers <ids>, --force, --dry-run)
  doctor      Verify binary, hub port, MCP server, AI clients, providers, and rules (--json)
  status      Show connected agents, models, and token usage
  delegate    Dispatch a task directly to an agent from the CLI
  models      List models and efforts per provider
  skills      List discovered skills across providers
  leader      Show or switch the active orchestrator agent
  quota       Approve quota-held tasks with token from interactive terminal: approve | status
  attach      Open an agent's native CLI in its workspace
  watch       Follow a single agent's activity stream
  panic       Halt all running tasks and clear the queue
  clear       Reset conversation context and session history
  hub         Run the local HTTP delegation hub standalone
  version     Display version`)
}
