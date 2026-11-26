package hub

import (
	"context"
	"fmt"
	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/router"
	"strings"
	"time"
)

func (s *Server) reservation(prompt string, comp router.Complexity) (int64, error) {
	input := int64(len(prompt))
	output := int64(8192)
	if comp == router.ComplexityLow {
		output = 2048
	}
	if comp == router.ComplexityHigh {
		output = 16384
	}
	reserve := input + output
	if max := s.cfg.TokenSafeguard.MaxTaskTokens; max > 0 {
		if input >= max {
			return 0, fmt.Errorf("prompt exceeds task admission budget")
		}
		if reserve > max {
			reserve = max
		}
	}
	return reserve, nil
}
func (s *Server) sessionBudgetAvailable(reserve int64) bool {
	session := s.totalTokens + s.reservedTokens + s.unverifiedTokens
	max := s.cfg.TokenSafeguard.MaxSessionTokens
	return max <= 0 || (reserve <= max && session <= max-reserve)
}

func (s *Server) agentBudgetAvailable(a config.AgentConfig, reserve int64) bool {
	st := s.agentStates[a.ID]
	if st == nil {
		return true
	}
	used := st.TokensUsed + s.agentReserved[a.ID] + s.agentUnverified[a.ID]
	return a.TokenLimit <= 0 || (reserve <= a.TokenLimit && used <= a.TokenLimit-reserve)
}

func (s *Server) budgetAvailable(a config.AgentConfig, reserve int64) bool {
	if !s.sessionBudgetAvailable(reserve) {
		return false
	}
	// The active leader handling chat conversations must never be silenced by a worker token limit;
	// it is governed by the session-level safeguard.
	if a.ID == s.activeLeaderID {
		return true
	}
	return s.agentBudgetAvailable(a, reserve)
}
func (s *Server) eligible(a config.AgentConfig) bool { return s.eligibleFor(a, false) }

// eligibleFor skips the shared-folder lock for read-only work, which cannot collide with edits.
func (s *Server) eligibleFor(a config.AgentConfig, readOnly bool) bool {
	return s.eligibleForExcluding(a, readOnly, "")
}

func (s *Server) eligibleForExcluding(a config.AgentConfig, readOnly bool, excludeID string) bool {
	return a.IsEnabled() && s.busyReasonExcluding(a, readOnly, excludeID) == "" && s.check(a) == nil
}
func (s *Server) route(prompt string, comp router.Complexity, reserve int64, model, requiredWorkspace, target, role, excludeID, avoid string, readOnly bool) (config.AgentConfig, string, string, error) {
	cfg := *s.cfg
	cfg.Agents = append([]config.AgentConfig(nil), s.cfg.Agents...)
	for i := range cfg.Agents {
		if cfg.Agents[i].ID == s.activeLeaderID {
			cfg.Agents[i].Role = "leader"
		} else if cfg.Agents[i].Role != "monitor" {
			cfg.Agents[i].Role = "worker"
		}
	}
	target = s.resolveAgentID(target)
	if target != "" {
		prompt = "@" + target + " " + prompt
	}
	return router.SelectWorkerFor(&cfg, prompt, comp, model, func(a config.AgentConfig) bool {
		if target == "" && (s.agentStates[a.ID].Status == "ERROR" || a.ID == avoid || s.unavailableReason(a) != "" || s.quotaBlockedReason(a, "") != "") {
			return false
		}
		return (role == "" || strings.EqualFold(a.Kind, role)) && s.eligibleForExcluding(a, readOnly, excludeID) && s.budgetAvailable(a, reserve) && (requiredWorkspace == "" || s.workspace(a) == requiredWorkspace)
	})
}
func (s *Server) Dispatch(ctx context.Context, req DelegateRequest) (*TaskRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.dispatchLocked(req)
}
func (s *Server) dispatchLocked(req DelegateRequest) (*TaskRecord, error) {
	if s.ctx.Err() != nil {
		return nil, fmt.Errorf("hub is shutting down")
	}
	req.To = s.resolveAgentID(req.To)
	if req.Raw {
		return nil, fmt.Errorf("raw shell dispatch is disabled; use a configured provider")
	}
	req.Task = strings.TrimSpace(req.Task)
	if req.Task == "" {
		return nil, fmt.Errorf("task cannot be empty")
	}
	routingTask := req.routingTask
	if routingTask == "" {
		routingTask = req.Task
	}
	comp := req.Complexity
	if comp == "" {
		comp = router.ClassifyComplexity(routingTask)
	}
	if comp != router.ComplexityLow && comp != router.ComplexityMedium && comp != router.ComplexityHigh {
		return nil, fmt.Errorf("invalid complexity")
	}
	reserve, err := s.reservation(req.Task, comp)
	if err != nil {
		return nil, err
	}
	if !s.sessionBudgetAvailable(reserve) {
		s.circuitTripped = true
		return nil, fmt.Errorf("session token safeguard exceeded (%d / %d tokens); reset with /tokens or /clear", s.totalTokens, s.cfg.TokenSafeguard.MaxSessionTokens)
	}
	a, ok := s.agent(req.To)
	model := req.Model
	reason := "explicit agent selection"
	if !req.planOnly {
		var err error
		a, model, reason, err = s.route(routingTask, comp, reserve, req.Model, req.requiredWorkspace, req.To, req.role, req.From, req.avoid, req.worktree != "")
		if err != nil && req.role != "" { // unknown or busy role: fall back to any worker
			a, model, reason, err = s.route(routingTask, comp, reserve, req.Model, req.requiredWorkspace, req.To, "", req.From, req.avoid, req.worktree != "")
		}
		if err != nil {
			if why := s.anyQuotaBlockedReason(); why != "" {
				return nil, quotaBlockedError{reason: why}
			}
			if why := s.anyBusyReason(); why != "" {
				err = fmt.Errorf("%w: %s (%v)", errBusy, why, err)
			}
			return nil, err
		}
		ok = true
	} else if why := s.unavailableReason(a); !ok || why != "" || a.ID == req.avoid || s.quotaBlockedReason(a, req.taskID) != "" {
		if qwhy := s.quotaBlockedReason(a, req.taskID); qwhy != "" && why == "" {
			why = qwhy
		}
		// Read-only turns (chat, planning) move to any available agent when the principal cannot answer.
		sub, subModel, _, err := s.route(routingTask, comp, reserve, "", "", "", "", req.From, req.avoid, false)
		if err == nil {
			if ok {
				if why == "" {
					why = "it just failed"
				}
				s.message("orchestrator", s.activeLeaderID, fmt.Sprintf("󰁔 %s is unavailable (%s); %s answers instead", a.ID, why, sub.ID))
			}
			a, model, reason, ok = sub, subModel, "substitute for unavailable "+req.To, true
		} else if qwhy := s.quotaBlockedReason(a, req.taskID); qwhy != "" {
			return nil, quotaBlockedError{reason: qwhy}
		}
	}
	if !ok {
		return nil, fmt.Errorf("agent %q not found", req.To)
	}
	if req.requiredWorkspace != "" && s.workspace(a) != req.requiredWorkspace {
		return nil, fmt.Errorf("dependency requires the same workspace; merge changes explicitly first")
	}
	// An isolated worktree cannot collide with edits in the agent's folder.
	readOnly := req.planOnly || req.kind == "chat" || req.worktree != ""
	if !s.eligibleForExcluding(a, readOnly, req.From) {
		if why := s.busyReasonExcluding(a, readOnly, req.From); why != "" {
			return nil, fmt.Errorf("%w: %s", errBusy, why)
		}
		return nil, fmt.Errorf("agent %q is disabled or CLI unavailable", a.ID)
	}
	if model == "" {
		model = router.SelectModel(&a, &s.cfg.ModelRouting, comp)
	}
	if !a.SupportsModel(model) {
		return nil, fmt.Errorf("model %q is not configured for %s", model, a.ID)
	}
	if req.kind != "chat" && a.ID != s.activeLeaderID && !s.agentBudgetAvailable(a, reserve) {
		return nil, fmt.Errorf("agent %s token limit exceeded (%d / %d tokens); delegate to another agent or reset with /reset-agent %s", a.ID, s.agentStates[a.ID].TokensUsed, a.TokenLimit, a.ID)
	}
	working := 0
	for _, st := range s.agentStates {
		if st.Status == "WORKING" {
			working++
		}
	}
	if working >= s.cfg.MaxConcurrent() {
		return nil, fmt.Errorf("%w: concurrent task limit (%d) reached", errBusy, s.cfg.MaxConcurrent())
	}
	if err := checkResume(a, req); err != nil {
		return nil, err
	}
	if why := s.quotaBlockedReason(a, req.taskID); why != "" {
		return nil, quotaBlockedError{reason: why}
	}
	a, err = s.taskEffort(a, model, comp, req)
	if err != nil {
		return nil, err
	}
	if !req.planOnly {
		if augmentedTask, loadedSkills := s.injectSkills(req.Task); len(loadedSkills) > 0 {
			req.Task = augmentedTask
			req.Skills = append(req.Skills, loadedSkills...)
		}
	}
	kind := req.kind
	if kind == "" {
		kind = "task"
	}
	record := TaskRecord{Kind: kind, ProcessState: "starting", LastActivityAt: time.Now(), ID: newTaskID(), From: req.From, To: a.ID, Task: req.Task, Model: model, Complexity: comp, Effort: a.EffortOf(model), Skills: req.Skills, RoutingReason: reason, Status: "running", CreatedAt: time.Now(), ReservedTokens: reserve, Worktree: req.worktree, WorktreeBranch: req.branch}
	s.placeRecord(&record, req.taskID)
	if s.quotaApprovals != nil {
		if req.taskID != "" {
			delete(s.quotaApprovals, req.taskID)
		}
		delete(s.quotaApprovals, record.ID)
	}
	s.reservedTokens += reserve
	s.agentReserved[a.ID] += reserve
	st := s.agentStates[a.ID]
	st.Status = "WORKING"
	st.ActiveTask = req.Task
	st.Model = model
	st.TaskStartTime = record.CreatedAt
	st.ActiveTaskID = record.ID
	st.PID = 0
	st.ProcessState = "starting"
	st.LastActivityAt = record.CreatedAt
	st.OutputBytes = 0
	st.Attention = false
	st.Activity.begin(record.CreatedAt)
	skillNote := ""
	if len(req.Skills) > 0 {
		skillNote = " · #" + strings.Join(req.Skills, " #")
	}
	s.messageWithChannel("orchestrator", s.activeLeaderID, fmt.Sprintf("%s -> %s · %s · effort %s · %s%s", record.ID, a.ID, model, orModel(record.Effort), reason, skillNote), "team")
	s.chatHistory[len(s.chatHistory)-1].Kind = "route"
	ctx, cancel := context.WithTimeout(s.ctx, 15*time.Minute)
	s.runs[record.ID] = cancel
	s.wg.Add(1)
	if req.full {
		a.Capabilities = "full"
	}
	go func() { defer s.wg.Done(); defer cancel(); s.execute(ctx, record.ID, a, req, model, reserve) }()
	return &record, nil
}

// orModel names the effort for agents whose model id already carries it.
func orModel(effort string) string {
	if effort == "" {
		return "set by model"
	}
	return effort
}
