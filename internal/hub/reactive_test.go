package hub

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
)

func TestReactiveWorkerCompletionAudit(t *testing.T) {
	sentinelCalled := false
	var mu sync.Mutex

	s := executionServer(t, func(ctx context.Context, req provider.Request) (provider.Result, error) {
		mu.Lock()
		defer mu.Unlock()
		if req.Agent.ID == "sentinel" {
			sentinelCalled = true
			return provider.Result{Output: "All tests pass cleanly. 0 errors.", InputTokens: 10, OutputTokens: 10, UsageKnown: true}, nil
		}
		if req.Agent.ID == "codex" {
			return provider.Result{Output: "package code implemented", InputTokens: 10, OutputTokens: 10, UsageKnown: true}, nil
		}
		return provider.Result{Output: "summary", InputTokens: 5, OutputTokens: 5, UsageKnown: true}, nil
	})

	s.cfg.Orchestrator.Reactive = true
	// Ensure sentinel agent is in cfg
	s.cfg.Agents = append(s.cfg.Agents, config.AgentConfig{
		ID:    "sentinel",
		Role:  "worker",
		Kind:  "reviewer",
		Model: "gemini-3.8-flash-high",
	})
	s.agentStates["sentinel"] = &AgentState{ID: "sentinel", Status: "IDLE"}

	plan := taskPlan{
		ID:     "plan-reactive-1",
		Status: PlanApproved,
		Steps: []planStep{
			{ID: "step-1", Agent: "codex", Task: "implement feature"},
		},
	}

	s.runPlan(plan, "leader", false)

	mu.Lock()
	called := sentinelCalled
	mu.Unlock()

	if !called {
		t.Fatal("expected @sentinel to be dispatched reactively upon worker step completion")
	}
}

func TestReactiveAdaptiveStepInjection(t *testing.T) {
	var mu sync.Mutex
	dispatchedTasks := []string{}
	sentinelRuns := 0

	s := executionServer(t, func(ctx context.Context, req provider.Request) (provider.Result, error) {
		mu.Lock()
		defer mu.Unlock()
		dispatchedTasks = append(dispatchedTasks, req.Agent.ID+":"+req.Prompt)

		if req.Agent.ID == "sentinel" {
			sentinelRuns++
			if sentinelRuns == 1 {
				// First verification fails
				return provider.Result{Output: "tests failed: syntax error in main.go:12", InputTokens: 10, OutputTokens: 10, UsageKnown: true}, nil
			}
			// Second verification passes
			return provider.Result{Output: "All unit tests pass.", InputTokens: 10, OutputTokens: 10, UsageKnown: true}, nil
		}

		return provider.Result{Output: "code output", InputTokens: 10, OutputTokens: 10, UsageKnown: true}, nil
	})

	s.cfg.Orchestrator.Reactive = true
	s.cfg.Agents = append(s.cfg.Agents, config.AgentConfig{
		ID:    "sentinel",
		Role:  "worker",
		Kind:  "reviewer",
		Model: "gemini-3.8-flash-high",
	})
	s.agentStates["sentinel"] = &AgentState{ID: "sentinel", Status: "IDLE"}

	plan := taskPlan{
		ID:     "plan-reactive-2",
		Status: PlanApproved,
		Steps: []planStep{
			{ID: "step-1", Agent: "codex", Task: "implement component"},
			{ID: "step-2", Agent: "agy", Task: "finalize docs", DependsOn: []string{"step-1"}},
		},
	}

	s.runPlan(plan, "leader", false)

	mu.Lock()
	defer mu.Unlock()

	foundFix := false
	for _, task := range dispatchedTasks {
		if strings.Contains(task, "step-1-fix-1") || strings.Contains(task, "Fix issues detected by @sentinel") {
			foundFix = true
			break
		}
	}

	if !foundFix {
		t.Fatalf("expected adaptive fix step to be dispatched, got tasks: %v", dispatchedTasks)
	}
	if sentinelRuns < 2 {
		t.Fatalf("expected sentinel to run at least twice (initial failure + fix verification), ran %d times", sentinelRuns)
	}
}

func TestReactiveMaxRetriesThreshold(t *testing.T) {
	s := executionServer(t, func(ctx context.Context, req provider.Request) (provider.Result, error) {
		if req.Agent.ID == "sentinel" {
			// Sentinel always detects tests failed
			return provider.Result{Output: "build failed: persistent compilation error", InputTokens: 10, OutputTokens: 10, UsageKnown: true}, nil
		}
		return provider.Result{Output: "attempted code", InputTokens: 10, OutputTokens: 10, UsageKnown: true}, nil
	})

	s.cfg.Orchestrator.Reactive = true
	s.cfg.Agents = append(s.cfg.Agents, config.AgentConfig{
		ID:    "sentinel",
		Role:  "worker",
		Kind:  "reviewer",
		Model: "gemini-3.8-flash-high",
	})
	s.agentStates["sentinel"] = &AgentState{ID: "sentinel", Status: "IDLE"}

	plan := taskPlan{
		ID:     "plan-reactive-max-retries",
		Status: PlanApproved,
		Steps: []planStep{
			{ID: "step-1", Agent: "codex", Task: "implement stubborn bug"},
		},
	}

	s.runPlan(plan, "leader", false)

	s.mu.RLock()
	pending := s.pendingPlan
	s.mu.RUnlock()

	if pending == nil {
		t.Fatal("expected pending plan to be saved after max retries failure")
	}
	if pending.Status != PlanBlocked {
		t.Fatalf("expected plan status to be blocked after max retries, got %s", pending.Status)
	}
	if !strings.Contains(pending.BlockedReason, "failed verification after 2 attempts") {
		t.Fatalf("expected blocked reason to mention 2 attempts, got %q", pending.BlockedReason)
	}
}
