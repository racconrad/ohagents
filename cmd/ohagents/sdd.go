package main

import (
	"flag"
	"fmt"
	"github.com/racconrad/ohagents/internal/sdd"
	"os"
)

func cmdSDD(args []string) {
	if len(args) < 1 {
		fmt.Println("Usage: kagents sdd template [--feature <name>] [--out <file>]")
		return
	}

	sub := args[0]
	switch sub {
	case "template":
		fs := flag.NewFlagSet("sdd template", flag.ExitOnError)
		feature := fs.String("feature", "Feature", "Feature or module name")
		out := fs.String("out", "", "Output file (stdout if omitted)")
		_ = fs.Parse(args[1:])

		tmpl := sdd.GenerateTasksTemplate(*feature)
		if *out != "" {
			if err := os.WriteFile(*out, []byte(tmpl), 0600); err != nil {
				fmt.Fprintf(os.Stderr, "Error writing file: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("SDD template written to %s\n", *out)
		} else {
			fmt.Print(tmpl)
		}
	default:
		fmt.Printf("Unknown sdd subcommand: %s\n", sub)
	}
}
