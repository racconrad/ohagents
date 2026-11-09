package main

import (
	"encoding/json"
	"fmt"
	"io"
	"github.com/racconrad/ohagents/internal/hub"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// waitResult blocks on the hub until the task ends and prints its result (head and tail kept by the hub).
// The return value is the process exit code: 0 done, 1 failed or unreachable, 2 still running.
func waitResult(addr, id string, timeout time.Duration, out, errOut io.Writer) int {
	secs := max(int(timeout.Seconds()), 1)
	client := &http.Client{Timeout: time.Duration(secs)*time.Second + 15*time.Second}
	resp, err := client.Get(fmt.Sprintf("%s/tasks/wait?id=%s&timeout=%d", addr, url.QueryEscape(id), secs))
	if err != nil {
		fmt.Fprintf(errOut, "Could not wait for task %s: %v\n", id, err)
		return 1
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		fmt.Fprintf(errOut, "Hub could not wait for task %s (%d): %s\n", id, resp.StatusCode, strings.TrimSpace(string(body)))
		return 1
	}
	var rec hub.TaskRecord
	if err := json.Unmarshal(body, &rec); err != nil {
		fmt.Fprintf(errOut, "Invalid hub reply: %v\n", err)
		return 1
	}
	switch {
	case resp.StatusCode == http.StatusAccepted:
		fmt.Fprintf(errOut, "Task %s is still running on %s after %s; it keeps going in the background.\n", rec.ID, rec.To, timeout)
		return 2
	case rec.Status != "completed":
		fmt.Fprintf(errOut, "Task %s %s on %s: %s\n", rec.ID, rec.Status, rec.To, rec.Error)
		if rec.Output != "" {
			fmt.Fprintf(errOut, "Partial output:\n%s\n", rec.Output)
		}
		return 1
	}
	fmt.Fprintf(out, "Result from [%s] (%s, %s):\n%s\n", rec.To, rec.ID, rec.Duration, rec.Output)
	return 0
}
