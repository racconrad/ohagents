package hub

import (
	"fmt"
	"github.com/racconrad/ohagents/internal/router"
	"strings"
)

// errorSolutions provides actionable recovery suggestions for worker and connection failures.
func (s *Server) errorSolutions(failedAgentID, errText string) string {
	var sb strings.Builder
	sb.WriteString("󰌠 Opciones de solución / Recovery options:\n")

	lower := strings.ToLower(errText)
	isTokenError := strings.Contains(lower, "token") || strings.Contains(lower, "budget") || strings.Contains(lower, "limit") || s.circuitTripped
	idx := 1

	if isTokenError {
		sb.WriteString(fmt.Sprintf("%d. 󰓅 Presupuesto de tokens: restablece contadores con /tokens o reinicia con /clear\n", idx))
		idx++
	}

	// Alternative workers
	var alternatives []string
	for _, a := range s.cfg.Agents {
		if a.IsEnabled() && a.ID != failedAgentID && a.Role != "monitor" {
			name := a.ID
			if a.Name != "" {
				name = a.Name + " (@" + a.ID + ")"
			}
			alternatives = append(alternatives, fmt.Sprintf("• Delegar a %s (%s · %s)", name, a.App, orModel(a.Model)))
		}
	}
	if len(alternatives) > 0 {
		sb.WriteString(fmt.Sprintf("%d. 󰑓 Reintentar con otro agente:\n", idx))
		for _, alt := range alternatives {
			sb.WriteString("   " + alt + "\n")
		}
		idx++
	}

	// Reset / Reactivate agent status
	targetReset := ""
	if failedAgentID != "" && failedAgentID != s.activeLeaderID {
		targetReset = failedAgentID
	} else if failedAgentID == s.activeLeaderID && s.agentStates[failedAgentID] != nil && s.agentStates[failedAgentID].Status == "ERROR" {
		targetReset = failedAgentID
	} else {
		for _, a := range s.cfg.Agents {
			if st := s.agentStates[a.ID]; st != nil && st.Status == "ERROR" {
				targetReset = a.ID
				break
			}
		}
	}
	if targetReset != "" {
		sb.WriteString(fmt.Sprintf("%d. 󰒋 Reactivar agente: /reactivate %s o /reset-agent %s\n", idx, targetReset, targetReset))
	} else {
		sb.WriteString(fmt.Sprintf("%d. 󰒋 Reactivar agentes: /reactivate <id> o /reset-agent <id>\n", idx))
	}
	idx++

	// User solution injection: only show when there is a failed task or blocked plan step
	hasSolvableTask := false
	if s.pendingPlan != nil && (s.pendingPlan.FailedStep != "" || s.pendingPlan.BlockedReason != "" || s.pendingPlan.Status == PlanBlocked || s.pendingPlan.Status == PlanFailed) {
		hasSolvableTask = true
	} else if s.lastFailedTask != nil && s.lastFailedTask.Status == "failed" {
		hasSolvableTask = true
	} else {
		for i := len(s.tasks) - 1; i >= 0; i-- {
			if s.tasks[i].Status == "failed" {
				hasSolvableTask = true
				break
			}
		}
	}
	if hasSolvableTask {
		sb.WriteString(fmt.Sprintf("%d. 󰌠 Aportar solución personalizada: usa /solve <tu solución o instrucción>\n", idx))
		idx++
	}

	// Diagnostics
	sb.WriteString(fmt.Sprintf("%d. 󰄬 Diagnóstico de herramientas: ejecuta 'kagents doctor' en una terminal\n", idx))
	idx++

	if !isTokenError {
		if strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline") {
			sb.WriteString(fmt.Sprintf("%d. 󰔟 Tiempo de espera agotado: divide la tarea en pasos más pequeños o ajusta /effort\n", idx))
		} else if strings.Contains(lower, "busy") || strings.Contains(lower, "limit reached") {
			sb.WriteString(fmt.Sprintf("%d. 󰔟 Agente ocupado: espera a que finalice o usa /panic para detener tareas colgadas\n", idx))
		} else {
			sb.WriteString(fmt.Sprintf("%d. 󰅚 Reiniciar sesión y contexto: usa /clear para empezar un contexto limpio\n", idx))
		}
	}

	return strings.TrimSpace(sb.String())
}

// SolveFailedTask applies user guidance/solution to the last failed task and re-dispatches it.
func (s *Server) SolveFailedTask(solution string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil { // wg.Add after Shutdown started waiting would race with Wait
		return fmt.Errorf("hub is shutting down")
	}

	// If there is an active plan with a failed step or blocked step, apply user guidance to that step and resume the plan
	if s.pendingPlan != nil && (s.pendingPlan.FailedStep != "" || s.pendingPlan.BlockedReason != "" || s.pendingPlan.Status == PlanBlocked || s.pendingPlan.Status == PlanFailed || len(s.pendingPlan.Steps) > 0) {
		failedStepID := s.pendingPlan.FailedStep
		if failedStepID == "" && len(s.pendingPlan.Steps) > 0 {
			failedStepID = s.pendingPlan.Steps[0].ID
		}
		targetAgent := s.lastFailedAgent
		if targetAgent != "" {
			s.reactivateOrWarn(targetAgent)
		}
		var found bool
		for i := range s.pendingPlan.Steps {
			if s.pendingPlan.Steps[i].ID == failedStepID || (!found && i == 0) {
				failedStepID = s.pendingPlan.Steps[i].ID
				if t := s.lastFailedTask; t != nil && t.To == s.lastFailedAgent {
					s.pendingPlan.Steps[i].Task += failureNote(*t)
				}
				s.pendingPlan.Steps[i].Task += "\n\n[User Solution & Instructions]:\n" + solution
				if m := mentionPattern.FindStringSubmatch(solution); len(m) > 1 {
					s.pendingPlan.Steps[i].Agent = s.resolveAgentID(m[1])
				}
				found = true
				break
			}
		}
		s.conversation("user", "", "/solve "+solution, "user")
		s.conversation("orchestrator", s.activeLeaderID, fmt.Sprintf("󰄬 Solución aplicada al paso %s. Reanudando plan %s...", failedStepID, s.pendingPlan.ID), "final")
		s.emitCorrelatedEventLocked("step_event", s.pendingPlan.ID, map[string]any{
			"plan_id":  s.pendingPlan.ID,
			"step_id":  failedStepID,
			"status":   "retry",
			"solution": solution,
		})
		s.pendingPlan.FailedStep = ""
		s.pendingPlan.BlockedReason = ""
		s.pendingPlan.Status = PlanRunning
		plan, leader := *s.pendingPlan, s.activeLeaderID
		s.lastFailedTask = nil
		s.lastFailedAgent = ""
		s.saveMainChatHistoryLocked()
		if found {
			s.planning = true
			s.wg.Add(1)
			go func() {
				defer s.wg.Done()
				s.runPlan(plan, leader, false)
				s.mu.Lock()
				s.planning = false
				s.mu.Unlock()
			}()
			return nil
		}
	}

	// Fallback for standalone failed task
	if s.lastFailedTask == nil {
		for i := len(s.tasks) - 1; i >= 0; i-- {
			if s.tasks[i].Status == "failed" {
				s.lastFailedTask = &s.tasks[i]
				break
			}
		}
	}
	if s.lastFailedTask == nil {
		s.conversation("user", "", "/solve "+solution, "user")
		s.conversation("orchestrator", s.activeLeaderID, "󰄬 Instrucción recibida. Coordinando con el equipo...", "final")
		s.saveMainChatHistoryLocked()
		return s.dispatchOrQueue(DelegateRequest{
			From:       s.activeLeaderID,
			To:         s.activeLeaderID,
			Model:      s.activeLeaderModel,
			Task:       s.conversationPrompt("El usuario aporta la siguiente instrucción o solución: " + solution),
			Complexity: router.ComplexityMedium,
			planOnly:   true,
			kind:       "chat",
		})
	}

	failed := *s.lastFailedTask
	targetAgent := failed.To
	if targetAgent == "" {
		targetAgent = s.lastFailedAgent
	}
	if m := mentionPattern.FindStringSubmatch(solution); len(m) > 1 {
		targetAgent = s.resolveAgentID(m[1])
	}

	// Reactivate agent
	if targetAgent != "" {
		s.reactivateOrWarn(targetAgent)
	}

	augmentedTask := clipOutput(failed.Task) + failureNote(failed) + "\n\n[User Solution & Instructions]:\n" + solution
	req := DelegateRequest{
		From:        s.activeLeaderID,
		To:          targetAgent,
		Task:        augmentedTask,
		routingTask: augmentedTask,
		role:        failed.Kind,
	}

	s.message("orchestrator", s.activeLeaderID, fmt.Sprintf("󰄬 Applying user solution to task [%s] on agent %s...", failed.ID, targetAgent))
	s.conversation("user", "", "/solve "+solution, "user")
	s.conversation("orchestrator", s.activeLeaderID, fmt.Sprintf("󰄬 Re-intentando tarea con la solución del usuario en %s...", targetAgent), "final")

	s.lastFailedTask = nil
	s.lastFailedAgent = ""

	_, err := s.dispatchLocked(req)
	return err
}
