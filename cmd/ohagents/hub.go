package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/racconrad/ohagents/internal/hub"
)

func cmdHub(args []string) {
	fs := flag.NewFlagSet("hub", flag.ExitOnError)
	confPath := fs.String("config", "agents.yaml", "Path to agents.yaml")
	_ = fs.Parse(args)

	cfg, err := loadConfigOrExit(*confPath)
	if err != nil {
		os.Exit(1)
	}

	server := hub.NewServer(cfg)
	fmt.Printf("Starting ohagents Hub on %s (Ctrl+C to stop)...\n", cfg.Hub.Listen)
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
