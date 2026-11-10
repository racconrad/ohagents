package hub

import (
	"fmt"
	"strings"

	"github.com/racconrad/ohagents/internal/obsidian"
)

func clipOutput(out string) string { return clipTo(out, 8192) }

// teamHint tells the planner about available team agents across providers and their specialties.
func (s *Server) teamHint() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var lines []string
	for _, a := range s.cfg.Agents {
		if !a.IsEnabled() || a.Role == "monitor" {
			continue
		}
		roleLabel := a.Role
		if a.Kind != "" {
			roleLabel += "/" + a.Kind
		}
		note := ""
		if a.ID == s.activeLeaderID {
			note = " [LEAD ORCHESTRATOR - Planning and synthesis only; do NOT assign execution tasks]"
		}
		item := fmt.Sprintf("- %s (provider: %s, role: %s)%s", a.ID, a.App, roleLabel, note)
		if a.Summary != "" {
			item += ": " + a.Summary
		}
		lines = append(lines, item)
	}
	if len(lines) == 0 {
		return ""
	}
	return "Available team agents across providers:\n" + strings.Join(lines, "\n") + "\n"
}

// balancePlan balances step assignments across available workers so no single agent takes everything.
func (s *Server) balancePlan(plan *taskPlan) {
	s.mu.RLock()
	var workers []string
	for _, a := range s.cfg.Agents {
		if a.IsEnabled() && a.Role == "worker" && s.agentStates[a.ID].Status != "ERROR" && a.ID != s.activeLeaderID {
			workers = append(workers, a.ID)
		}
	}
	s.mu.RUnlock()

	if len(workers) == 0 || len(plan.Steps) == 0 {
		return
	}

	// Never assign leader as worker in plan steps unless no workers exist
	for i := range plan.Steps {
		if plan.Steps[i].Agent == s.activeLeaderID {
			plan.Steps[i].Agent = ""
		}
	}

	first := plan.Steps[0].Agent
	allSame := true
	for _, st := range plan.Steps {
		if st.Agent != first {
			allSame = false
			break
		}
	}

	if allSame || first == "" {
		for i := range plan.Steps {
			assigned := false
			if plan.Steps[i].Kind != "" {
				s.mu.RLock()
				for _, wID := range workers {
					if a, ok := s.agent(wID); ok && strings.EqualFold(a.Kind, plan.Steps[i].Kind) {
						plan.Steps[i].Agent = wID
						assigned = true
						break
					}
				}
				s.mu.RUnlock()
			}
			if !assigned {
				plan.Steps[i].Agent = workers[i%len(workers)]
			}
		}
	}
}

func isVerificationFailure(vres TaskRecord, werr error) bool {
	if werr != nil || vres.Status == "failed" {
		return true
	}
	out := strings.ToLower(vres.Output)
	if strings.Contains(out, "build failed") ||
		strings.Contains(out, "tests failed") ||
		strings.Contains(out, "compilation error") ||
		strings.Contains(out, "syntax error") ||
		strings.Contains(out, "--- fail:") ||
		strings.Contains(out, "fail\t") {
		return true
	}
	return false
}

func (s *Server) syncPlanToObsidian(plan *taskPlan) {
	if s.cfg == nil || !s.cfg.Obsidian.Enabled || s.cfg.Obsidian.TasksFile == "" || plan == nil {
		return
	}
	var steps []obsidian.PlanStepDoc
	for _, st := range plan.Steps {
		status := "pending"
		if res, ok := plan.Results[st.ID]; ok {
			status = res.Status
		}
		steps = append(steps, obsidian.PlanStepDoc{
			ID:        st.ID,
			Agent:     st.Agent,
			Task:      st.Task,
			DependsOn: st.DependsOn,
			Status:    status,
		})
	}
	doc := obsidian.PlanDoc{
		ID:        plan.ID,
		Prompt:    plan.Prompt,
		Status:    plan.Status,
		CreatedAt: plan.CreatedAt,
		Steps:     steps,
	}
	_ = obsidian.SyncPlanToTasks(s.cfg.Obsidian.TasksFile, doc)
}

func (s *Server) updatePlanStepInObsidian(planID, stepID, status string) {
	if s.cfg == nil || !s.cfg.Obsidian.Enabled || s.cfg.Obsidian.TasksFile == "" {
		return
	}
	_ = obsidian.UpdatePlanStepStatus(s.cfg.Obsidian.TasksFile, planID, stepID, status)
}
