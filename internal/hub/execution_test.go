package hub

import (
	"context"
	"errors"
	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
	"strings"
	"testing"
	"time"
)

type testRunner struct {
	run func(context.Context, provider.Request) (provider.Result, error)
}

func (f testRunner) Run(c context.Context, r provider.Request) (provider.Result, error) {
	return f.run(c, r)
}

func executionServer(t *testing.T, run func(context.Context, provider.Request) (provider.Result, error)) *Server {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Project.Root = t.TempDir()
	s := NewServer(cfg)
	s.runner = testRunner{run}
	s.check = func(config.AgentConfig) error { return nil }
	t.Cleanup(func() { s.Shutdown(context.Background()) })
	return s
}
func waitTask(t *testing.T, s *Server, id string) TaskRecord {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		s.mu.RLock()
		for _, r := range s.tasks {
			if r.ID == id && (r.Status == "completed" || r.Status == "failed") {
				s.mu.RUnlock()
				return r
			}
		}
		s.mu.RUnlock()
		select {
		case <-deadline:
			t.Fatal("task did not finish")
		case <-time.After(time.Millisecond):
		}
	}
}
func TestDispatchTracksActualUsageAndCompletion(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{Output: "done", InputTokens: 12, OutputTokens: 8, UsageKnown: true}, nil
	})
	rec, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "fix typo"})
	if err != nil {
		t.Fatal(err)
	}
	got := waitTask(t, s, rec.ID)
	if got.Output != "done" || !got.UsageKnown {
		t.Fatalf("missing result: %+v", got)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.totalTokens != 20 || s.reservedTokens != 0 || s.agentStates["codex"].Status != "IDLE" {
		t.Fatalf("incorrect accounting/state: %d %d %+v", s.totalTokens, s.reservedTokens, s.agentStates["codex"])
	}
}
func TestDispatchRejectsBusyAgent(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		close(started)
		<-release
		return provider.Result{}, nil
	})
	_, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "first"})
	if err != nil {
		t.Fatal(err)
	}
	<-started
	_, err = s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "second"})
	close(release)
	if err == nil {
		t.Fatal("busy agent accepted overlapping task")
	}
}
func TestFailedUnknownUsageStaysUnverified(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{}, errors.New("provider failed")
	})
	rec, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "test"})
	if err != nil {
		t.Fatal(err)
	}
	got := waitTask(t, s, rec.ID)
	s.mu.RLock()
	defer s.mu.RUnlock()
	if got.Status != "failed" || s.totalTokens != 0 || s.unverifiedTokens == 0 {
		t.Fatalf("failure invented usage or released unknown spend: %+v", got)
	}
}
func TestDispatchEnforcesBudgetBeforeExecution(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		t.Error("must not execute")
		return provider.Result{}, nil
	})
	s.cfg.TokenSafeguard.MaxSessionTokens = 1
	if _, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "fix typo"}); err == nil {
		t.Fatal("accepted over-budget task")
	}
}
func TestDispatchRejectsRawAndUnknownModel(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		t.Error("must not execute")
		return provider.Result{}, nil
	})
	for _, r := range []DelegateRequest{{To: "codex", Task: "rm", Raw: true}, {To: "codex", Task: "test", Model: "unconfigured-model"}} {
		if _, err := s.Dispatch(context.Background(), r); err == nil {
			t.Fatal("accepted unsafe request")
		}
	}
}

func TestPlanRejectsUnknownDependenciesAndCycles(t *testing.T) {
	for _, text := range []string{
		`{"steps":[{"id":"a","task":"test","depends_on":["missing"]}]}`,
		`{"steps":[{"id":"a","task":"test","depends_on":["b"]},{"id":"b","task":"test","depends_on":["a"]}]}`,
		`{"steps":[]}`,
	} {
		if _, err := parsePlan(text, 6); err == nil {
			t.Fatalf("accepted unsafe plan: %s", text)
		}
	}
}
func TestPlanParsesValidDependencies(t *testing.T) {
	p, err := parsePlan("```json\n"+`{"steps":[{"id":"a","task":"inspect"},{"id":"b","task":"implement","depends_on":["a"]}]}`+"\n```", 6)
	if err != nil || len(p.Steps) != 2 {
		t.Fatalf("valid plan rejected: %+v %v", p, err)
	}
}

func TestDispatchPreventsSharedWorkspaceWriters(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{}, 2)
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		started <- struct{}{}
		<-release
		return provider.Result{UsageKnown: true}, nil
	})
	_, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "first"})
	if err != nil {
		t.Fatal(err)
	}
	<-started
	_, err = s.Dispatch(context.Background(), DelegateRequest{To: "agy", Task: "second"})
	close(release)
	if err == nil {
		t.Fatal("allowed simultaneous writers to the same workspace")
	}
}
func TestOrchestrationPassesOnlyDependencyOutputs(t *testing.T) {
	s := executionServer(t, func(_ context.Context, r provider.Request) (provider.Result, error) {
		if r.Agent.ID == "leader" {
			if !r.PlanOnly {
				t.Error("planner lacks provider-native read-only restrictions")
			}
			return provider.Result{Output: `{"steps":[{"id":"a","task":"inspect inputs"},{"id":"b","task":"write result","depends_on":["a"]}]}`, UsageKnown: true, InputTokens: 10}, nil
		}
		if strings.HasSuffix(r.Prompt, "\ninspect inputs") {
			return provider.Result{Output: "verified contract\n@dataclass\narchitecture", UsageKnown: true, OutputTokens: 3}, nil
		}
		if !strings.Contains(r.Prompt, "verified contract") {
			t.Error("dependency output missing")
		}
		return provider.Result{Output: "done", UsageKnown: true, OutputTokens: 2}, nil
	})
	s.mode = modeAuto
	if err := s.startChat("Refactor the architecture"); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(3 * time.Second)
	for {
		s.mu.RLock()
		planning := s.planning
		s.mu.RUnlock()
		if !planning {
			break
		}
		select {
		case <-deadline:
			t.Fatal("orchestration did not finish")
		case <-time.After(time.Millisecond):
		}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.tasks) < 3 || s.tasks[2].Status != "completed" || !strings.Contains(s.tasks[2].Task, "verified contract") {
		t.Fatalf("unexpected workflow: %+v tokens=%d", s.tasks, s.totalTokens)
	}
}

func TestNestedWorkspacesConflict(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) { return provider.Result{}, nil })
	s.cfg.Project.Root = t.TempDir()
	s.cfg.Agents[1].Cwd = "."
	s.cfg.Agents[2].Cwd = "internal"
	s.agentStates["codex"].Status = "WORKING"
	if !s.workspaceBusy(s.cfg.Agents[2]) {
		t.Fatal("nested workspace allowed alongside root writer")
	}
}

func TestRequiredWorkspacePreventsCrossTreeDependency(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		t.Error("must not execute")
		return provider.Result{}, nil
	})
	s.cfg.Agents[1].Worktree = t.TempDir()
	s.cfg.Agents[2].Worktree = t.TempDir()
	_, err := s.Dispatch(context.Background(), DelegateRequest{Task: "build change", requiredWorkspace: t.TempDir()})
	if err == nil {
		t.Fatal("dependency silently routed to a different filesystem")
	}
}

func TestExplicitAgentRejectsInsufficientDeclaredTier(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		t.Error("must not execute")
		return provider.Result{}, nil
	})
	s.cfg.Agents[1].Model = "small"
	s.cfg.Agents[1].Models = []config.ModelConfig{{ID: "small", Tier: "low"}}
	if _, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "refactor database"}); err == nil {
		t.Fatal("explicit target bypassed declared capability")
	}
}

func TestAutomaticRoutingExcludesErrorStatusAndAllowsExplicitRetry(t *testing.T) {
	dispatchedTo := ""
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		dispatchedTo = req.Agent.ID
		return provider.Result{Output: "done"}, nil
	})
	// Simulate codex having previously failed
	s.agentStates["codex"].Status = "ERROR"

	// Automatic routing should skip codex and select agy
	rec, err := s.Dispatch(context.Background(), DelegateRequest{Task: "some regular task"})
	if err != nil {
		t.Fatalf("dispatch error: %v", err)
	}
	waitTask(t, s, rec.ID)
	if dispatchedTo != "agy" {
		t.Fatalf("expected routing to skip error agent codex and choose agy, got %q", dispatchedTo)
	}

	// Explicit mention of codex (@codex) should still be allowed to retry
	rec2, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "explicit retry"})
	if err != nil {
		t.Fatalf("explicit dispatch error: %v", err)
	}
	waitTask(t, s, rec2.ID)
	if dispatchedTo != "codex" {
		t.Fatalf("expected explicit delegation to target codex, got %q", dispatchedTo)
	}
}
