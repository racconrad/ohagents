package main

import (
	"bytes"
	"errors"
	"github.com/racconrad/ohagents/internal/config"
	"strings"
	"testing"
)

func TestDoctorReportsReadinessNotAuthentication(t *testing.T) {
	cfg := config.DefaultConfig()
	disabled := false
	cfg.Agents[2].Enabled = &disabled
	var out bytes.Buffer
	calls := 0
	err := diagnose(cfg, &out, func(a config.AgentConfig) error {
		calls++
		if a.ID == "codex" {
			return errors.New("missing executable")
		}
		return nil
	})
	if err == nil || calls != 2 {
		t.Fatalf("err=%v calls=%d", err, calls)
	}
	for _, s := range []string{"authentication is not checked", "No provider prompts", "Orchestrator: leader", "[ready] leader", "[unavailable] codex", "[disabled] agy"} {
		if !strings.Contains(out.String(), s) {
			t.Fatalf("missing %q: %s", s, out.String())
		}
	}
}
