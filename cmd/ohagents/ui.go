package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/racconrad/ohagents/internal/kitty"
	"github.com/racconrad/ohagents/internal/ui"
	"os"
	"time"
)

func cmdUI(args []string) {
	fs := flag.NewFlagSet("ui", flag.ExitOnError)
	hubAddr := fs.String("hub", os.Getenv("KAGENTS_HUB"), "Hub address")
	_ = fs.Parse(args)

	addr := *hubAddr
	if addr == "" {
		addr = "http://127.0.0.1:9099"
	}

	err := ui.RunDashboard(addr)
	// In panel mode the dashboard is the session: leaving it closes the agent panels too.
	if socket := os.Getenv("KAGENTS_CLOSE_KITTY"); socket != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = kitty.NewRemoteClient(socket).CloseAll(ctx)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "Dashboard error: %v\n", err)
		os.Exit(1)
	}
}
