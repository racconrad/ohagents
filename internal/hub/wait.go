package hub

import (
	"net/http"
	"strconv"
	"time"
)

const (
	defaultWait = 10 * time.Minute
	maxWait     = 16 * time.Minute // a task is cancelled after 15 minutes anyway
)

// handleTaskWait holds the request until the task ends or the wait runs out, so a delegating agent can read the result.
// 200 carries a finished task, 202 a task that is still running, 404 an unknown id.
func (s *Server) handleTaskWait(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	wait := defaultWait
	if secs, err := strconv.Atoi(r.URL.Query().Get("timeout")); err == nil && secs > 0 {
		wait = min(time.Duration(secs)*time.Second, maxWait)
	}
	// The server-wide WriteTimeout is shorter than a wait and would drop the reply.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(wait + 10*time.Second))
	full := r.URL.Query().Get("full") == "1"
	deadline := time.NewTimer(wait)
	defer deadline.Stop()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		rec, done := s.task(id)
		if rec.ID == "" {
			http.Error(w, "unknown task", http.StatusNotFound)
			return
		}
		status := http.StatusAccepted
		if done {
			status = http.StatusOK
		}
		if done || !s.waiting(r, deadline, ticker) {
			if !full {
				rec.Output, rec.Stdout, rec.Stderr = clipOutput(rec.Output), "", ""
			}
			rec.LiveOutput = ""
			writeJSON(w, status, rec)
			return
		}
	}
}

// waiting blocks until the next poll and reports false once the wait is over or the caller left.
func (s *Server) waiting(r *http.Request, deadline *time.Timer, ticker *time.Ticker) bool {
	select {
	case <-r.Context().Done():
		return false
	case <-s.ctx.Done():
		return false
	case <-deadline.C:
		return false
	case <-ticker.C:
		return true
	}
}
