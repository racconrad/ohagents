package hub

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/racconrad/ohagents/internal/provider"
)

// handleAgentAttach opens the agent's interactive CLI through the pane backend.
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
	cwd, source := s.workspace(a), s.cfg.Source
	s.mu.RUnlock()
	if !ok || !a.IsEnabled() {
		http.Error(w, "agent unavailable", http.StatusNotFound)
		return
	}
	if _, _, err := provider.AttachInvocation(a, a.Model, req.Resume); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	exe, err := os.Executable()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	argv := []string{exe, "attach", a.ID, "--hub", s.hubURL()}
	if source != "" {
		argv = append(argv, "--config", source)
	}
	if req.Resume {
		argv = append(argv, "--continue")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.launch(ctx, "attach: "+a.ID, cwd, argv); err != nil {
		http.Error(w, fmt.Sprintf("Agent pane unavailable (%v); run `kagents attach %s --hub %s` in a terminal.", err, a.ID, s.hubURL()), http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "attached"})
}

func (s *Server) hubURL() string {
	addr := s.cfg.Hub.Listen
	if addr == "" {
		addr = "127.0.0.1:9099"
	}
	return "http://" + addr
}
