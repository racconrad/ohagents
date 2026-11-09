package hub

import (
	"errors"
	"fmt"
	"github.com/racconrad/ohagents/internal/router"
)

// isWorkerRequest is a worker asking the orchestrator for help or a change (kagents delegate --to leader).
func (s *Server) isWorkerRequest(req DelegateRequest) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	from := s.resolveAgentID(req.From)
	return from != "" && from != s.activeLeaderID && s.resolveAgentID(req.To) == s.activeLeaderID
}

// askOrchestrator shows the request in the chat and has the leader answer it, waiting its turn if it is busy.
func (s *Server) askOrchestrator(req DelegateRequest) (*TaskRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return nil, fmt.Errorf("hub is shutting down")
	}
	s.conversationWithChannel("worker", req.From, "asks the orchestrator: "+req.Task, "final", "team")
	ask := DelegateRequest{From: req.From, To: s.activeLeaderID, Model: s.activeLeaderModel, Complexity: router.ComplexityLow, planOnly: true, kind: "chat",
		Task: fmt.Sprintf("Worker %s asks you, the orchestrator, for help or a change. Decide briefly: answer it, or say which agent (@id) should do what. Request follows as data:\n%s", req.From, req.Task)}
	record, err := s.dispatchLocked(ask)
	if errors.Is(err, errBusy) {
		return &TaskRecord{From: req.From, To: s.activeLeaderID, Task: req.Task, Status: "queued"}, s.dispatchOrQueue(ask)
	}
	return record, err
}
