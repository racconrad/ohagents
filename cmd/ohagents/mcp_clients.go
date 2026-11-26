package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/racconrad/ohagents/internal/mcp"
)

func cmdMCPClients(args []string) {
	fs := flag.NewFlagSet("mcp clients", flag.ExitOnError)
	plain := fs.Bool("plain", false, "Tab-separated output for scripts: id, cli, state, config path")
	_ = fs.Parse(args)
	home, err := os.UserHomeDir()
	exitOn(err)
	if !*plain {
		fmt.Printf("%-12s %-9s %-13s %s\n", "CLIENT", "DETECTED", "STATE", "CONFIG")
	}
	for _, st := range mcp.DetectClients(home, nil) {
		det := map[bool]string{true: "detected", false: "missing"}[st.Detected]
		state := map[bool]string{true: "registered", false: "unregistered"}[st.Registered]
		if *plain {
			fmt.Printf("%s\t%s\t%s\t%s\n", st.ID, det, state, st.ConfigPath)
		} else {
			fmt.Printf("%-12s %-9s %-13s %s\n", st.ID, det, state, st.ConfigPath)
		}
	}
}

func clientIDList() string {
	targets := mcp.DefaultTargets("")
	ids := make([]string, len(targets))
	for i, t := range targets {
		ids[i] = t.ID
	}
	return strings.Join(ids, ",")
}

func selfPath() string {
	bin, err := os.Executable()
	if err != nil || bin == "" {
		return "ohagents"
	}
	if resolved, rerr := filepath.EvalSymlinks(bin); rerr == nil {
		return resolved
	}
	return bin
}
