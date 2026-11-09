package main

import (
	"flag"
	"fmt"
	"github.com/racconrad/ohagents/internal/obsidian"
	"os"
)

func cmdTasks(args []string) {
	if len(args) < 1 {
		fmt.Println("Usage: kagents tasks <list|dispatch> [flags]")
		return
	}

	sub := args[0]
	switch sub {
	case "list":
		fs := flag.NewFlagSet("tasks list", flag.ExitOnError)
		file := fs.String("file", "Tasks.md", "Path to markdown tasks file")
		_ = fs.Parse(args[1:])

		tasks, err := obsidian.ParseTasks(*file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading tasks: %v\n", err)
			os.Exit(1)
		}

		fmt.Printf("=== Tasks in %s ===\n", *file)
		for _, t := range tasks {
			box := "[ ]"
			if t.Completed {
				box = "[x]"
			}
			fmt.Printf("  %s %-10s : %s\n", box, t.ID, t.Title)
		}

	case "dispatch":
		fs := flag.NewFlagSet("tasks dispatch", flag.ExitOnError)
		file := fs.String("file", "Tasks.md", "Path to markdown tasks file")
		taskID := fs.String("id", "", "Task ID to dispatch")
		target := fs.String("to", "", "Target agent (e.g. codex, claude, agy)")
		_ = fs.Parse(args[1:])

		if *taskID == "" {
			fmt.Fprintln(os.Stderr, "Error: --id <task_id> is required")
			os.Exit(1)
		}

		tasks, err := obsidian.ParseTasks(*file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}

		var selected *obsidian.TaskItem
		for _, t := range tasks {
			if t.ID == *taskID {
				selected = &t
				break
			}
		}

		if selected == nil {
			fmt.Fprintf(os.Stderr, "Task ID %q not found in %s\n", *taskID, *file)
			os.Exit(1)
		}

		// Delegate with full SDD bounded package
		cmdDelegate([]string{"--to", *target, "--task", selected.FullPrompt()})
	}
}
