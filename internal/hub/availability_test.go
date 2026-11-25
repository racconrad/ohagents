package hub

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/provider"
)

func TestClassifyFailure(t *testing.T) {
	cases := map[string]failureKind{
		"Claude usage limit reached; resets 5pm": failQuota,
		"HTTP 429 Too Many Requests":             failQuota,
		"Not logged in. Please run /login":       failHuman,
		"provider idle: no output for 5m":        failOther,
		"connection reset by peer":               failTransient,
		"syntax error in main.go":                failOther,
	}
	for text, want := range cases {
		if got := classifyFailure(text); got != want {
			t.Errorf("classifyFailure(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestQuotaFailureContinuesOnAnotherAgent(t *testing.T) {
	var mu sync.Mutex
	var prompts []string
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		mu.Lock()
		prompts = append(prompts, req.Agent.ID+": "+req.Prompt)
		mu.Unlock()
		if req.Agent.ID == "codex" {
			return provider.Result{Output: "edited a.go"}, errors.New("usage limit reached")
		}
		return provider.Result{Output: "finished"}, nil
	})
	rec, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "refactor a.go"})
	if err != nil {
		t.Fatal(err)
	}
	waitTask(t, s, rec.ID)
	next := waitOtherTask(t, s, rec.ID)
	if next.To == "codex" || next.Status != "completed" {
		t.Fatalf("expected another agent to finish, got %+v", next)
	}
	mu.Lock()
	last := prompts[len(prompts)-1]
	mu.Unlock()
	if !strings.Contains(last, "taking over") || !strings.Contains(last, "edited a.go") {
		t.Fatalf("handoff prompt lacks context: %s", last)
	}
	s.mu.Lock()
	st := s.agentStates["codex"]
	status, reason := st.Status, s.unavailableReason(s.cfg.Agents[1])
	s.mu.Unlock()
	if status != statusLimited || reason == "" {
		t.Fatalf("codex should be limited, got %s %q", status, reason)
	}
}

func TestLimitedAgentRecoversAfterCooldown(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{}, nil
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.agentStates["codex"]
	st.Status, st.AvailableAt = statusLimited, time.Now().Add(-time.Second)
	if why := s.unavailableReason(s.cfg.Agents[1]); why != "" || st.Status != "IDLE" {
		t.Fatalf("limit should lift, got %q %s", why, st.Status)
	}
	st.Status = statusNeedsHuman
	if s.unavailableReason(s.cfg.Agents[1]) == "" {
		t.Fatal("an agent that needs a person must stay unavailable")
	}
}

func waitOtherTask(t *testing.T, s *Server, skip string) TaskRecord {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		s.mu.RLock()
		for _, r := range s.tasks {
			if r.ID != skip && r.Status == "completed" {
				s.mu.RUnlock()
				return r
			}
		}
		s.mu.RUnlock()
		select {
		case <-deadline:
			t.Fatal("no failover task finished")
		case <-time.After(time.Millisecond):
		}
	}
}
