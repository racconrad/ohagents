package main

import (
	"fmt"
	"os"
)

var version = "0.4.0"

func main() {
	if len(os.Args) < 2 {
		runUnifiedApp("", false)
		return
	}

	subcommand := os.Args[1]

	switch subcommand {
	case "help", "--help", "-h":
		printUsage()
	case "init":
		cmdInit(os.Args[2:])
	case "--standalone":
		cmdLaunch(os.Args[1:])
	case "launch":
		cmdLaunch(os.Args[2:])
	case "session":
		cmdSession(os.Args[2:])
	case "delegate":
		cmdDelegate(os.Args[2:])
	case "ui":
		cmdUI(os.Args[2:])
	case "tasks":
		cmdTasks(os.Args[2:])
	case "sdd":
		cmdSDD(os.Args[2:])
	case "hub":
		cmdHub(os.Args[2:])
	case "doctor":
		cmdDoctor(os.Args[2:])
	case "panels":
		cmdPanels(os.Args[2:])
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
	case "mcp":
		cmdMCP(os.Args[2:])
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
	fmt.Println(`ohagents — Multi-Agent Orchestrator

Usage:
  ohagents [flags]              Start background hub and open unified TUI dashboard
  ohagents <command> [flags]

Primary Commands:
  launch      Start background hub and open TUI dashboard (--standalone supported)
  ui          Connect TUI dashboard directly to an existing hub (--hub <url>)
  attach      Open an agent's native CLI session in its workspace
  doctor      Check configured CLI readiness without sending prompts
  status      Show connected agents, models, and token safeguard status
  models      List models and efforts per provider
  skills      List available skills and plugins across providers
  mcp         List discovered MCP servers and tools
  leader      Show or switch the active orchestrator agent
  delegate    Dispatch a task from Team Leader to a worker agent
  tasks       Inspect or dispatch tasks from Obsidian / markdown files
  sdd         Generate a formal SDD (Spec-Driven Development) template
  panic       Trigger panic stop to halt all tasks and clear queue
  clear       Reset conversation context and session history
  init        Generate an agents.yaml configuration (--global for ~/.config/ohagents/)
  hub         Run the background IPC / HTTP delegation hub standalone
  version     Display version`)
}
