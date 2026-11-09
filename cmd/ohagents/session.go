package main

import (
	"flag"
	"fmt"
	"github.com/racconrad/ohagents/internal/kitty"
	"os"
)

func cmdSession(args []string) {
	fs := flag.NewFlagSet("session", flag.ExitOnError)
	confPath := fs.String("config", "agents.yaml", "Path to agents.yaml")
	outPath := fs.String("out", "", "Output path for session file (stdout if omitted)")
	_ = fs.Parse(args)

	cfg, err := loadConfigOrExit(*confPath)
	if err != nil {
		os.Exit(1)
	}

	session, err := kitty.GenerateSession(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error generating session: %v\n", err)
		os.Exit(1)
	}

	if *outPath != "" {
		if err := os.WriteFile(*outPath, []byte(session), 0600); err != nil {
			fmt.Fprintf(os.Stderr, "Error writing session file: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("Session written to %s\n", *outPath)
	} else {
		fmt.Print(session)
	}
}
