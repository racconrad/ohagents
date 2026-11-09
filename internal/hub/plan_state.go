package hub

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"
)

const (
	PlanProposed = "proposed"
	PlanApproved = "approved"
	PlanRunning  = "running"
	PlanBlocked  = "blocked"
	PlanFailed   = "failed"
	PlanDone     = "done"
	PlanCanceled = "canceled"
)

const (
	StepPending  = "pending"
	StepQueued   = "queued"
	StepRunning  = "running"
	StepDone     = "done"
	StepRetry    = "retry"
	StepFailed   = "failed"
	StepCanceled = "canceled"
	StepBlocked  = "blocked"
)

// StepResult stores execution outcome of a completed or failed plan step.
type StepResult struct {
	StepID      string    `json:"step_id"`
	TaskID      string    `json:"task_id"`
	AgentID     string    `json:"agent_id"`
	Output      string    `json:"output"`
	Error       string    `json:"error,omitempty"`
	Status      string    `json:"status"`
	Duration    string    `json:"duration,omitempty"`
	CompletedAt time.Time `json:"completed_at,omitempty"`
}

var planSeq uint64

func generatePlanID() string {
	seq := atomic.AddUint64(&planSeq, 1)
	return fmt.Sprintf("plan-%d-%03d", time.Now().Unix(), seq%1000)
}

func calculatePlanHash(steps []planStep) string {
	b, err := json.Marshal(steps)
	if err != nil {
		return ""
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:4])
}

// emitCorrelatedEventLocked records an event with correlation metadata. Caller holds s.mu.
func (s *Server) emitCorrelatedEventLocked(kind string, planID string, payload map[string]any) {
	if payload == nil {
		payload = make(map[string]any)
	}
	if planID != "" && payload["plan_id"] == nil {
		payload["plan_id"] = planID
	}
	data, _ := json.Marshal(payload)
	eventText := fmt.Sprintf("[%s] %s", kind, string(data))
	s.chatHistory = append(s.chatHistory, ChatMessage{
		Kind:      "flow",
		ID:        fmt.Sprintf("evt-%d", time.Now().UnixNano()),
		Sender:    "orchestrator",
		AgentID:   s.activeLeaderID,
		Text:      eventText,
		CreatedAt: time.Now(),
	})
	s.saveMainChatHistoryLocked()
}

// emitCorrelatedEvent records an event acquiring the lock.
func (s *Server) emitCorrelatedEvent(kind string, planID string, payload map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.emitCorrelatedEventLocked(kind, planID, payload)
}

// recordStepResult saves the output and status of a step into the active plan.
func (s *Server) recordStepResult(planID, stepID string, res StepResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pendingPlan != nil && (s.pendingPlan.ID == planID || planID == "") {
		if s.pendingPlan.Results == nil {
			s.pendingPlan.Results = make(map[string]StepResult)
		}
		s.pendingPlan.Results[stepID] = res
		s.saveMainChatHistoryLocked()
	}
}

// reconcilePlansLocked reconciles running plans when the hub starts up or restores history.
func (s *Server) reconcilePlansLocked() {
	if s.pendingPlan != nil {
		if s.pendingPlan.Status == PlanRunning {
			s.pendingPlan.Status = PlanBlocked
			s.pendingPlan.BlockedReason = "hub reiniciado"
			s.emitCorrelatedEventLocked("blocked", s.pendingPlan.ID, map[string]any{
				"plan_id":     s.pendingPlan.ID,
				"reason":      "hub reiniciado",
				"resume_hint": "/go retoma los pasos pendientes tras el reinicio",
			})
		}
	}
	for i := range s.flow {
		if s.flow[i].Status == StepRunning || s.flow[i].Status == "running" {
			s.flow[i].Status = StepBlocked
			s.flow[i].Note = "hub reiniciado"
		}
	}
}
