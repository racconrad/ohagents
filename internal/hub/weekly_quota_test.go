package hub

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
	"github.com/racconrad/ohagents/internal/usage"
)

func TestWeeklyQuotaBlocksDirectDispatchBelowThreshold(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{Output: "done"}, nil
	})
	s.cfg.WeeklyQuota = config.WeeklyQuotaConfig{
		Enabled:   true,
		Providers: []string{"claude"},
	}
	// 90.1% used -> 9.9% remaining < 10.0% threshold
	s.usage.SetSnapshot("claude", usage.Snapshot{
		Provider:  "claude",
		FetchedAt: time.Now(),
		Windows: []usage.Window{
			{Label: "7d", Percent: 90.1, Weekly: true},
		},
	})

	// Dispatch to claude with queue: false should fail with quota error
	_, err := s.Dispatch(context.Background(), DelegateRequest{To: "leader", Task: "check quota"})
	if err == nil {
		t.Fatal("expected quota blocked error, got nil")
	}
	if !strings.Contains(err.Error(), "weekly quota") {
		t.Fatalf("expected error mentioning weekly quota, got %v", err)
	}

	// DispatchQueued should queue it under a stable ID and status "queued"
	rec, err := s.DispatchQueued(context.Background(), DelegateRequest{To: "leader", Task: "check quota", Queue: true})
	if err != nil {
		t.Fatalf("expected queued record, got error: %v", err)
	}
	if rec.Status != "queued" {
		t.Fatalf("expected status queued, got %s", rec.Status)
	}
	if !strings.Contains(rec.RoutingReason, "weekly quota") {
		t.Fatalf("expected routing reason mentioning weekly quota, got %q", rec.RoutingReason)
	}
}

func TestWeeklyQuotaAllowsAtExactlyThreshold(t *testing.T) {
	ran := false
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		ran = true
		return provider.Result{Output: "done"}, nil
	})
	s.cfg.WeeklyQuota = config.WeeklyQuotaConfig{
		Enabled:   true,
		Providers: []string{"claude"},
	}
	// 90.0% used -> exactly 10.0% remaining == 10.0% threshold -> allowed
	s.usage.SetSnapshot("claude", usage.Snapshot{
		Provider:  "claude",
		FetchedAt: time.Now(),
		Windows: []usage.Window{
			{Label: "7d", Percent: 90.0, Weekly: true},
		},
	})

	rec, err := s.Dispatch(context.Background(), DelegateRequest{To: "leader", Task: "run exactly at threshold", planOnly: true, kind: "chat"})
	if err != nil {
		t.Fatalf("expected allow at exactly threshold, got error: %v", err)
	}
	waitTask(t, s, rec.ID)
	if !ran {
		t.Fatal("task did not run")
	}
}

func TestWeeklyQuotaUnknownDurationBlocks(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{Output: "done"}, nil
	})
	s.cfg.WeeklyQuota = config.WeeklyQuotaConfig{
		Enabled:   true,
		Providers: []string{"agy"},
	}
	// Agy has non-weekly duration buckets (unknown duration)
	s.usage.SetSnapshot("agy", usage.Snapshot{
		Provider:  "agy",
		FetchedAt: time.Now(),
		Windows: []usage.Window{
			{Label: "gemini-flash", Percent: 10.0, Weekly: false},
		},
	})

	_, err := s.Dispatch(context.Background(), DelegateRequest{To: "agy", Task: "inspect agy"})
	if err == nil {
		t.Fatal("expected error due to unknown weekly quota duration, got nil")
	}
	if !strings.Contains(err.Error(), "weekly quota") {
		t.Fatalf("expected weekly quota unknown error, got %v", err)
	}
}

func TestWeeklyQuotaAutomaticRoutingSkipsBlockedProvider(t *testing.T) {
	chosenAgent := ""
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		chosenAgent = req.Agent.ID
		return provider.Result{Output: "done"}, nil
	})
	s.cfg.WeeklyQuota = config.WeeklyQuotaConfig{
		Enabled:   true,
		Providers: []string{"claude", "agy"},
	}
	// Claude is below threshold
	s.usage.SetSnapshot("claude", usage.Snapshot{
		Provider:  "claude",
		FetchedAt: time.Now(),
		Windows: []usage.Window{
			{Label: "7d", Percent: 95.0, Weekly: true},
		},
	})
	// Agy has unknown duration
	s.usage.SetSnapshot("agy", usage.Snapshot{
		Provider:  "agy",
		FetchedAt: time.Now(),
		Windows: []usage.Window{
			{Label: "flash", Percent: 10.0, Weekly: false},
		},
	})
	// Codex is free and not protected by weekly quota
	rec, err := s.Dispatch(context.Background(), DelegateRequest{Task: "fix typo in code"})
	if err != nil {
		t.Fatalf("expected auto-routing to succeed to eligible worker, got %v", err)
	}
	waitTask(t, s, rec.ID)
	if chosenAgent != "codex" {
		t.Fatalf("expected task to route to codex, got %q", chosenAgent)
	}
}

func TestWeeklyQuotaQueuePreventsMonopolization(t *testing.T) {
	codexRan := false
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		if req.Agent.ID == "codex" {
			codexRan = true
		}
		return provider.Result{Output: "done"}, nil
	})
	s.cfg.WeeklyQuota = config.WeeklyQuotaConfig{
		Enabled:   true,
		Providers: []string{"claude"},
	}
	// Claude blocked
	s.usage.SetSnapshot("claude", usage.Snapshot{
		Provider:  "claude",
		FetchedAt: time.Now(),
		Windows: []usage.Window{
			{Label: "7d", Percent: 95.0, Weekly: true},
		},
	})

	// 1. Queue a task for Claude (blocked)
	qRec1, err := s.DispatchQueued(context.Background(), DelegateRequest{To: "leader", Task: "task for claude", Queue: true})
	if err != nil || qRec1.Status != "queued" {
		t.Fatalf("expected task 1 to be queued, got err=%v rec=%+v", err, qRec1)
	}

	// 2. Dispatch a task for Codex (unaffected worker)
	rec2, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "task for codex"})
	if err != nil {
		t.Fatalf("expected codex task to dispatch, got %v", err)
	}
	waitTask(t, s, rec2.ID)
	if !codexRan {
		t.Fatal("codex task did not run")
	}

	// 3. Verify task 1 is still queued with its stable ID, not dropped or lost
	s.mu.Lock()
	queuedCount := len(s.queue)
	recCheck := s.taskRecord(qRec1.ID)
	s.mu.Unlock()
	if queuedCount != 1 {
		t.Fatalf("expected 1 task in queue, got %d", queuedCount)
	}
	if recCheck == nil || recCheck.Status != "queued" {
		t.Fatalf("expected task 1 to remain in status queued, got %+v", recCheck)
	}

	// 4. Now unblock Claude by updating telemetry to above threshold
	s.usage.SetSnapshot("claude", usage.Snapshot{
		Provider:  "claude",
		FetchedAt: time.Now(),
		Windows: []usage.Window{
			{Label: "7d", Percent: 50.0, Weekly: true}, // 50% remaining >= 10%
		},
	})

	s.mu.Lock()
	s.drainQueue()
	s.mu.Unlock()

	waitTask(t, s, qRec1.ID)
	s.mu.Lock()
	recFinal := s.taskRecord(qRec1.ID)
	s.mu.Unlock()
	if recFinal.Status != "completed" {
		t.Fatalf("expected queued task to complete after telemetry refresh, got %s", recFinal.Status)
	}
}
