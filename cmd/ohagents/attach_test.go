package main

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
)

func TestBuildAttachUsesWorkspaceProfileAndDropsAgentID(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(dir+"/sub", 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := config.DefaultConfig()
	cfg.Project.Root = dir
	cfg.Agents = []config.AgentConfig{{ID: "rev", App: "claude", Command: "sh", Model: "sonnet", Cwd: "sub", Profile: "reviewer", Env: map[string]string{"AGENT_ID": "rev", "ROLE": "worker"}}}
	plan, err := buildAttach(cfg, "rev", "", true)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(plan.dir, "/sub") {
		t.Fatalf("wrong workspace: %s", plan.dir)
	}
	for _, want := range []string{"--continue", "--model", "sonnet", "--agent", "reviewer"} {
		if !slices.Contains(plan.argv, want) {
			t.Fatalf("missing %s in %v", want, plan.argv)
		}
	}
	if slices.Contains(plan.env, "AGENT_ID=rev") || !slices.Contains(plan.env, "ROLE=worker") || !slices.Contains(plan.env, "KAGENTS_ATTACHED=rev") {
		t.Fatal("environment not prepared correctly")
	}
	if _, err := buildAttach(cfg, "missing", "", false); err == nil {
		t.Fatal("unknown agent accepted")
	}
}
