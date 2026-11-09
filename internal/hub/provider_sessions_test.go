package hub

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/racconrad/ohagents/internal/provider"
)

type sessionRuns struct {
	got  []string // session id each run was asked to resume
	fail map[string]bool
}

// sessionServer fakes a provider that numbers its sessions and fails resumes of ids listed in fail.
func sessionServer(t *testing.T) (*Server, *sessionRuns) {
	t.Helper()
	runs := &sessionRuns{fail: map[string]bool{}}
	s := executionServer(t, func(_ context.Context, r provider.Request) (provider.Result, error) {
		runs.got = append(runs.got, r.SessionID)
		if runs.fail[r.SessionID] {
			return provider.Result{}, errors.New("no conversation found")
		}
		return provider.Result{Output: "ok", SessionID: "s" + string(rune('0'+len(runs.got)))}, nil
	})
	return s, runs
}

func runOnce(t *testing.T, s *Server, req DelegateRequest) {
	t.Helper()
	req.From = "leader"
	if req.To == "" {
		req.To = "leader"
	}
	rec, err := s.Dispatch(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	waitTask(t, s, rec.ID)
}

func leaderModels(s *Server) (string, string) {
	m := s.cfg.Agents[0].Models
	return m[0].ID, m[1].ID
}

func TestChatResumesTheStoredProviderSession(t *testing.T) {
	s, runs := sessionServer(t)
	model, _ := leaderModels(s)
	chat := DelegateRequest{Task: "hi", Model: model, planOnly: true, kind: "chat"}
	runOnce(t, s, chat)
	runOnce(t, s, chat)
	if runs.got[0] != "" || runs.got[1] != "s1" {
		t.Fatalf("second chat must resume the first session: %q", runs.got)
	}
}

func TestTaskAndChatKeepSeparateSessionsAndPlanningNone(t *testing.T) {
	s, runs := sessionServer(t)
	model, _ := leaderModels(s)
	runOnce(t, s, DelegateRequest{Task: "hi", Model: model, planOnly: true, kind: "chat"})
	runOnce(t, s, DelegateRequest{To: "codex", Task: "fix typo"})
	runOnce(t, s, DelegateRequest{Task: "plan", Model: model, planOnly: true, kind: "planning"})
	runOnce(t, s, DelegateRequest{To: "codex", Task: "fix typo"})
	if runs.got[1] != "" || runs.got[2] != "" || runs.got[3] != "s2" {
		t.Fatalf("scopes mixed: %q", runs.got)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.sessions.byKey) != 2 {
		t.Fatalf("planning must not store a session: %+v", s.sessions.byKey)
	}
}

func TestSessionDroppedOnModelOrWorkspaceChange(t *testing.T) {
	s, runs := sessionServer(t)
	first, second := leaderModels(s)
	chat := DelegateRequest{Task: "hi", planOnly: true, kind: "chat"}
	chat.Model = first
	runOnce(t, s, chat)
	chat.Model = second
	runOnce(t, s, chat)
	chat.Model = second
	s.cfg.Agents[0].Worktree = t.TempDir()
	runOnce(t, s, chat)
	runOnce(t, s, chat)
	if runs.got[1] != "" || runs.got[2] != "" || runs.got[3] != "s3" {
		t.Fatalf("stale session reused: %q", runs.got)
	}
}

func TestFailedResumeFallsBackToOneFreshRun(t *testing.T) {
	s, runs := sessionServer(t)
	model, _ := leaderModels(s)
	chat := DelegateRequest{Task: "hi", Model: model, planOnly: true, kind: "chat"}
	runOnce(t, s, chat)
	runs.fail["s1"] = true
	runOnce(t, s, chat)
	runOnce(t, s, chat)
	if len(runs.got) != 4 || runs.got[1] != "s1" || runs.got[2] != "" || runs.got[3] != "s3" {
		t.Fatalf("fallback wrong: %q", runs.got)
	}
}

func TestSessionsSurviveRestartAndClear(t *testing.T) {
	s, _ := sessionServer(t)
	model, _ := leaderModels(s)
	runOnce(t, s, DelegateRequest{Task: "hi", Model: model, planOnly: true, kind: "chat"})
	root := s.cfg.Project.Root

	restarted := NewServer(s.cfg)
	t.Cleanup(func() { restarted.Shutdown(context.Background()) })
	restarted.mu.RLock()
	got := restarted.sessions.byKey["leader/chat"].ID
	restarted.mu.RUnlock()
	if got != "s1" {
		t.Fatalf("session not restored from disk: %q", got)
	}

	restarted.clearSession()
	if _, err := os.Stat(providerSessionsPath(root)); !os.IsNotExist(err) {
		t.Fatalf("sessions file survived /clear: %v", err)
	}
	restarted.mu.RLock()
	defer restarted.mu.RUnlock()
	if len(restarted.sessions.byKey) != 0 {
		t.Fatalf("sessions survived /clear: %+v", restarted.sessions.byKey)
	}
}
