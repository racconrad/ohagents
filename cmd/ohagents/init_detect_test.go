package main

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestInitDetectAndConfirm(t *testing.T) {
	look := func(n string) (string, error) {
		if n == "codex" || n == "ollama" {
			return "/bin/" + n, nil
		}
		return "", errors.New("missing")
	}
	found := detectCLIs(look, func() string { return "llama3" })
	if len(found) != 2 || found[0].ID != "codex" || found[1].ID != "ollama" {
		t.Fatalf("unexpected detection: %+v", found)
	}
	picked := confirmAgents(bufio.NewReader(strings.NewReader("\nn\n")), io.Discard, found, false)
	cfg := configFromAgents(picked)
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Agents) != 1 || cfg.Agents[0].Role != "leader" || cfg.Orchestrator.AgentID != "codex" {
		t.Fatalf("unexpected config: %+v", cfg.Agents)
	}
}
