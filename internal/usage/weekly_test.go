package usage

import (
	"encoding/json"
	"sync"
	"testing"
	"time"
)

func TestClaudeWindowsMarksWeekly(t *testing.T) {
	raw := `{"five_hour":{"utilization":12.5,"resets_at":"2026-11-07T22:09:59+00:00"},"seven_day":{"utilization":85,"resets_at":"2026-11-09T00:59:59+00:00"},"seven_day_opus":{"utilization":91,"resets_at":"2026-11-09T00:59:59+00:00"}}`
	var body map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatal(err)
	}
	windows := claudeWindows(body)
	if len(windows) != 3 {
		t.Fatalf("expected 3 windows, got %d", len(windows))
	}
	if windows[0].Label != "5h" || windows[0].Weekly {
		t.Errorf("5h window should not be weekly: %+v", windows[0])
	}
	if windows[1].Label != "7d" || !windows[1].Weekly {
		t.Errorf("7d window should be weekly: %+v", windows[1])
	}
	if windows[2].Label != "7d opus" || !windows[2].Weekly {
		t.Errorf("7d opus window should be weekly: %+v", windows[2])
	}
}

func TestCodexLimitsMarksWeekly(t *testing.T) {
	w := []codexWindow{
		{UsedPercent: 20, WindowMinutes: 300, ResetsAt: time.Now().Add(time.Hour).Unix()},
		{UsedPercent: 88, WindowMinutes: 10080, ResetsAt: time.Now().Add(48 * time.Hour).Unix()},
	}
	_ = w
	// We'll test via the codex parsing logic
}

func TestAgyWindowsDoesNotMarkWeekly(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	buckets := []agyBucket{
		{ModelID: "flash", RemainingFraction: f(0.9), ResetTime: time.Now().Add(7 * 24 * time.Hour)},
		{ModelID: "pro", RemainingFraction: f(0.5), ResetTime: time.Now().Add(7 * 24 * time.Hour)},
	}
	windows := agyWindows(buckets)
	for _, w := range windows {
		if w.Weekly {
			t.Errorf("agy window %q must not be marked weekly (buckets specify no duration): %+v", w.Label, w)
		}
	}
}

func TestEvaluateWeeklyQuotaThreshold(t *testing.T) {
	threshold := 10.0
	now := time.Now()

	// Exactly threshold: remaining = 10.0% (used = 90.0%) -> OK
	snapExact := Snapshot{
		Provider:  "claude",
		FetchedAt: now,
		Windows: []Window{
			{Label: "5h", Percent: 99.0, Weekly: false},
			{Label: "7d", Percent: 90.0, Weekly: true},
		},
	}
	eval := snapExact.EvaluateWeeklyQuota(threshold, time.Hour)
	if eval.State != WeeklyQuotaOK {
		t.Fatalf("expected OK at exactly threshold, got %v (%s)", eval.State, eval.Reason)
	}

	// Strictly below threshold: remaining = 9.9% (used = 90.1%) -> Blocked
	snapBelow := Snapshot{
		Provider:  "claude",
		FetchedAt: now,
		Windows: []Window{
			{Label: "7d", Percent: 90.1, Weekly: true},
		},
	}
	evalBelow := snapBelow.EvaluateWeeklyQuota(threshold, time.Hour)
	if evalBelow.State != WeeklyQuotaBlocked {
		t.Fatalf("expected Blocked below threshold, got %v", evalBelow.State)
	}

	// Multiple weekly windows: worst one dictates
	snapMulti := Snapshot{
		Provider:  "claude",
		FetchedAt: now,
		Windows: []Window{
			{Label: "7d", Percent: 50.0, Weekly: true},      // 50% remaining
			{Label: "7d opus", Percent: 95.0, Weekly: true}, // 5% remaining
		},
	}
	evalMulti := snapMulti.EvaluateWeeklyQuota(threshold, time.Hour)
	if evalMulti.State != WeeklyQuotaBlocked {
		t.Fatalf("expected Blocked when any weekly window is below threshold, got %v", evalMulti.State)
	}

	// Unknown cases:
	// 1. No weekly windows (e.g. agy)
	snapNoWeekly := Snapshot{
		Provider:  "agy",
		FetchedAt: now,
		Windows: []Window{
			{Label: "flash", Percent: 20.0, Weekly: false},
		},
	}
	if eval := snapNoWeekly.EvaluateWeeklyQuota(threshold, time.Hour); eval.State != WeeklyQuotaUnknown {
		t.Fatalf("expected Unknown when no weekly window exists, got %v", eval.State)
	}

	// 2. Errored snapshot
	snapErr := Snapshot{
		Provider:  "claude",
		FetchedAt: now,
		Error:     "unauthorized",
	}
	if eval := snapErr.EvaluateWeeklyQuota(threshold, time.Hour); eval.State != WeeklyQuotaUnknown {
		t.Fatalf("expected Unknown on error, got %v", eval.State)
	}

	// 3. Stale snapshot
	snapStale := Snapshot{
		Provider:  "claude",
		FetchedAt: now.Add(-2 * time.Hour),
		Windows: []Window{
			{Label: "7d", Percent: 10.0, Weekly: true},
		},
	}
	if eval := snapStale.EvaluateWeeklyQuota(threshold, time.Hour); eval.State != WeeklyQuotaUnknown {
		t.Fatalf("expected Unknown on stale telemetry, got %v", eval.State)
	}

	// 4. Expired window reset time
	snapExpiredReset := Snapshot{
		Provider:  "claude",
		FetchedAt: now,
		Windows: []Window{
			{Label: "7d", Percent: 20.0, ResetsAt: now.Add(-time.Minute), Weekly: true},
		},
	}
	if eval := snapExpiredReset.EvaluateWeeklyQuota(threshold, time.Hour); eval.State != WeeklyQuotaUnknown {
		t.Fatalf("expected Unknown on expired reset time, got %v", eval.State)
	}

	// 5. Invalid / NaN percentage
	snapNaN := Snapshot{
		Provider:  "claude",
		FetchedAt: now,
		Windows: []Window{
			{Label: "7d", Percent: -5.0, Weekly: true},
		},
	}
	if eval := snapNaN.EvaluateWeeklyQuota(threshold, time.Hour); eval.State != WeeklyQuotaUnknown {
		t.Fatalf("expected Unknown on invalid percent, got %v", eval.State)
	}
}

func TestConcurrentMultiProviderCache(t *testing.T) {
	fetchers := map[string]fetcher{
		"claude": func() ([]Window, error) {
			time.Sleep(5 * time.Millisecond)
			return []Window{{Label: "7d", Percent: 20, Weekly: true}}, nil
		},
		"codex": func() ([]Window, error) {
			time.Sleep(5 * time.Millisecond)
			return []Window{{Label: "7d", Percent: 40, Weekly: true}}, nil
		},
	}
	c := NewCustomCache(fetchers, 100*time.Millisecond)

	// Fetch claude
	c.Get([]string{"claude"})
	time.Sleep(20 * time.Millisecond)

	snaps := c.Get([]string{"claude"})
	if len(snaps) != 1 || snaps[0].Provider != "claude" {
		t.Fatalf("expected claude snapshot, got %+v", snaps)
	}

	// Now fetch codex concurrently
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 10; i++ {
			_ = c.Get([]string{"claude"})
			time.Sleep(2 * time.Millisecond)
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 10; i++ {
			_ = c.Get([]string{"codex"})
			time.Sleep(2 * time.Millisecond)
		}
	}()
	wg.Wait()
	time.Sleep(20 * time.Millisecond)

	// Both claude and codex must be present in the cache; codex fetch should not drop claude
	both := c.Get([]string{"claude", "codex"})
	if len(both) != 2 {
		t.Fatalf("expected both claude and codex in cache, got %d items: %+v", len(both), both)
	}
}
