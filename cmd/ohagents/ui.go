package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/racconrad/ohagents/internal/ui"
)

func cmdUI(args []string) {
	fs := flag.NewFlagSet("ui", flag.ExitOnError)
	defaultHub := os.Getenv("OHAGENTS_HUB")
	if defaultHub == "" {
		defaultHub = os.Getenv("KAGENTS_HUB")
	}
	hubAddr := fs.String("hub", defaultHub, "Hub address")
	_ = fs.Parse(args)

	addr := *hubAddr
	if addr == "" {
		addr = "http://127.0.0.1:9099"
	}

	if err := ui.RunDashboard(addr); err != nil {
		fmt.Fprintf(os.Stderr, "Dashboard error: %v\n", err)
		os.Exit(1)
	}
}
