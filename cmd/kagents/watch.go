package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func cmdWatch(args []string) {
	fs := flag.NewFlagSet("watch", flag.ExitOnError)
	agent := fs.String("agent", "", "Agent ID to monitor")
	addr := fs.String("hub", os.Getenv("KAGENTS_HUB"), "Hub address")
	confPath := fs.String("config", "", "agents.yaml used when opening the original CLI")
	logOnly := fs.Bool("log", false, "Stream raw output instead of the status panel")
	_ = fs.Parse(args)
	panelMode = !*logOnly
	if *agent == "" {
		fmt.Fprintln(os.Stderr, "Error: --agent is required")
		os.Exit(1)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	client := &http.Client{Timeout: 2 * time.Second}
	for {
		keys, restore := startAttachKey(ctx)
		wantCLI := watchUntil(ctx, os.Stdout, client, hubAddress(*addr), *agent, time.Second, keys)
		restore()
		if !wantCLI || ctx.Err() != nil {
			return
		}
		openOriginalCLI(*agent, *confPath, hubAddress(*addr))
	}
}

func watchAgent(ctx context.Context, out io.Writer, client *http.Client, addr, agent string, interval time.Duration) {
	watchUntil(ctx, out, client, addr, agent, interval, nil)
}

// watchUntil follows the agent until ctx ends or a value arrives on attach, which reports true.
func watchUntil(ctx context.Context, out io.Writer, client *http.Client, addr, agent string, interval time.Duration, attach <-chan struct{}) bool {
	fmt.Fprintf(out, "Connecting to hub %s for [%s]...\n", terminalText(addr), terminalText(agent))
	state := watchState{agentID: agent}
	styled := &styleWriter{w: out, rich: isTerminal(out)}
	lastError := ""
	connected := false
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		snapshot, err := fetchSnapshot(ctx, client, addr)
		if err == nil && styled.rich && panelMode {
			paintPanel(out, renderPanel(snapshot, agent, terminalWidth(), time.Now()))
		} else if err == nil {
			styled.app = appOf(snapshot, agent)
			styled.width = terminalWidth()
			err = state.render(styled, snapshot)
			styled.Flush()
		}
		if ctx.Err() != nil {
			return false
		}
		if err != nil {
			text := terminalText(err.Error())
			if text != lastError {
				fmt.Fprintf(out, "Disconnected: %s; retrying...\n", text)
				lastError = text
			}
			connected = false
		} else if !connected {
			if !(styled.rich && panelMode) {
				fmt.Fprintln(out, "Hub connected. Monitoring task changes; CLI readiness does not prove authentication.")
			}
			connected = true
			lastError = ""
		}
		select {
		case <-ctx.Done():
			return false
		case <-attach:
			return true
		case <-ticker.C:
		}
	}
}

func appOf(snapshot statusSnapshot, agent string) string {
	for _, a := range snapshot.Agents {
		if a.ID == agent {
			return a.App
		}
	}
	return ""
}
