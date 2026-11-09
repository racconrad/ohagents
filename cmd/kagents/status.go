package main

import (
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"
)

func cmdStatus(args []string) {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	addr := fs.String("hub", os.Getenv("KAGENTS_HUB"), "Hub address")
	_ = fs.Parse(args)
	data, err := fetchSnapshot(context.Background(), &http.Client{Timeout: 3 * time.Second}, *addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error querying hub: %v\n", err)
		os.Exit(1)
	}
	fmt.Println("=== Token safeguards ===")
	fmt.Printf("Reported usage: %d tokens | session limit: %d | blocked: %t\n", data.TotalTokens, data.MaxTokens, data.CircuitTripped)
	fmt.Printf("Reserved budget: %d | unverified holds: %d tokens (not reported usage)\n", data.ReservedTokens, data.UnverifiedTokens)
	fmt.Println("\n=== Agents (CLI readiness is not authentication) ===")
	for _, a := range data.Agents {
		fmt.Printf("[%s] %s | provider: %s | model: %s | state: %s | connection: %s\n", terminalText(a.ID), terminalText(a.Title), terminalText(a.App), terminalText(a.Model), terminalText(a.Status), terminalText(a.Connection))
	}
	fmt.Println("\n=== Tasks ===")
	for _, task := range data.Tasks {
		fmt.Printf("%s -> %s | %s | model: %s | %s\n", terminalText(task.From), terminalText(task.To), terminalText(task.Status), terminalText(task.Model), terminalText(task.Task))
	}
}
