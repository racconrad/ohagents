package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/racconrad/ohagents/internal/hub"
)

type statusSnapshot struct {
	Agents           []*hub.AgentState `json:"agents"`
	Tasks            []hub.TaskRecord  `json:"tasks"`
	TotalTokens      int64             `json:"total_tokens"`
	MaxTokens        int64             `json:"max_tokens"`
	ReservedTokens   int64             `json:"reserved_tokens"`
	UnverifiedTokens int64             `json:"unverified_tokens"`
	CircuitTripped   bool              `json:"circuit_tripped"`
}

func hubAddress(addr string) string {
	if addr == "" {
		return "http://127.0.0.1:9099"
	}
	if !strings.HasPrefix(addr, "http://") && !strings.HasPrefix(addr, "https://") {
		addr = "http://" + addr
	}
	return strings.TrimRight(addr, "/")
}

func fetchSnapshot(ctx context.Context, client *http.Client, addr string) (statusSnapshot, error) {
	var status statusSnapshot
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, hubAddress(addr)+"/status", nil)
	if err != nil {
		return status, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return status, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return status, fmt.Errorf("hub status: HTTP %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&status); err != nil {
		return status, fmt.Errorf("decode hub status: %w", err)
	}
	return status, nil
}

func terminalText(s string) string {
	return strings.Map(func(r rune) rune {
		if (r < 32 && r != '\n' && r != '\t') || (r >= 127 && r <= 159) {
			return -1
		}
		return r
	}, s)
}
