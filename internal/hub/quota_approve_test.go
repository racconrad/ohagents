package hub

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
	"github.com/racconrad/ohagents/internal/usage"
)

func TestQuotaApproveValidationAndLifecycle(t *testing.T) {
	rawToken := "super-secret-approval-token-high-entropy"
	tokenHashBytes := sha256.Sum256([]byte(rawToken))
	tokenHashHex := hex.EncodeToString(tokenHashBytes[:])

	taskExecuted := false
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		taskExecuted = true
		return provider.Result{Output: "approved work done"}, nil
	})
	s.cfg.WeeklyQuota = config.WeeklyQuotaConfig{
		Enabled:           true,
		Providers:         []string{"claude"},
		ApprovalTokenHash: tokenHashHex,
	}
	s.usage.SetSnapshot("claude", usage.Snapshot{
		Provider:  "claude",
		FetchedAt: time.Now(),
		Windows: []usage.Window{
			{Label: "7d", Percent: 95.0, Weekly: true}, // below 10%
		},
	})

	// 1. Queue a task for Claude that is blocked on quota
	qRec, err := s.DispatchQueued(context.Background(), DelegateRequest{To: "leader", Task: "do critical work", Queue: true})
	if err != nil || qRec.Status != "queued" {
		t.Fatalf("expected queued task, got %v, status %s", err, qRec.Status)
	}

	handler := s.Handler()

	callApprove := func(remoteAddr, taskID, tok string) (int, map[string]any) {
		body, _ := json.Marshal(map[string]string{
			"task_id": taskID,
			"token":   tok,
		})
		req := httptest.NewRequest(http.MethodPost, "/quota/approve", bytes.NewReader(body))
		req.RemoteAddr = remoteAddr
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		var res map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &res)
		return w.Code, res
	}

	// Non-loopback rejected
	if code, _ := callApprove("198.51.100.1:12345", qRec.ID, rawToken); code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for non-loopback, got %d", code)
	}

	// Wrong token rejected
	if code, _ := callApprove("127.0.0.1:12345", qRec.ID, "wrong-token"); code != http.StatusUnauthorized {
		t.Fatalf("expected 401 Unauthorized for wrong token, got %d", code)
	}

	// Missing task rejected
	if code, _ := callApprove("127.0.0.1:12345", "task-does-not-exist", rawToken); code != http.StatusNotFound {
		t.Fatalf("expected 404 Not Found for missing task, got %d", code)
	}

	// Valid approval for distinct task ID succeeds
	code, resp := callApprove("127.0.0.1:12345", qRec.ID, rawToken)
	if code != http.StatusOK {
		t.Fatalf("expected 200 OK for valid approval, got %d: %+v", code, resp)
	}
	if resp["status"] != "approved" || resp["task_id"] != qRec.ID {
		t.Fatalf("unexpected approval response: %+v", resp)
	}

	// Task runs and finishes
	waitTask(t, s, qRec.ID)
	if !taskExecuted {
		t.Fatal("approved task did not execute")
	}

	// Single consumption: once started, approval cannot be reused
	if code, _ := callApprove("127.0.0.1:12345", qRec.ID, rawToken); code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when approving already-finished task, got %d", code)
	}

	// Already running or non-queued task rejected
	// Queue a second task, cancel it, then try to approve
	qRec2, _ := s.DispatchQueued(context.Background(), DelegateRequest{To: "leader", Task: "canceled work", Queue: true})
	s.mu.Lock()
	s.cancelQueuedTask(qRec2.ID)
	s.mu.Unlock()
	if code, _ := callApprove("127.0.0.1:12345", qRec2.ID, rawToken); code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when approving canceled task, got %d", code)
	}

	// Unaffected provider (codex is not in weekly quota providers) rejected
	recCodex, _ := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "unaffected work"})
	if code, _ := callApprove("127.0.0.1:12345", recCodex.ID, rawToken); code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when approving unaffected provider task, got %d", code)
	}
}

func TestQuotaApprovalCannotBypassHardLimit(t *testing.T) {
	rawToken := "approval-token-cannot-bypass-hard-limit"
	sum := sha256.Sum256([]byte(rawToken))
	hashHex := hex.EncodeToString(sum[:])

	s := executionServer(t, func(_ context.Context, _ provider.Request) (provider.Result, error) {
		return provider.Result{}, nil
	})
	s.cfg.WeeklyQuota = config.WeeklyQuotaConfig{
		Enabled:           true,
		Providers:         []string{"claude"},
		ApprovalTokenHash: hashHex,
	}
	// 100% full window -> hard limit exhausted
	s.usage.SetSnapshot("claude", usage.Snapshot{
		Provider:  "claude",
		FetchedAt: time.Now(),
		Windows: []usage.Window{
			{Label: "7d", Percent: 100.0, ResetsAt: time.Now().Add(time.Hour), Weekly: true},
		},
	})

	qRec, _ := s.DispatchQueued(context.Background(), DelegateRequest{To: "leader", Task: "hard limited task", Queue: true})

	body, _ := json.Marshal(map[string]string{
		"task_id": qRec.ID,
		"token":   rawToken,
	})
	req := httptest.NewRequest(http.MethodPost, "/quota/approve", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:12345"
	w := httptest.NewRecorder()
	s.Handler().ServeHTTP(w, req)

	// Hard limit must refuse approval (cannot be bypassed)
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict when trying to bypass true 100%% hard limit, got %d", w.Code)
	}
}

func TestQuotaApprovalCannotBypassHardLimitAfterApproval(t *testing.T) {
	rawToken := "approval-token-hard-limit-after-approval"
	sum := sha256.Sum256([]byte(rawToken))

	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		t.Fatal("hard-limited task must not execute")
		return provider.Result{}, nil
	})
	s.cfg.WeeklyQuota = config.WeeklyQuotaConfig{
		Enabled:           true,
		Providers:         []string{"claude"},
		ApprovalTokenHash: hex.EncodeToString(sum[:]),
	}
	s.usage.SetSnapshot("claude", usage.Snapshot{
		Provider:  "claude",
		FetchedAt: time.Now(),
		Windows:   []usage.Window{{Label: "7d", Percent: 95, ResetsAt: time.Now().Add(time.Hour), Weekly: true}},
	})
	queued, err := s.DispatchQueued(context.Background(), DelegateRequest{To: "leader", Task: "hold until approval", Queue: true})
	if err != nil || queued.Status != "queued" {
		t.Fatalf("expected quota-held task, record=%+v err=%v", queued, err)
	}

	// Model a concurrent usage refresh after approval but before the queued task gets a slot.
	s.quotaApprovals[queued.ID] = "claude"
	s.usage.SetSnapshot("claude", usage.Snapshot{
		Provider:  "claude",
		FetchedAt: time.Now(),
		Windows:   []usage.Window{{Label: "7d", Percent: 100, ResetsAt: time.Now().Add(time.Hour), Weekly: true}},
	})
	s.mu.Lock()
	s.drainQueue()
	record := s.taskRecord(queued.ID)
	s.mu.Unlock()
	if record == nil || record.Status != "queued" {
		t.Fatalf("approved task must remain queued after hard limit appears, got %+v", record)
	}
}
