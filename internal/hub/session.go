package hub

import (
	"net/http"
	"time"
)

// leaseTTL is how long an interactive session counts as open without a heartbeat, so a killed terminal frees the agent.
const leaseTTL = 15 * time.Second

func (s *Server) attachedActive(id string) bool {
	until, ok := s.attached[id]
	return ok && time.Now().Before(until)
}

// handleAgentSession records that a person is using an agent's own CLI. While the lease lives the agent takes no
// tasks and its folder is locked, exactly as for a running task.
func (s *Server) handleAgentSession(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	var req struct {
		AgentID string `json:"agent_id"`
		Action  string `json:"action"` // start, beat or end
	}
	if !decode(w, r, &req) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.agent(req.AgentID)
	if !ok || !a.IsEnabled() {
		http.Error(w, "agent unavailable", http.StatusNotFound)
		return
	}
	warning := ""
	switch req.Action {
	case "start":
		if why := s.busyReason(a, false); why != "" {
			warning = why + "; edits may collide"
		}
		s.attached[a.ID] = time.Now().Add(leaseTTL)
		s.message("system", a.ID, "Opened "+a.ID+" in its own CLI; the hub will not give it tasks until you close it.")
	case "beat":
		s.attached[a.ID] = time.Now().Add(leaseTTL)
	case "end":
		delete(s.attached, a.ID)
		s.message("system", a.ID, "Closed the CLI of "+a.ID+"; it can take tasks again.")
		s.drainQueue()
	default:
		http.Error(w, "action must be start, beat or end", http.StatusBadRequest)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": req.Action, "warning": warning})
}
