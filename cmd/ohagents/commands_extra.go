package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/racconrad/ohagents/internal/hub"
)

func hubClient(hubAddr string) (*http.Client, string) {
	if hubAddr == "" {
		hubAddr = os.Getenv("OHAGENTS_HUB")
	}
	if hubAddr == "" {
		hubAddr = os.Getenv("KAGENTS_HUB")
	}
	if hubAddr == "" {
		hubAddr = "http://127.0.0.1:9099"
	}
	if !strings.HasPrefix(hubAddr, "http://") && !strings.HasPrefix(hubAddr, "https://") {
		hubAddr = "http://" + hubAddr
	}
	return &http.Client{Timeout: 5 * time.Second}, strings.TrimRight(hubAddr, "/")
}

func cmdPanic(args []string) {
	fs := flag.NewFlagSet("panic", flag.ExitOnError)
	hubAddr := fs.String("hub", "", "Hub address (defaults to $KAGENTS_HUB or http://127.0.0.1:9099)")
	_ = fs.Parse(args)

	client, addr := hubClient(*hubAddr)
	resp, err := client.Post(addr+"/panic", "application/json", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error contacting hub at %s: %v\n", addr, err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "Hub error (%d): %s\n", resp.StatusCode, string(body))
		os.Exit(1)
	}
	fmt.Println("Panic stop executed. Active tasks halted and queue cleared.")
}

func cmdClear(args []string) {
	fs := flag.NewFlagSet("clear", flag.ExitOnError)
	hubAddr := fs.String("hub", "", "Hub address (defaults to $KAGENTS_HUB or http://127.0.0.1:9099)")
	_ = fs.Parse(args)

	client, addr := hubClient(*hubAddr)
	resp, err := client.Post(addr+"/session/clear", "application/json", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error contacting hub at %s: %v\n", addr, err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "Hub error (%d): %s\n", resp.StatusCode, string(body))
		os.Exit(1)
	}
	fmt.Println("Session cleared. Chat context and history reset.")
}

func cmdSkills(args []string) {
	fs := flag.NewFlagSet("skills", flag.ExitOnError)
	hubAddr := fs.String("hub", "", "Hub address (defaults to $KAGENTS_HUB or http://127.0.0.1:9099)")
	_ = fs.Parse(args)

	client, addr := hubClient(*hubAddr)
	resp, err := client.Get(addr + "/skills")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error contacting hub at %s: %v\n", addr, err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "Hub error (%d): %s\n", resp.StatusCode, string(body))
		os.Exit(1)
	}

	var skills []hub.Skill
	if err := json.NewDecoder(resp.Body).Decode(&skills); err != nil {
		fmt.Fprintf(os.Stderr, "Invalid json reply: %v\n", err)
		os.Exit(1)
	}

	if len(skills) == 0 {
		fmt.Println("No skills found.")
		return
	}

	fmt.Printf("%-32s %-10s %s\n", "NAME", "KIND", "DESCRIPTION")
	fmt.Println(strings.Repeat("─", 80))
	for _, sk := range skills {
		desc := sk.Description
		if len([]rune(desc)) > 45 {
			desc = string([]rune(desc)[:44]) + "…"
		}
		fmt.Printf("%-32s %-10s %s\n", "/"+sk.Name, sk.Kind, desc)
	}
}

func cmdMCPList(args []string) {
	fs := flag.NewFlagSet("mcp list", flag.ExitOnError)
	hubAddr := fs.String("hub", "", "Hub address (defaults to $KAGENTS_HUB or http://127.0.0.1:9099)")
	refresh := fs.Bool("refresh", false, "Force reload discovered MCP tools and servers")
	_ = fs.Parse(args)

	client, addr := hubClient(*hubAddr)
	target := addr + "/mcp"
	if *refresh {
		target += "?refresh=true"
	}
	resp, err := client.Get(target)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error contacting hub at %s: %v\n", addr, err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(os.Stderr, "Hub error (%d): %s\n", resp.StatusCode, string(body))
		os.Exit(1)
	}

	var items []hub.MCPItem
	if err := json.NewDecoder(resp.Body).Decode(&items); err != nil {
		fmt.Fprintf(os.Stderr, "Invalid json reply: %v\n", err)
		os.Exit(1)
	}

	if len(items) == 0 {
		fmt.Println("No MCP tools or servers found.")
		return
	}

	fmt.Printf("%-16s %-8s %-28s %s\n", "SERVER", "TYPE", "NAME", "DESCRIPTION")
	fmt.Println(strings.Repeat("─", 88))
	for _, it := range items {
		itemType := it.Type
		if itemType == "" {
			itemType = "tool"
			if it.Tool == "" {
				itemType = "server"
			}
		}
		desc := it.Description
		if len(it.Parameters) > 0 {
			desc += " (" + strings.Join(it.Parameters, ", ") + ")"
		}
		if len([]rune(desc)) > 45 {
			desc = string([]rune(desc)[:44]) + "…"
		}
		fmt.Printf("%-16s %-8s %-28s %s\n", it.Server, itemType, it.Name, desc)
	}
}

func cmdLeader(args []string) {
	fs := flag.NewFlagSet("leader", flag.ExitOnError)
	hubAddr := fs.String("hub", "", "Hub address (defaults to $KAGENTS_HUB or http://127.0.0.1:9099)")
	_ = fs.Parse(args)

	client, addr := hubClient(*hubAddr)
	rest := fs.Args()
	if len(rest) > 0 {
		targetLeader := rest[0]
		payload, _ := json.Marshal(map[string]string{"agent_id": targetLeader})
		resp, err := client.Post(addr+"/leader/switch", "application/json", bytes.NewReader(payload))
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error contacting hub at %s: %v\n", addr, err)
			os.Exit(1)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			fmt.Fprintf(os.Stderr, "Hub error (%d): %s\n", resp.StatusCode, string(body))
			os.Exit(1)
		}
		fmt.Printf("Orchestrator switched to [%s]\n", targetLeader)
		return
	}

	resp, err := client.Get(addr + "/status")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error contacting hub at %s: %v\n", addr, err)
		os.Exit(1)
	}
	defer resp.Body.Close()
	var st struct {
		ActiveLeaderID    string `json:"active_leader_id"`
		ActiveLeaderModel string `json:"active_leader_model"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		fmt.Fprintf(os.Stderr, "Invalid json reply: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Current orchestrator: %s (model: %s)\n", st.ActiveLeaderID, st.ActiveLeaderModel)
}
