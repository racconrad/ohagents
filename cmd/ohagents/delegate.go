package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"github.com/racconrad/ohagents/internal/hub"
	"github.com/racconrad/ohagents/internal/router"
	"net/http"
	"os"
	"strings"
	"time"
)

func cmdDelegate(args []string) {
	fs := flag.NewFlagSet("delegate", flag.ExitOnError)
	target := fs.String("to", "", "Target agent ID ('leader', 'orchestrator' or peer agent ID; automatic selection if omitted)")
	task := fs.String("task", "", "Task instructions or prompt")
	comp := fs.String("complexity", "", "Task complexity: low, medium, high (auto-detected if omitted)")
	model := fs.String("model", "", "Override model for this specific task")
	from := fs.String("from", os.Getenv("AGENT_ID"), "Sender agent ID (defaults to $AGENT_ID or 'leader')")
	raw := fs.Bool("raw", false, "Unsupported: raw shell dispatch is disabled")
	wait := fs.Bool("wait", false, "Wait for the delegate to finish and print its result (default: return after dispatch)")
	timeout := fs.Duration("timeout", 10*time.Minute, "Longest wait with --wait")
	hubAddr := fs.String("hub", os.Getenv("KAGENTS_HUB"), "Hub address (defaults to $KAGENTS_HUB or http://127.0.0.1:9099)")
	_ = fs.Parse(args)

	finalTask := *task
	if finalTask == "" {
		rest := fs.Args()
		if len(rest) > 0 {
			finalTask = strings.Join(rest, " ")
		} else {
			stat, _ := os.Stdin.Stat()
			if (stat.Mode() & os.ModeCharDevice) == 0 {
				bytesIn, _ := io.ReadAll(os.Stdin)
				finalTask = strings.TrimSpace(string(bytesIn))
			}
		}
	}

	if finalTask == "" {
		fmt.Fprintln(os.Stderr, "Error: task description is empty")
		os.Exit(1)
	}

	if *from == "" {
		*from = "leader"
	}

	addr := *hubAddr
	if addr == "" {
		addr = "http://127.0.0.1:9099"
	}
	if !strings.HasPrefix(addr, "http://") && !strings.HasPrefix(addr, "https://") {
		addr = "http://" + addr
	}

	payload, _ := json.Marshal(hub.DelegateRequest{
		From:       *from,
		To:         *target,
		Task:       finalTask,
		Complexity: router.Complexity(*comp),
		Model:      *model,
		Raw:        *raw,
	})

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Post(addr+"/delegate", "application/json", bytes.NewReader(payload))
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error contacting hub at %s: %v\n", addr, err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusAccepted && resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "Hub rejected delegation (%d): %s\n", resp.StatusCode, string(body))
		os.Exit(1)
	}

	var record hub.TaskRecord
	if err := json.Unmarshal(body, &record); err != nil {
		fmt.Fprintf(os.Stderr, "Invalid hub reply: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Task dispatched to [%s] using model [%s] (%s): %s\n", record.To, record.Model, record.Complexity, record.Task)
	if !*wait {
		return
	}
	if record.ID == "" {
		fmt.Fprintln(os.Stderr, "The hub queued the task; there is no result to wait for yet.")
		os.Exit(1)
	}
	if code := waitResult(addr, record.ID, *timeout, os.Stdout, os.Stderr); code != 0 {
		os.Exit(code)
	}
}
