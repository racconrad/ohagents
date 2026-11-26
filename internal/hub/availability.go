package hub

import (
	"fmt"
	"strings"
	"time"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/usage"
)

const (
	statusLimited    = "LIMITED"     // quota or rate limit; recovers on its own after a cooldown
	statusNeedsHuman = "NEEDS_HUMAN" // login, permission or interactive prompt; recovers via /reactivate

	limitCooldown = 15 * time.Minute
	maxFailovers  = 2
)

type failureKind int

const (
	failOther failureKind = iota
	failTransient
	failQuota
	failHuman
)

var quotaMarkers = []string{"usage limit", "quota", "limit reached", "rate limit", "429", "too many requests", "out of credits", "credit balance", "insufficient_quota", "resource_exhausted", "resource exhausted"}

var humanMarkers = []string{"not logged in", "please log in", "login required", "/login", "unauthorized", "401", "invalid api key", "authentication", "permission denied", "requires approval", "approval required", "waiting for input", "trust this folder"}

// classifyFailure decides whether another agent can take over and what the failed agent's state becomes.
func classifyFailure(text string) failureKind {
	lower := strings.ToLower(text)
	switch {
	case containsAny(lower, quotaMarkers):
		return failQuota
	case containsAny(lower, humanMarkers):
		return failHuman
	case strings.Contains(lower, "provider idle"):
		return failOther // a hung run may still be editing; never replay it
	case transientError(lower):
		return failTransient
	}
	return failOther
}

func containsAny(text string, markers []string) bool {
	for _, m := range markers {
		if strings.Contains(text, m) {
			return true
		}
	}
	return false
}

// markFailure records why an agent cannot take work. The caller holds s.mu.
func (s *Server) markFailure(a config.AgentConfig, kind failureKind, reason string) {
	st := s.agentStates[a.ID]
	if st == nil {
		return
	}
	switch kind {
	case failQuota:
		st.Status, st.Unavailable, st.AvailableAt = statusLimited, clipTask(reason), s.limitResetAt(a.App)
	case failHuman:
		st.Status, st.Unavailable, st.AvailableAt = statusNeedsHuman, clipTask(reason), time.Time{}
	}
}

// limitResetAt uses the provider's own reset time when its usage window is full.
func (s *Server) limitResetAt(app string) time.Time {
	until := time.Now().Add(limitCooldown)
	if w := s.fullWindow(app); w != nil {
		until = w.ResetsAt
	}
	return until
}

// unavailableReason is empty when the agent can take new work. It also lifts an expired limit. The caller holds s.mu.
func (s *Server) unavailableReason(a config.AgentConfig) string {
	st := s.agentStates[a.ID]
	if st == nil {
		return ""
	}
	switch st.Status {
	case statusNeedsHuman:
		return "needs you: " + st.Unavailable
	case statusLimited:
		if time.Now().Before(st.AvailableAt) {
			return "limited until " + st.AvailableAt.Format("15:04")
		}
		st.Status, st.Unavailable, st.AvailableAt = "IDLE", "", time.Time{}
	}
	if w := s.fullWindow(a.App); w != nil {
		return fmt.Sprintf("%s usage at %.0f%% until %s", w.Label, w.Percent, w.ResetsAt.Format("15:04"))
	}
	return ""
}

// fullWindow returns the provider usage window that is exhausted now, if any.
func (s *Server) fullWindow(app string) *usage.Window {
	if s.usage == nil {
		return nil
	}
	var worst *usage.Window
	for _, snap := range s.usage.Get([]string{strings.ToLower(app)}) {
		for _, w := range snap.Windows {
			if w.Percent >= 100 && w.ResetsAt.After(time.Now()) && (worst == nil || w.ResetsAt.After(worst.ResetsAt)) {
				worst = &w
			}
		}
	}
	return worst
}

const handoffNote = "\n\nYou are taking over this task from another agent that stopped before finishing. Inspect the current state of the working directory first, keep the changes already made, and continue from where it stopped instead of starting over."

// failover continues a failed user task on another available agent. The caller holds s.mu.
func (s *Server) failover(failed TaskRecord, req DelegateRequest, kind failureKind) (*TaskRecord, error) {
	if req.internal || kind == failOther || req.attempt >= maxFailovers || s.ctx.Err() != nil {
		return nil, nil
	}
	next := req
	next.To, next.Model, next.avoid, next.attempt, next.SessionID, next.taskID = "", "", failed.To, req.attempt+1, "", "" // a session belongs to the failed provider
	if next.routingTask == "" {
		next.routingTask = req.Task // the failure note mentions @agent, which the router would read as a target
	}
	next.Task = req.Task + failureNote(failed)
	if req.kind != "chat" {
		next.Task += handoffNote
	}
	return s.dispatchLocked(next)
}
