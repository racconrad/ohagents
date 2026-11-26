package hub

import (
	"errors"
	"fmt"
	"github.com/racconrad/ohagents/internal/config"
	"strings"
	"time"
)

// errBusy marks a dispatch that failed only because agents or their folder are in use, so waiting can fix it.
var errBusy = errors.New("busy")

const maxQueue = 10

// busyReason says why an agent cannot take a task now, or "" when it is free.
// Editing work also waits for any other agent or interactive session in an overlapping folder.
func (s *Server) busyReason(a config.AgentConfig, readOnly bool) string {
	return s.busyReasonExcluding(a, readOnly, "")
}

func (s *Server) busyReasonExcluding(a config.AgentConfig, readOnly bool, excludeID string) string {
	switch {
	case s.agentStates[a.ID].Status == "WORKING":
		return fmt.Sprintf("agent %s is working", a.ID)
	case s.attachedActive(a.ID):
		return fmt.Sprintf("agent %s is open in its own CLI", a.ID)
	case !readOnly && s.workspaceBusyExcluding(a, excludeID):
		return fmt.Sprintf("another agent is using %s", s.workspace(a))
	}
	return ""
}

func (s *Server) anyBusyReason() string {
	for _, a := range s.cfg.Agents {
		if a.Role == "worker" && a.IsEnabled() {
			if why := s.busyReason(a, false); why != "" {
				return why
			}
		}
	}
	return ""
}

// dispatchOrQueue starts the task, or holds it in order until the agents or folder free up.
func (s *Server) dispatchOrQueue(req DelegateRequest) error {
	_, err := s.dispatchLocked(req)
	if !errors.Is(err, errBusy) && !isQuotaBlocked(err) {
		return err
	}
	if len(s.queue) >= maxQueue {
		return fmt.Errorf("queue is full (%d tasks waiting)", maxQueue)
	}
	s.queue = append(s.queue, req)
	s.message("orchestrator", s.activeLeaderID, fmt.Sprintf("Queued (%d waiting): %s", len(s.queue), strings.TrimPrefix(err.Error(), "busy: ")))
	return nil
}

// drainQueue starts waiting tasks, allowing eligible tasks to proceed even if an earlier task is held by quota.
func (s *Server) drainQueue() {
	if s.ctx.Err() != nil { // queued tasks must survive a shutdown, not be dropped by it
		return
	}
	var remaining []DelegateRequest
	for _, req := range s.queue {
		_, err := s.dispatchLocked(req)
		if err == nil {
			s.message("orchestrator", s.activeLeaderID, "Started queued task: "+clipTask(req.Task))
			continue
		}
		if errors.Is(err, errBusy) || isQuotaBlocked(err) {
			if req.taskID != "" {
				if r := s.taskRecord(req.taskID); r != nil && r.Status == "queued" {
					if isQuotaBlocked(err) {
						r.RoutingReason = "queued: " + quotaReasonText(err)
					}
				}
			}
			remaining = append(remaining, req)
			continue
		}
		s.finishQueued(req.taskID, "failed", err.Error())
		s.message("orchestrator", s.activeLeaderID, "Queued task dropped: "+err.Error())
	}
	s.queue = remaining
}

type QueuedTask struct {
	To   string `json:"to"`
	Task string `json:"task"`
}

func (s *Server) queueView() []QueuedTask {
	out := make([]QueuedTask, 0, len(s.queue))
	for _, req := range s.queue {
		task := req.routingTask
		if task == "" {
			task = req.Task
		}
		out = append(out, QueuedTask{To: req.To, Task: clipTask(task)})
	}
	for _, prompt := range s.inbox {
		out = append(out, QueuedTask{To: "orchestrator", Task: clipTask(prompt)})
	}
	return out
}

func (s *Server) cancelQueued(index int) bool {
	s.markDirty()
	if index >= len(s.queue) && index < len(s.queue)+len(s.inbox) {
		i := index - len(s.queue)
		s.inbox = append(s.inbox[:i], s.inbox[i+1:]...)
		return true
	}
	if index < 0 || index >= len(s.queue) {
		return false
	}
	if s.quotaApprovals != nil && s.queue[index].taskID != "" {
		delete(s.quotaApprovals, s.queue[index].taskID)
	}
	s.finishQueued(s.queue[index].taskID, "canceled", "Canceled by user")
	s.queue = append(s.queue[:index], s.queue[index+1:]...)
	return true
}

func clipTask(task string) string {
	task = strings.Join(strings.Fields(task), " ")
	if r := []rune(task); len(r) > 80 {
		return string(r[:79]) + "…"
	}
	return task
}

// queueLoop also retries when nothing finishes, for example after an interactive session's lease expires.
func (s *Server) queueLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			s.mu.Lock()
			if s.ctx.Err() != nil {
				s.mu.Unlock()
				return
			}
			s.drainQueue()
			next := ""
			if !s.planning && len(s.inbox) > 0 {
				next, s.inbox = s.inbox[0], s.inbox[1:]
			}
			s.mu.Unlock()
			if next != "" {
				if err := s.startChat(next); err != nil {
					s.mu.Lock()
					s.message("orchestrator", s.activeLeaderID, "Queued message dropped: "+err.Error())
					s.mu.Unlock()
				}
			}
		}
	}
}
