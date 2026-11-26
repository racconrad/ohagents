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
	if len(picked) != 1 || picked[0].ID != "codex" {
		t.Fatalf("unexpected pick: %+v", picked)
	}
}

func TestConfigFromProvidersDisablesUnselected(t *testing.T) {
	cfg, err := configFromProviders(map[string]bool{"codex": true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	if cfg.Orchestrator.AgentID != "codex" {
		t.Fatalf("orchestrator = %q", cfg.Orchestrator.AgentID)
	}
	for _, a := range cfg.Agents {
		if a.IsEnabled() != (a.App == "codex") {
			t.Fatalf("agent %s enabled=%v", a.ID, a.IsEnabled())
		}
		if (a.Role == "leader") != (a.App == "codex") {
			t.Fatalf("agent %s role=%s", a.ID, a.Role)
		}
	}
	if _, err := configFromProviders(map[string]bool{"http": true}, nil); err == nil {
		t.Fatal("want error when no selected provider has an agent")
	}
}

func TestDetectedProviders(t *testing.T) {
	look := func(n string) (string, error) {
		if n == "agy" {
			return "/bin/agy", nil
		}
		return "", errors.New("missing")
	}
	got := detectedProviders(look)
	if !got["agy"] || got["claude"] || got["acp"] {
		t.Fatalf("detected = %v", got)
	}
}
