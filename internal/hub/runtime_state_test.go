package hub

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
)

func restartConfig(t *testing.T) *config.Config {
	cfg := config.DefaultConfig()
	cfg.Project.Root = t.TempDir()
	return cfg
}

func TestRuntimeStateSurvivesRestartAndRunningTasksComeBackInterrupted(t *testing.T) {
	cfg := restartConfig(t)
	s := NewServer(cfg)
	s.mu.Lock()
	s.tasks = append(s.tasks,
		TaskRecord{ID: "task-1", Status: "running", PID: 42, ProcessState: "running", CreatedAt: time.Now().Add(-time.Minute)},
		TaskRecord{ID: "task-2", Status: "completed", Output: strings.Repeat("x", 100<<10), LiveOutput: "live", Stdout: "raw"},
	)
	s.queue = append(s.queue, DelegateRequest{To: "codex", Task: "queued work", routingTask: "route me", kind: "chat", planOnly: true})
	s.inbox = append(s.inbox, "later message")
	s.pendingQuestion = &pendingQuestion{prompt: "build it", execute: true, q: question{Question: "which db?", Options: []string{"pg", "sqlite"}}}
	s.attached["codex"] = time.Now().Add(time.Hour)
	s.mu.Unlock()
	s.Shutdown(context.Background())

	s2 := NewServer(cfg)
	t.Cleanup(func() { s2.Shutdown(context.Background()) })
	s2.mu.RLock()
	defer s2.mu.RUnlock()
	if len(s2.tasks) != 2 {
		t.Fatalf("tasks=%d", len(s2.tasks))
	}
	if got := s2.tasks[0]; got.Status != "failed" || got.ProcessState != "interrupted" || got.PID != 0 || !strings.Contains(got.Error, "interrupted") || got.CompletedAt.IsZero() {
		t.Fatalf("running task must come back interrupted: %+v", got)
	}
	if got := s2.tasks[1]; got.Status != "completed" || len(got.Output) > maxPersistedOutput+8 || got.LiveOutput != "" || got.Stdout != "" {
		t.Fatalf("completed task not bounded: status=%s output=%d", got.Status, len(got.Output))
	}
	if len(s2.queue) != 1 || s2.queue[0].Task != "queued work" || s2.queue[0].routingTask != "route me" || s2.queue[0].kind != "chat" || !s2.queue[0].planOnly {
		t.Fatalf("queue=%+v", s2.queue)
	}
	if len(s2.inbox) != 1 || s2.inbox[0] != "later message" {
		t.Fatalf("inbox=%v", s2.inbox)
	}
	if q := s2.pendingQuestion; q == nil || q.prompt != "build it" || !q.execute || len(q.q.Options) != 2 {
		t.Fatalf("question=%+v", q)
	}
	if s2.attachedActive("codex") {
		t.Fatal("attach leases must not survive a restart")
	}
}

func TestShutdownFlushesChatBeforeTheDebounceFires(t *testing.T) {
	cfg := restartConfig(t)
	s := NewServer(cfg)
	s.mu.Lock()
	s.conversation("user", "", "do not lose me", "user")
	s.mu.Unlock()
	s.Shutdown(context.Background())

	s2 := NewServer(cfg)
	t.Cleanup(func() { s2.Shutdown(context.Background()) })
	s2.mu.RLock()
	defer s2.mu.RUnlock()
	for _, m := range s2.chatHistory {
		if m.Text == "do not lose me" {
			return
		}
	}
	t.Fatalf("chat not flushed on shutdown: %+v", s2.chatHistory)
}

func TestIdleRunFailsClearlyLeavesAgentUsableAndIsNotRetried(t *testing.T) {
	runs, resumed := 0, ""
	s := executionServer(t, func(_ context.Context, r provider.Request) (provider.Result, error) {
		runs++
		resumed = r.SessionID
		return provider.Result{}, fmt.Errorf("provider claude failed: %w", errors.Join(provider.ErrIdle, errors.New("no output for 8 minutes")))
	})
	s.sessions.byKey = map[string]providerSession{"leader/chat": {ID: "old", Model: s.cfg.Agents[0].Models[0].ID, Workspace: s.workspace(s.cfg.Agents[0])}}
	rec, err := s.Dispatch(context.Background(), DelegateRequest{From: "leader", To: "leader", Task: "hi", Model: s.cfg.Agents[0].Models[0].ID, planOnly: true, kind: "chat"})
	if err != nil {
		t.Fatal(err)
	}
	got := waitTask(t, s, rec.ID)
	s.mu.RLock()
	status := s.agentStates["leader"].Status
	s.mu.RUnlock()
	if got.Status != "failed" || !strings.Contains(got.Error, "no output for 8 minutes") || status != "IDLE" || runs != 1 || resumed != "old" {
		t.Fatalf("status=%s err=%q agent=%s runs=%d resumed=%q", got.Status, got.Error, status, runs, resumed)
	}
}
