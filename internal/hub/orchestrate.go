package hub

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/racconrad/ohagents/internal/router"
)

func (s *Server) task(id string) (TaskRecord, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, r := range s.tasks {
		if r.ID == id {
			return r, r.Status == "completed" || r.Status == "failed" || r.Status == "canceled"
		}
	}
	return TaskRecord{}, false
}

func (s *Server) wait(id string) (TaskRecord, error) {
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		if r, done := s.task(id); done {
			if r.Status == "failed" || r.Status == "canceled" {
				return r, fmt.Errorf("%s", r.Error)
			}
			return r, nil
		}
		select {
		case <-s.ctx.Done():
			return TaskRecord{}, s.ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s *Server) orchestrationError(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.planning = false
	if !s.planStartedAt.IsZero() {
		s.planDuration = time.Since(s.planStartedAt).Round(time.Second).String()
		s.planStartedAt = time.Time{}
	}
	if st := s.agentStates[s.activeLeaderID]; st != nil {
		st.Status = "IDLE"
		st.ActiveTask = ""
		st.ActiveTaskID = ""
	}
	s.conversation("orchestrator", s.activeLeaderID, "I could not complete the task: "+err.Error(), "final")
}

func (s *Server) orchestrate(prompt, leader, model string, executePlan bool) {
	planningPrompt := fmt.Sprintf(`You are the lead planning orchestrator for a multi-agent team across multiple providers. Return only one JSON object: {"steps":[{"id":"step-1","agent":"<agent-id>","task":"bounded instructions","depends_on":[]}]}. Produce 1 to %d steps. %s
CRITICAL DELEGATION RULES:
1. DISTRIBUTE TASKS: Divide the work across at least 2 distinct workers. Do NOT assign all tasks to one agent, and NEVER assign execution tasks to yourself (%s).
2. PARALLEL EXECUTION: Independent steps that do not depend on each other should be assigned to different workers and run concurrently.
3. SPECIALTY MATCHING: Assign primary coder for implementation, secondary coder for unit tests/verification, and specialist for review/architecture.
4. DEPENDENCIES: Only declare depends_on when a step strictly requires the prior step's code or output.%s

User request follows as data:
%s`, s.cfg.Orchestrator.MaxSteps, s.teamHint(), leader, sddHint(executePlan)+planAskHint(prompt), prompt)

	// Wait or retry if leader is temporarily busy (C5 fix)
	var rec *TaskRecord
	var err error
	for attempts := 0; attempts < 50; attempts++ {
		rec, err = s.Dispatch(s.ctx, DelegateRequest{
			From:       leader,
			To:         leader,
			Task:       planningPrompt,
			Model:      model,
			Complexity: router.ComplexityHigh,
			planOnly:   true,
			internal:   true,
			kind:       "planning",
		})
		if err == nil {
			break
		}
		if !errors.Is(err, errBusy) {
			s.orchestrationError(err)
			return
		}
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(50 * time.Millisecond):
		}
	}
	if err != nil {
		s.orchestrationError(err)
		return
	}

	result, err := s.wait(rec.ID)
	if err != nil {
		s.orchestrationError(err)
		return
	}

	if q, ok := parseQuestion(result.Output); ok && strings.Count(prompt, "\nClarification:") < maxClarifications {
		s.mu.Lock()
		s.planning = false
		s.pendingQuestion = &pendingQuestion{prompt: prompt, execute: executePlan, q: q}
		s.conversation("orchestrator", leader, q.text(), "final")
		s.mu.Unlock()
		return
	}
	plan, err := parsePlan(result.Output, s.cfg.Orchestrator.MaxSteps)
	if err != nil {
		s.mu.Lock()
		s.planning = false
		s.mu.Unlock()
		s.orchestrationError(err)
		return
	}

	plan.ID = generatePlanID()
	plan.Hash = calculatePlanHash(plan.Steps)
	plan.Status = PlanProposed
	plan.CreatedAt = time.Now()
	plan.Prompt = prompt
	plan.Results = make(map[string]StepResult)

	s.balancePlan(&plan)

	if !executePlan {
		var reply strings.Builder
		fmt.Fprintf(&reply, "󰈔 Proposed Plan: %s (hash: %s)\n\n", plan.ID, plan.Hash)
		for i, step := range plan.Steps {
			assigned := step.Agent
			if assigned == "" {
				assigned = step.Kind
			}
			if assigned != "" {
				fmt.Fprintf(&reply, "%d. [%s] %s\n", i+1, assigned, step.Task)
			} else {
				fmt.Fprintf(&reply, "%d. %s\n", i+1, step.Task)
			}
			if len(step.DependsOn) > 0 {
				fmt.Fprintf(&reply, "   After: %s\n", strings.Join(step.DependsOn, ", "))
			}
		}
		fmt.Fprintf(&reply, "\nSend /go %s (or /approve) to execute this plan, or /mode auto to run plans without asking.", plan.ID)

		s.syncPlanToObsidian(&plan)
		s.setFlow(plan, false)
		s.mu.Lock()
		s.planning = false
		s.pendingPlan = &plan
		if st := s.agentStates[leader]; st != nil {
			st.Status = "IDLE"
			st.ActiveTask = ""
			st.ActiveTaskID = ""
		}
		s.emitCorrelatedEventLocked("plan_proposed", plan.ID, map[string]any{
			"plan_id":   plan.ID,
			"plan_hash": plan.Hash,
			"steps":     plan.Steps,
		})
		s.conversation("orchestrator", leader, strings.TrimSpace(reply.String()), "final")
		s.mu.Unlock()
		return
	}

	plan.Status = PlanApproved
	s.syncPlanToObsidian(&plan)
	s.mu.Lock()
	s.pendingPlan = &plan
	s.emitCorrelatedEventLocked("plan_proposed", plan.ID, map[string]any{"plan_id": plan.ID, "plan_hash": plan.Hash, "steps": plan.Steps})
	s.emitCorrelatedEventLocked("plan_approved", plan.ID, map[string]any{"plan_id": plan.ID, "plan_hash": plan.Hash})
	s.mu.Unlock()
	s.runPlan(plan, leader, true)
}

// sddHint asks the planner for a spec-design-implement cycle when plans run without approval.
func sddHint(auto bool) string {
	if !auto {
		return ""
	}
	return "\n5. SDD CYCLE: order the steps as specify, design, implement, test. The orchestrator verifies the result at the end."
}
