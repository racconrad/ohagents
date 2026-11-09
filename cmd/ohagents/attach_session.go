package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"time"
)

// openHubSession tells the hub this agent's CLI is open and keeps the lease alive. The returned func ends it.
func openHubSession(hubURL, id string) func() {
	client := &http.Client{Timeout: 2 * time.Second}
	post := func(action string) (warning string, ok bool) {
		body, _ := json.Marshal(map[string]string{"agent_id": id, "action": action})
		resp, err := client.Post(hubURL+"/agents/session", "application/json", bytes.NewReader(body))
		if err != nil {
			return "", false
		}
		defer resp.Body.Close()
		var out struct {
			Warning string `json:"warning"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return out.Warning, resp.StatusCode == http.StatusOK
	}
	warning, ok := post("start")
	if !ok {
		fmt.Fprintln(os.Stderr, "kagents: hub not reachable; this agent is not marked busy while the CLI is open.")
		return func() {}
	}
	if warning != "" {
		fmt.Fprintf(os.Stderr, "kagents: warning: %s\n", warning)
	}
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				post("beat")
			}
		}
	}()
	return func() {
		close(done)
		post("end")
	}
}
