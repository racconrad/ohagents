package hub

import (
	"net/http"
	"strconv"
	"time"
)

const (
	defaultPeekWindow = 10 * time.Second
	maxPeekWindow     = 60 * time.Second
)

// TaskPeek is what a running task is doing: the current step and the recent tool calls, never raw output.
type TaskPeek struct {
	TaskID         string          `json:"task_id"`
	Status         string          `json:"status"`
	Agent          string          `json:"agent"`
	ProcessState   string          `json:"process_state"`
	LastActivityAt time.Time       `json:"last_activity_at,omitzero"`
	Current        *ActivityEntry  `json:"current,omitempty"`
	Recent         []ActivityEntry `json:"recent,omitempty"` // steps started inside the window, newest last
}

func (s *Server) handleTaskPeek(w http.ResponseWriter, r *http.Request) {
	window := defaultPeekWindow
	if secs, err := strconv.Atoi(r.URL.Query().Get("window")); err == nil && secs > 0 {
		window = min(time.Duration(secs)*time.Second, maxPeekWindow)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec := s.taskRecord(r.URL.Query().Get("id"))
	if rec == nil {
		http.Error(w, "task not found", http.StatusNotFound)
		return
	}
	peek := TaskPeek{TaskID: rec.ID, Status: rec.Status, Agent: rec.To, ProcessState: rec.ProcessState, LastActivityAt: rec.LastActivityAt}
	// The agent's activity belongs to this task only while the task is the one it runs.
	if st := s.agentStates[rec.To]; rec.Status == "running" && st != nil && st.ActiveTaskID == rec.ID {
		act := st.Activity.snapshot(st.Status)
		peek.Current = &ActivityEntry{Kind: act.Kind, Label: act.Label, At: act.Since}
		cutoff := time.Now().Add(-window)
		for _, e := range act.Recent {
			if !e.At.Before(cutoff) {
				peek.Recent = append(peek.Recent, e)
			}
		}
	}
	writeJSON(w, http.StatusOK, peek)
}

// CleanupResult reports the finished tasks dropped from memory and what happened to their worktrees.
type CleanupResult struct {
	Removed       []string          `json:"removed"`
	WorktreesGone []string          `json:"worktrees_removed,omitempty"`
	WorktreesKept map[string]string `json:"worktrees_kept,omitempty"` // path -> why it stays
}

func (s *Server) handleTasksCleanup(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	s.mu.Lock()
	res := CleanupResult{Removed: []string{}}
	kept := make([]TaskRecord, 0, len(s.tasks)) // a new array: lastFailedTask may point into the old one
	trees := map[string]string{}
	for _, t := range s.tasks {
		switch t.Status {
		case "completed", "failed", "canceled":
			res.Removed = append(res.Removed, t.ID)
			if t.Worktree != "" {
				trees[t.Worktree] = t.WorktreeBranch
			}
		default:
			kept = append(kept, t)
		}
	}
	for _, t := range kept { // a failover or queued task may still use the same worktree
		delete(trees, t.Worktree)
	}
	for _, req := range s.queue {
		delete(trees, req.worktree)
	}
	s.tasks = kept
	s.markDirty()
	s.mu.Unlock()
	for path, branch := range trees {
		if err := removeWorktree(path, branch); err != nil {
			if res.WorktreesKept == nil {
				res.WorktreesKept = map[string]string{}
			}
			res.WorktreesKept[path] = err.Error()
			continue
		}
		res.WorktreesGone = append(res.WorktreesGone, path)
	}
	writeJSON(w, http.StatusOK, res)
}
