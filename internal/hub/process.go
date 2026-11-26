package hub

import (
	"fmt"
	"github.com/racconrad/ohagents/internal/provider"
	"net/http"
	"time"
	"unicode/utf8"
)

func (s *Server) progress(taskID, id string, p provider.Progress) {
	s.mu.Lock()
	defer s.mu.Unlock()
	record := s.taskRecord(taskID)
	if record == nil || record.Status != "running" {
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
		if s.cancelQueuedTask(id) {
			return nil
		}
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
