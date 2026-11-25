package hub

import (
	"fmt"
	"net/http"

	"github.com/racconrad/ohagents/internal/provider"
)

// handleAgentAttach validates an agent and returns the shell command to attach interactively in any terminal.
func (s *Server) handleAgentAttach(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	var req struct {
		AgentID string `json:"agent_id"`
		Resume  bool   `json:"resume"`
	}
	if !decode(w, r, &req) {
		return
	}
	s.mu.RLock()
	a, ok := s.agent(req.AgentID)
	cwd := s.workspace(a)
	s.mu.RUnlock()
	if !ok || !a.IsEnabled() {
		http.Error(w, "agent unavailable", http.StatusNotFound)
		return
	}
	if _, _, err := provider.AttachInvocation(a, a.Model, req.Resume); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	cmd := fmt.Sprintf("ohagents attach %s --hub %s", a.ID, s.hubURL())
	if req.Resume {
		cmd += " --continue"
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"status":  "command",
		"command": cmd,
		"cwd":     cwd,
	})
}

func (s *Server) hubURL() string {
	addr := s.cfg.Hub.Listen
	if addr == "" {
		addr = "127.0.0.1:9099"
	}
	return "http://" + addr
}
