package hub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
)

func parityServer(t *testing.T, mutate func(*config.Config), run func(context.Context, provider.Request) (provider.Result, error)) *Server {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Project.Root = t.TempDir()
	cfg.Agents[1].Models = []config.ModelConfig{{ID: "default", Tier: "high"}}
	if mutate != nil {
		mutate(cfg)
	}
	s := NewServer(cfg)
	s.runner = testRunner{run}
	s.check = func(config.AgentConfig) error { return nil }
	t.Cleanup(func() { s.Shutdown(context.Background()) })
	return s
}

func TestExplicitSessionIsPassedAndReported(t *testing.T) {
	got := make(chan provider.Request, 1)
	s := parityServer(t, nil, func(_ context.Context, r provider.Request) (provider.Result, error) {
		got <- r
		return provider.Result{Output: "ok", SessionID: "sess-2"}, nil
	})
	rec, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "continue", SessionID: "sess-1"})
	if err != nil {
		t.Fatal(err)
	}
	if r := <-got; r.SessionID != "sess-1" {
		t.Fatalf("runner got session %q, want sess-1", r.SessionID)
	}
	if done := waitTask(t, s, rec.ID); done.SessionID != "sess-2" {
		t.Fatalf("record session %q, want sess-2", done.SessionID)
	}
}

func TestSessionRequestsAreValidated(t *testing.T) {
	s := parityServer(t, func(c *config.Config) {
		c.Agents = append(c.Agents, config.AgentConfig{ID: "api", Role: "worker", App: "http", Model: "default", Cwd: "."})
	}, func(context.Context, provider.Request) (provider.Result, error) { return provider.Result{}, nil })
	for want, req := range map[string]DelegateRequest{
		"explicit agent":  {Task: "x", SessionID: "abc"},
		"invalid session": {To: "codex", Task: "x", SessionID: "--help"},
		"cannot resume":   {To: "api", Task: "x", SessionID: "abc"},
	} {
		if _, err := s.Dispatch(context.Background(), req); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want error containing %q, got %v", want, err)
		}
	}
}

func TestPerTaskEffort(t *testing.T) {
	got := make(chan provider.Request, 1)
	s := parityServer(t, nil, func(_ context.Context, r provider.Request) (provider.Result, error) {
		got <- r
		return provider.Result{}, nil
	})
	rec, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "think", Effort: "high"})
	if err != nil {
		t.Fatal(err)
	}
	if r := <-got; r.Agent.EffortOf("default") != "high" || rec.Effort != "high" {
		t.Fatalf("effort not applied: agent %q record %q", r.Agent.EffortOf("default"), rec.Effort)
	}
	waitTask(t, s, rec.ID)
	if _, err := s.Dispatch(context.Background(), DelegateRequest{To: "agy", Task: "x", Effort: "high"}); err == nil {
		t.Error("agy takes effort through the model id: expected an error")
	}
	if _, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "x", Effort: "huge"}); err == nil {
		t.Error("expected an error for an invalid effort")
	}
}

func TestBusyTaskQueuesUnderItsRecord(t *testing.T) {
	release := make(chan struct{})
	s := parityServer(t, func(c *config.Config) { c.Hub.MaxConcurrentTasks = 1 }, func(context.Context, provider.Request) (provider.Result, error) {
		<-release
		return provider.Result{Output: "done"}, nil
	})
	first, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "first"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DispatchQueued(context.Background(), DelegateRequest{To: "agy", Task: "no queue"}); err == nil {
		t.Fatal("without queue the concurrency cap must reject")
	}
	queued, err := s.DispatchQueued(context.Background(), DelegateRequest{To: "agy", Task: "second", Queue: true})
	if err != nil || queued.Status != "queued" {
		t.Fatalf("want queued record, got %+v %v", queued, err)
	}
	dropped, err := s.DispatchQueued(context.Background(), DelegateRequest{To: "agy", Task: "third", Queue: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.cancelTask(dropped.ID); err != nil {
		t.Fatalf("cancel queued: %v", err)
	}
	if rec, _ := s.task(dropped.ID); rec.Status != "canceled" {
		t.Fatalf("canceled queued task status %q", rec.Status)
	}
	close(release)
	waitTask(t, s, first.ID)
	s.mu.Lock()
	s.drainQueue()
	s.mu.Unlock()
	if done := waitTask(t, s, queued.ID); done.Output != "done" || done.To != "agy" {
		t.Fatalf("queued task did not run under its id: %+v", done)
	}
}

func TestCleanupKeepsActiveTasks(t *testing.T) {
	s := parityServer(t, nil, func(context.Context, provider.Request) (provider.Result, error) { return provider.Result{}, nil })
	s.tasks = []TaskRecord{{ID: "a", Status: "completed"}, {ID: "b", Status: "running"}, {ID: "c", Status: "failed"}, {ID: "d", Status: "queued"}}
	w := httptest.NewRecorder()
	s.handleTasksCleanup(w, httptest.NewRequest(http.MethodPost, "/tasks/cleanup", nil))
	var res CleanupResult
	if err := json.NewDecoder(w.Body).Decode(&res); err != nil {
		t.Fatal(err)
	}
	if strings.Join(res.Removed, ",") != "a,c" || len(s.tasks) != 2 || s.tasks[0].ID != "b" || s.tasks[1].ID != "d" {
		t.Fatalf("removed %v, kept %+v", res.Removed, s.tasks)
	}
}

func TestPeekShowsRecentStepsInWindow(t *testing.T) {
	s := parityServer(t, nil, func(context.Context, provider.Request) (provider.Result, error) { return provider.Result{}, nil })
	now := time.Now()
	s.tasks = []TaskRecord{{ID: "t1", To: "codex", Status: "running"}}
	st := s.agentStates["codex"]
	st.Status, st.ActiveTaskID = "WORKING", "t1"
	st.Activity = Activity{Kind: "edit", Label: "main.go", Since: now, Recent: []ActivityEntry{{"tool", "Read old.go", now.Add(-time.Minute)}, {"command", "go test", now.Add(-2 * time.Second)}}}
	w := httptest.NewRecorder()
	s.handleTaskPeek(w, httptest.NewRequest(http.MethodGet, "/tasks/peek?id=t1&window=10", nil))
	var peek TaskPeek
	if err := json.NewDecoder(w.Body).Decode(&peek); err != nil {
		t.Fatal(err)
	}
	if peek.Current == nil || peek.Current.Label != "main.go" || len(peek.Recent) != 1 || peek.Recent[0].Label != "go test" {
		t.Fatalf("unexpected peek %+v", peek)
	}
	w = httptest.NewRecorder()
	s.handleTaskPeek(w, httptest.NewRequest(http.MethodGet, "/tasks/peek?id=missing", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("missing task: status %d", w.Code)
	}
}
