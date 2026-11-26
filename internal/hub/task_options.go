package hub

import (
	"fmt"
	"regexp"
	"time"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
	"github.com/racconrad/ohagents/internal/router"
)

// A session id becomes a CLI argument, so it must never look like a flag.
var sessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,127}$`)

func newTaskID() string { return fmt.Sprintf("task-%d", time.Now().UnixNano()) }

// checkResume refuses a session_id the routed agent's provider cannot continue.
func checkResume(a config.AgentConfig, req DelegateRequest) error {
	switch {
	case req.SessionID == "":
		return nil
	case req.To == "":
		return fmt.Errorf("session_id needs an explicit agent: a session belongs to one provider")
	case !sessionIDPattern.MatchString(req.SessionID):
		return fmt.Errorf("invalid session_id")
	case !provider.CanResume(a.App):
		return fmt.Errorf("provider %s of agent %s cannot resume a session", a.App, a.ID)
	}
	return nil
}

// taskEffort applies the per-task effort, else the agent's fixed override, else the complexity mapping.
// A failover keeps the requested effort only where the new provider can take it.
func (s *Server) taskEffort(a config.AgentConfig, model string, comp router.Complexity, req DelegateRequest) (config.AgentConfig, error) {
	if req.Effort == "" || req.Effort == "auto" {
		if fixed := s.effortOverride[a.ID]; fixed != "" {
			return a.WithEffortValue(model, fixed), nil
		}
		return a.WithEffort(model, string(comp)), nil
	}
	if !config.ValidEffort(req.Effort) {
		return a, fmt.Errorf("invalid effort %q", req.Effort)
	}
	applied := a.WithEffortValue(model, req.Effort)
	if provider.SupportsEffort(a.App) && applied.EffortOf(model) == req.Effort {
		return applied, nil
	}
	if req.attempt > 0 {
		return a.WithEffort(model, string(comp)), nil
	}
	return a, fmt.Errorf("agent %s (%s) cannot run model %q at effort %s: only claude and codex take an effort flag, and the model must be listed in the agent's models", a.ID, a.App, model, req.Effort)
}

// placeRecord stores a new run, reusing the record a queued request already returned to its caller.
func (s *Server) placeRecord(record *TaskRecord, queuedID string) {
	if r := s.taskRecord(queuedID); queuedID != "" && r != nil {
		record.ID = queuedID
		*r = *record
		return
	}
	s.tasks = append(s.tasks, *record)
}

// taskRecord finds a task by id. Records are looked up by id because cleanup can shift their positions.
func (s *Server) taskRecord(id string) *TaskRecord {
	for i := range s.tasks {
		if s.tasks[i].ID == id {
			return &s.tasks[i]
		}
	}
	return nil
}
