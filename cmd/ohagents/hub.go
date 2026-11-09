package main

import (
	"context"
	"flag"
	"fmt"
	"github.com/racconrad/ohagents/internal/hub"
	"os"
	"os/signal"
	"time"
)

func cmdHub(args []string) {
	fs := flag.NewFlagSet("hub", flag.ExitOnError)
	confPath := fs.String("config", "agents.yaml", "Path to agents.yaml")
	standalone := fs.Bool("standalone", false, "Disable terminal pane control")
	_ = fs.Parse(args)

	cfg, err := loadConfigOrExit(*confPath)
	if err != nil {
		os.Exit(1)
	}

	if *standalone {
		cfg.Kitty.Socket = ""
	}
	server := hub.NewServer(cfg)
	fmt.Printf("Starting Delegation Hub on %s (Ctrl+C to stop)...\n", cfg.Hub.Listen)
	ctx, stopSignals := signal.NotifyContext(context.Background(), endSignals...)
	defer stopSignals()
	failed := make(chan error, 1)
	go func() { failed <- server.Start() }()
	select {
	case err := <-failed:
		fmt.Fprintf(os.Stderr, "Hub server error: %v\n", err)
		os.Exit(1)
	case <-ctx.Done():
		grace, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(grace); err != nil {
			fmt.Fprintf(os.Stderr, "Hub shutdown: %v\n", err)
		}
	}
}
