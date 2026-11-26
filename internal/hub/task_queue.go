package hub

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// DispatchQueued starts the task like Dispatch. With req.Queue set, a task that only waits for busy agents
// or the concurrency cap is queued under a record the caller can poll, wait on, or cancel.
func (s *Server) DispatchQueued(ctx context.Context, req DelegateRequest) (*TaskRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, err := s.dispatchLocked(req)
	if !req.Queue || (!errors.Is(err, errBusy) && !isQuotaBlocked(err)) {
		return rec, err
	}
	if len(s.queue) >= maxQueue {
		return nil, fmt.Errorf("queue is full (%d tasks waiting)", maxQueue)
	}
	why := strings.TrimPrefix(err.Error(), "busy: ")
	record := TaskRecord{ID: newTaskID(), Kind: "task", From: req.From, To: s.resolveAgentID(req.To), Task: strings.TrimSpace(req.Task), Model: req.Model, Effort: req.Effort, Status: "queued", ProcessState: "queued", CreatedAt: time.Now(), RoutingReason: "queued: " + why, Worktree: req.worktree, WorktreeBranch: req.branch}
	req.taskID = record.ID
	s.tasks = append(s.tasks, record)
	s.queue = append(s.queue, req)
	s.markDirty()
	s.message("orchestrator", s.activeLeaderID, fmt.Sprintf("Queued %s (%d waiting): %s", record.ID, len(s.queue), why))
	return &record, nil
}

// cancelQueuedTask drops a queued task by its record id. Caller holds s.mu.
func (s *Server) cancelQueuedTask(id string) bool {
	if s.quotaApprovals != nil {
		delete(s.quotaApprovals, id)
	}
	for i, req := range s.queue {
		if req.taskID == id {
			return s.cancelQueued(i)
		}
	}
	return false
}

// finishQueued ends the record of a queued task that will never start. Caller holds s.mu.
func (s *Server) finishQueued(id, status, reason string) {
	r := s.taskRecord(id)
	if id == "" || r == nil || r.Status != "queued" {
		return
	}
	r.Status, r.Error, r.ProcessState, r.CompletedAt, r.Canceled = status, reason, "never started", time.Now(), status == "canceled"
}
