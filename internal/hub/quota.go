package hub

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/usage"
)

type quotaBlockedError struct {
	reason string
}

func (e quotaBlockedError) Error() string {
	return "weekly quota reserve: " + e.reason
}

func isQuotaBlocked(err error) bool {
	var qe quotaBlockedError
	return errors.As(err, &qe)
}

func quotaReasonText(err error) string {
	var qe quotaBlockedError
	if errors.As(err, &qe) {
		return qe.Error()
	}
	return err.Error()
}

// quotaBlockedReason checks whether agent a is blocked by weekly quota for taskID.
// Returns a non-empty reason string if blocked, or "" if allowed. Caller holds s.mu.
func (s *Server) quotaBlockedReason(a config.AgentConfig, taskID string) string {
	if s.cfg == nil || !s.cfg.WeeklyQuota.Protects(a.App) {
		return ""
	}
	if w := s.fullWindow(a.App); w != nil {
		return fmt.Sprintf("%s weekly window is exhausted (100%%; resets %s)", a.App, w.ResetsAt.Format(time.RFC3339))
	}
	canon, _ := config.CanonicalProvider(a.App)
	// Check if this task already has an explicit in-memory approval for this provider
	if taskID != "" && s.quotaApprovals != nil && s.quotaApprovals[taskID] == canon {
		return ""
	}

	// Fetch telemetry from cache without hitting network under lock
	snaps := s.usage.Get([]string{canon})
	var snap usage.Snapshot
	for _, sn := range snaps {
		if sn.Provider == canon {
			snap = sn
			break
		}
	}
	if snap.Provider == "" {
		for _, sn := range snaps {
			if strings.EqualFold(sn.Provider, a.App) {
				snap = sn
				break
			}
		}
	}
	if snap.Provider == "" {
		if cached, ok := s.usage.SnapshotFor(canon); ok {
			snap = cached
		} else if cached, ok := s.usage.SnapshotFor(a.App); ok {
			snap = cached
		}
	}

	threshold := s.cfg.WeeklyQuota.EffectiveMinRemainingPct()
	eval := snap.EvaluateWeeklyQuota(threshold, 15*time.Minute)
	switch eval.State {
	case usage.WeeklyQuotaOK:
		return ""
	case usage.WeeklyQuotaBlocked:
		return fmt.Sprintf("%s remaining %.1f%% < %.1f%% (approval required: ohagents quota approve %s)", a.App, eval.RemainingPct, threshold, taskIDPlaceholder(taskID))
	case usage.WeeklyQuotaUnknown:
		return fmt.Sprintf("%s weekly quota unknown (%s; approval required: ohagents quota approve %s)", a.App, eval.Reason, taskIDPlaceholder(taskID))
	}
	return ""
}

func (s *Server) anyQuotaBlockedReason() string {
	if s.cfg == nil || !s.cfg.WeeklyQuota.Enabled {
		return ""
	}
	for _, a := range s.cfg.Agents {
		if a.Role == "worker" && a.IsEnabled() && s.cfg.WeeklyQuota.Protects(a.App) {
			if why := s.quotaBlockedReason(a, ""); why != "" {
				return why
			}
		}
	}
	return ""
}

func taskIDPlaceholder(taskID string) string {
	if taskID != "" {
		return taskID
	}
	return "<task-id>"
}

type QuotaApproveRequest struct {
	TaskID string `json:"task_id"`
	Token  string `json:"token"`
}

// handleQuotaApprove grants a one-time quota exception to a queued task.
// Strictly loopback-only and constant-time compared against the configured SHA-256 token digest.
func (s *Server) handleQuotaApprove(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		http.Error(w, "loopback only", http.StatusForbidden)
		return
	}

	var req QuotaApproveRequest
	if !decode(w, r, &req) {
		return
	}
	req.TaskID = strings.TrimSpace(req.TaskID)
	req.Token = strings.TrimSpace(req.Token)
	if req.TaskID == "" || req.Token == "" {
		http.Error(w, "task_id and token are required", http.StatusBadRequest)
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.cfg == nil || s.cfg.WeeklyQuota.ApprovalTokenHash == "" {
		http.Error(w, "quota approval token not configured in hub config", http.StatusForbidden)
		return
	}

	tokenSum := sha256.Sum256([]byte(req.Token))
	expectedBytes, err := hex.DecodeString(s.cfg.WeeklyQuota.ApprovalTokenHash)
	if err != nil || len(expectedBytes) != 32 || subtle.ConstantTimeCompare(tokenSum[:], expectedBytes) != 1 {
		http.Error(w, "invalid approval token", http.StatusUnauthorized)
		return
	}

	rec := s.taskRecord(req.TaskID)
	if rec == nil {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}
	if rec.Status != "queued" {
		http.Error(w, "task is not waiting in queue (status: "+rec.Status+")", http.StatusConflict)
		return
	}

	inQueue := false
	var candidateReq DelegateRequest
	for _, qr := range s.queue {
		if qr.taskID == req.TaskID {
			inQueue = true
			candidateReq = qr
			break
		}
	}
	if !inQueue {
		http.Error(w, "task is not in active queue", http.StatusConflict)
		return
	}

	targetID := s.resolveAgentID(rec.To)
	if targetID == "" {
		targetID = s.resolveAgentID(candidateReq.To)
	}
	a, ok := s.agent(targetID)
	if !ok {
		for _, ag := range s.cfg.Agents {
			if ag.Role == "worker" && s.cfg.WeeklyQuota.Protects(ag.App) {
				a = ag
				ok = true
				break
			}
		}
	}
	if !ok {
		http.Error(w, "candidate agent not found", http.StatusNotFound)
		return
	}

	if !s.cfg.WeeklyQuota.Protects(a.App) {
		http.Error(w, "provider "+a.App+" is not protected by weekly quota", http.StatusConflict)
		return
	}

	// Refuse approval if provider is truly hard-limited (100% full) or needs human
	if s.fullWindow(a.App) != nil || s.unavailableReason(a) != "" {
		http.Error(w, "provider hard limit or cooldown cannot be bypassed", http.StatusConflict)
		return
	}

	canon, _ := config.CanonicalProvider(a.App)
	if s.quotaApprovals == nil {
		s.quotaApprovals = make(map[string]string)
	}
	s.quotaApprovals[req.TaskID] = canon
	s.drainQueue()

	writeJSON(w, http.StatusOK, map[string]string{
		"status":   "approved",
		"task_id":  req.TaskID,
		"provider": canon,
	})
}
