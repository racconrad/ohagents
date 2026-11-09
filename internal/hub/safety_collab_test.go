package hub

import (
	"context"
	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
	"strings"
	"testing"
)

func TestPanicStopHaltsTasksAndQueue(t *testing.T) {
	started := make(chan struct{})
	s := executionServer(t, func(ctx context.Context, _ provider.Request) (provider.Result, error) {
		close(started)
		<-ctx.Done()
		return provider.Result{}, ctx.Err()
	})

	rec, err := s.Dispatch(context.Background(), DelegateRequest{From: "leader", To: "codex", Task: "long task"})
	if err != nil {
		t.Fatal(err)
	}

	<-started

	s.panicStop()

	s.mu.RLock()
	defer s.mu.RUnlock()

	found := false
	for _, r := range s.tasks {
		if r.ID == rec.ID {
			found = true
			if r.Status != "canceled" {
				t.Fatalf("expected task canceled, got %s", r.Status)
			}
		}
	}
	if !found {
		t.Fatal("task record not found")
	}

	if s.reservedTokens != 0 {
		t.Fatalf("expected 0 reserved tokens, got %d", s.reservedTokens)
	}
	if s.agentStates["codex"].Status != "IDLE" {
		t.Fatalf("expected agent IDLE, got %s", s.agentStates["codex"].Status)
	}
}

func TestClearSessionResetsContextAndHistory(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{Output: "done", UsageKnown: true, InputTokens: 100, OutputTokens: 100}, nil
	})

	s.conversation("user", "", "hello", "user")
	s.conversation("orchestrator", "leader", "reply", "final")
	s.totalTokens = 500

	s.clearSession()

	s.mu.RLock()
	defer s.mu.RUnlock()

	if s.totalTokens != 0 {
		t.Fatalf("expected 0 total tokens, got %d", s.totalTokens)
	}
	// chatHistory should only have system reset messages, not old user messages
	for _, msg := range s.chatHistory {
		if msg.Text == "hello" {
			t.Fatal("expected old message 'hello' to be cleared")
		}
	}
}

func TestLeaderPersonaInConversationPrompt(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{}, nil
	})

	prompt := s.conversationPrompt("¿Cuál es el estado del proyecto?")
	if !strings.Contains(prompt, "Team Leader") || !strings.Contains(prompt, "Orchestrator") {
		t.Fatalf("expected team leader persona in prompt, got: %s", prompt)
	}
}

func TestMultipleAgentsWithSameProviderDeduplicates(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents = append(cfg.Agents, config.AgentConfig{
		ID:    "worker-2",
		Title: "Worker 2",
		Role:  "worker",
		App:   "codex", // same app as existing codex
	})
	s := NewServer(cfg)
	provs := s.providers()

	seen := map[string]bool{}
	for _, p := range provs {
		if seen[p] {
			t.Fatalf("duplicate provider reported: %s", p)
		}
		seen[p] = true
	}
}

func TestTaskPromptIncludesSharedMethodologyAndSafety(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Security.BlockedCommands = []string{"rm -rf /", "git push --force"}
	cfg.SharedPrompt = "Collaborate closely and test all changes."
	s := NewServer(cfg)

	agent := cfg.Agents[1]
	req := DelegateRequest{From: "leader", To: agent.ID, Task: "Refactor database module"}
	prompt := s.taskPrompt(agent, req)

	if !strings.Contains(prompt, "SHARED TEAM METHODOLOGY") {
		t.Fatalf("missing shared methodology header in prompt: %s", prompt)
	}
	if !strings.Contains(prompt, "Collaborate closely and test all changes.") {
		t.Fatalf("missing shared prompt text: %s", prompt)
	}
	if !strings.Contains(prompt, "rm -rf /") {
		t.Fatalf("missing security blocked commands: %s", prompt)
	}
}

func TestResolveAgentID(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{}, nil
	})

	if s.resolveAgentID("leader") != s.activeLeaderID {
		t.Fatalf("expected %s, got %s", s.activeLeaderID, s.resolveAgentID("leader"))
	}
	if s.resolveAgentID("orchestrator") != s.activeLeaderID {
		t.Fatalf("expected %s, got %s", s.activeLeaderID, s.resolveAgentID("orchestrator"))
	}
	if s.resolveAgentID("other") != "other" {
		t.Fatalf("expected 'other', got %s", s.resolveAgentID("other"))
	}
}

func TestTaskPromptIncludesAgentBasePrompt(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.BasePrompts = map[string]string{
		"codex": "You are Forge, specializing in backend architectures.",
	}
	cfg.Agents[2].BasePrompt = "You are Scout, focusing on rapid exploration."
	s := NewServer(cfg)

	// 1. From global BasePrompts mapping
	p1 := s.taskPrompt(cfg.Agents[1], DelegateRequest{To: "codex", Task: "Fix parser"})
	if !strings.Contains(p1, "=== AGENT BASE PROMPT (codex) ===") || !strings.Contains(p1, "You are Forge") {
		t.Fatalf("expected codex base prompt in taskPrompt, got: %s", p1)
	}

	// 2. From agent.BasePrompt field
	p2 := s.taskPrompt(cfg.Agents[2], DelegateRequest{To: "agy", Task: "Explore files"})
	if !strings.Contains(p2, "=== AGENT BASE PROMPT (agy) ===") || !strings.Contains(p2, "You are Scout") {
		t.Fatalf("expected agy base prompt in taskPrompt, got: %s", p2)
	}
}

func TestConfigurablePrerequisitesDetection(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Prerequisites = config.PrerequisitesConfig{
		Enabled: true,
		Tools: []config.PrerequisiteTool{
			{Name: "git", Command: "git", Description: "Git version control"},
			{Name: "nonexistent-tool-xyz", Command: "nonexistent-tool-xyz", Description: "Tool that does not exist"},
		},
	}
	s := NewServer(cfg)
	tips := s.environmentTips()

	foundMissing := false
	for _, tip := range tips {
		if strings.Contains(tip, "nonexistent-tool-xyz") {
			foundMissing = true
		}
	}
	if !foundMissing {
		t.Fatalf("expected missing tool tip in environment tips, got: %+v", tips)
	}
}

func TestDiscoverWorktrees(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents[1].Worktree = "worktrees/worker-1"
	s := NewServer(cfg)
	s.agentStates["codex"].Status = "WORKING"

	wts := s.discoverWorktrees()
	if len(wts) < 2 {
		t.Fatalf("expected at least 2 worktrees, got: %+v", wts)
	}
	foundWorkerWorktree := false
	for _, wt := range wts {
		if strings.Contains(wt.Path, "worker-1") {
			foundWorkerWorktree = true
			if !wt.Active {
				t.Fatalf("expected worker-1 worktree to be active since codex is WORKING: %+v", wt)
			}
		}
	}
	if !foundWorkerWorktree {
		t.Fatalf("missing worker-1 worktree in discovered list: %+v", wts)
	}
}
