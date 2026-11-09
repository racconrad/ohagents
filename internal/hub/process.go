package hub

import (
	"context"
	"fmt"
	"github.com/racconrad/ohagents/internal/provider"
	"net/http"
	"regexp"
	"time"
	"unicode/utf8"
)

func (s *Server) progress(index int, id string, p provider.Progress) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record := &s.tasks[index]
	if record.Status != "running" {
		return
	}
	st := s.agentStates[id]
	at := p.At
	if at.IsZero() {
		at = time.Now()
	}
	st.Activity.track(p, at)
	if p.PID > 0 {
		record.PID = p.PID
		st.PID = p.PID
	}
	if p.State == "running" || p.State == "exited" {
		record.ProcessState = p.State
		st.ProcessState = p.State
	}
	if record.Canceled {
		record.ProcessState = "stopping"
		st.ProcessState = "stopping"
	}
	if p.State == "running" || p.State == "output" {
		record.LastActivityAt = at
		st.LastActivityAt = at
	}
	if p.Text != "" && p.Stream != "stderr" {
		s.stream.publish(StreamEvent{TaskID: record.ID, AgentID: id, Text: p.Text})
	}
	if p.Text != "" {
		record.OutputBytes += int64(len(p.Text))
		st.OutputBytes = record.OutputBytes
		record.LiveOutput += p.Text
		if len(record.LiveOutput) > 8192 {
			tail := record.LiveOutput[len(record.LiveOutput)-8192:]
			for len(tail) > 0 && !utf8.RuneStart(tail[0]) {
				tail = tail[1:]
			}
			record.LiveOutput = tail
		}
	}
}
func (s *Server) cancelTask(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cancel, ok := s.runs[id]
	if !ok {
		return fmt.Errorf("task is not running")
	}
	for i := range s.tasks {
		if s.tasks[i].ID == id {
			s.tasks[i].Canceled = true
			s.tasks[i].ProcessState = "stopping"
			s.agentStates[s.tasks[i].To].ProcessState = "stopping"
			break
		}
	}
	cancel()
	return nil
}
func (s *Server) handleTaskCancel(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	var req struct {
		TaskID string `json:"task_id"`
	}
	if !decode(w, r, &req) {
		return
	}
	if err := s.cancelTask(req.TaskID); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"status": "cancel_requested"})
}
func (s *Server) handleAgentFocus(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	var req struct {
		AgentID string `json:"agent_id"`
	}
	if !decode(w, r, &req) {
		return
	}
	s.mu.RLock()
	a, ok := s.agent(req.AgentID)
	s.mu.RUnlock()
	if !ok || !a.IsEnabled() {
		http.Error(w, "agent unavailable", http.StatusNotFound)
		return
	}
	if !regexp.MustCompile(`^[a-zA-Z0-9_-]+$`).MatchString(a.ID) {
		http.Error(w, "agent id cannot safely match a terminal pane", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := s.focus(ctx, a.ID); err != nil {
		http.Error(w, fmt.Sprintf("Monitor pane unavailable; run `kagents watch --agent %s --hub %s` in a terminal, or use `kagents panels` for Kitty panes.", a.ID, s.hubURL()), http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"focused_agent": req.AgentID})
}
