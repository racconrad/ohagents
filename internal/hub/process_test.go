package hub

import (
	"context"
	"github.com/racconrad/ohagents/internal/provider"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestProcessProgressAndCancellation(t *testing.T) {
	started := make(chan struct{})
	s := executionServer(t, func(ctx context.Context, r provider.Request) (provider.Result, error) {
		r.OnProgress(provider.Progress{PID: 123, State: "running", At: time.Now()})
		r.OnProgress(provider.Progress{PID: 123, State: "output", Stream: "stdout", Text: "working", At: time.Now()})
		close(started)
		<-ctx.Done()
		return provider.Result{}, ctx.Err()
	})
	task, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "inspect task"})
	if err != nil {
		t.Fatal(err)
	}
	<-started
	s.mu.RLock()
	record := s.tasks[0]
	agent := *s.agentStates["codex"]
	s.mu.RUnlock()
	if record.PID != 123 || record.LiveOutput != "working" || record.OutputBytes != 7 || agent.ActiveTaskID != task.ID || record.LastActivityAt.IsZero() {
		t.Fatalf("missing live process info %+v %+v", record, agent)
	}
	req := httptest.NewRequest(http.MethodPost, "/tasks/cancel", strings.NewReader(`{"task_id":"`+task.ID+`"}`))
	w := httptest.NewRecorder()
	s.handleTaskCancel(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("cancel failed %d %s", w.Code, w.Body)
	}
	deadline := time.After(time.Second)
	for {
		r, done := s.task(task.ID)
		if done {
			if r.Status != "canceled" || !r.Canceled || r.CompletedAt.IsZero() {
				t.Fatalf("incorrect cancellation: %+v", r)
			}
			break
		}
		select {
		case <-deadline:
			t.Fatal("canceled process did not finish")
		case <-time.After(time.Millisecond):
		}
	}
	if err := s.cancelTask(task.ID); err == nil {
		t.Fatal("allowed cancellation of completed task")
	}
}
func TestFocusAgentUsesAgentIdentity(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) { return provider.Result{}, nil })
	got := ""
	s.focus = func(_ context.Context, match string) error { got = match; return nil }
	w := httptest.NewRecorder()
	s.handleAgentFocus(w, httptest.NewRequest(http.MethodPost, "/agents/focus", strings.NewReader(`{"agent_id":"codex"}`)))
	if w.Code != http.StatusOK || got != "codex" {
		t.Fatalf("wrong focus %d %q", w.Code, got)
	}
}
func TestLiveOutputKeepsBoundedTail(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{})
	s := executionServer(t, func(_ context.Context, r provider.Request) (provider.Result, error) {
		r.OnProgress(provider.Progress{State: "output", Text: strings.Repeat("界", 6000)})
		close(started)
		<-release
		return provider.Result{UsageKnown: true}, nil
	})
	_, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "inspect"})
	if err != nil {
		t.Fatal(err)
	}
	<-started
	s.mu.RLock()
	got := s.tasks[0]
	s.mu.RUnlock()
	close(release)
	if len(got.LiveOutput) > 8192 || got.OutputBytes != 18000 {
		t.Fatalf("unbounded/missing stream %d %d", len(got.LiveOutput), got.OutputBytes)
	}
}
