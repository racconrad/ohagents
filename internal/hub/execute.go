package hub

import (
	"context"
	"errors"
	"fmt"
	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
	"strings"
	"time"
)

func (s *Server) execute(ctx context.Context, id string, a config.AgentConfig, req DelegateRequest, model string, reserve int64) {
	if req.Cwd != "" {
		a.Cwd = req.Cwd
	}
	if req.worktree != "" {
		a.Worktree = "" // the isolated checkout in req.Cwd wins over the agent's own worktree
	}
	if a.Env == nil {
		a.Env = map[string]string{}
	}
	if a.Env["OHAGENTS_HUB"] == "" {
		a.Env["OHAGENTS_HUB"] = "http://" + s.cfg.Hub.Listen
	}
	if a.Env["KAGENTS_HUB"] == "" {
		a.Env["KAGENTS_HUB"] = "http://" + s.cfg.Hub.Listen
	}
	if a.Env["AGENT_ID"] == "" {
		a.Env["AGENT_ID"] = a.ID
	}
	tracked := sessionScope(req) == "task"
	var before map[string]bool
	if tracked {
		before = gitStatus(s.workspace(a))
	}
	result, err := s.runWithSession(ctx, a, req, model, provider.Request{Agent: a, Prompt: s.taskPrompt(a, req), Model: model, Root: s.cfg.Project.Root, PlanOnly: req.planOnly, IdleTimeout: s.idleTimeout, OnProgress: func(p provider.Progress) { s.progress(id, a.ID, p) }})
	var changed []string
	if before != nil {
		changed = changedFiles(before, gitStatus(s.workspace(a)))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	record := s.taskRecord(id)
	if record == nil { // never expected: cleanup skips running tasks
		record = &TaskRecord{ID: id, CreatedAt: time.Now()}
	}
	record.SessionID = result.SessionID
	record.FilesChanged = changed
	delete(s.runs, record.ID)
	s.stream.publish(StreamEvent{TaskID: record.ID, AgentID: a.ID, Done: true})
	record.Command = result.Command
	record.Output = result.Output
	record.Stdout = result.Stdout
	record.Stderr = result.Stderr
	record.InputTokens = result.InputTokens
	record.OutputTokens = result.OutputTokens
	record.UsageKnown = result.UsageKnown
	if len(result.Skills) > 0 {
		record.Skills = append(record.Skills, result.Skills...)
	}
	if len(result.MCP) > 0 {
		record.MCP = append(record.MCP, result.MCP...)
	}
	record.Mode = "full"
	if provider.Lean(a) {
		record.Mode = "lean"
	}
	record.CompletedAt = time.Now()
	record.Duration = time.Since(record.CreatedAt).Round(time.Millisecond).String()
	record.Status = "completed"
	record.ProcessState = "exited"
	st := s.agentStates[a.ID]
	st.Status = "IDLE"
	st.ActiveTask = ""
	st.ActiveTaskID = ""
	st.TaskStartTime = time.Time{}
	st.ProcessState = "exited"
	st.Attention = false
	s.reservedTokens -= reserve
	s.agentReserved[a.ID] -= reserve
	if result.UsageKnown {
		used := result.InputTokens + result.OutputTokens
		s.totalTokens += used
		st.TokensUsed += used
		s.promptTokens += result.InputTokens
		s.completionTokens += result.OutputTokens
		if s.tokensByModel == nil {
			s.tokensByModel = make(map[string]int64)
		}
		if s.tokensBySkill == nil {
			s.tokensBySkill = make(map[string]int64)
		}
		if model != "" {
			s.tokensByModel[model] += used
		}
		for _, sk := range result.Skills {
			s.tokensBySkill[sk] += used
		}
	} else {
		s.unverifiedTokens += reserve
		s.agentUnverified[a.ID] += reserve
		st.UsageKnown = false
	}
	if s.cfg.TokenSafeguard.MaxSessionTokens > 0 && !s.sessionBudgetAvailable(0) {
		s.circuitTripped = true
	}
	text := result.Output
	if err != nil {
		record.Status = "failed"
		record.Error = err.Error()
		st.Status = "ERROR"
		s.lastFailedTask = record
		s.lastFailedAgent = a.ID
		if errors.Is(err, provider.ErrIdle) {
			st.Status = "IDLE" // a hung run says nothing about the agent itself
		}
		text = fmt.Sprintf("󰀦 The task failed on agent %s (%s): %s\n\n%s", a.ID, a.App, err.Error(), s.errorSolutions(a.ID, err.Error()))
		kind := classifyFailure(err.Error())
		s.markFailure(a, kind, err.Error())
		if !record.Canceled {
			if next, ferr := s.failover(*record, req, kind); next != nil {
				text = fmt.Sprintf("󰑓 %s stopped (%s). %s continues the task as %s.", a.ID, clipTask(err.Error()), next.To, next.ID)
			} else if ferr != nil && kind != failOther {
				text += "\n\nNo other agent could take over: " + ferr.Error()
			}
		}
	}
	if record.Canceled {
		record.Status = "canceled"
		record.Error = "Canceled by user"
		st.Status = "IDLE"
		text = "Task canceled. Any changes already made have not been reverted."
	}
	if record.Status != "canceled" && req.kind == "" && !req.planOnly {
		task := req.routingTask
		if task == "" {
			task = req.Task
		}
		status, digest := memoryOutcome(record.Status, err, result.Output)
		s.memory.RecordOutcome(status, a.ID, task, digest, result.Skills, result.MCP)
	}
	statusNote := fmt.Sprintf("[%s] %s · duration %s · tokens %d · process exited cleanly", record.ID, record.Status, record.Duration, result.InputTokens+result.OutputTokens)
	if err != nil {
		statusNote = fmt.Sprintf("[%s] %s: %s · process exited with error", record.ID, record.Status, err.Error())
	}
	s.messageWithChannel("worker", a.ID, statusNote, "team")
	s.chatHistory[len(s.chatHistory)-1].Kind = "flow"
	s.saveMainChatHistoryLocked()
	s.drainQueue()
	if !req.internal {
		s.conversation("orchestrator", a.ID, text, "final")
	}
}

// taskPrompt builds the full context: memory, shared collaboration methodology, safety rules, and the task prompt.
func (s *Server) taskPrompt(a config.AgentConfig, req DelegateRequest) string {
	prompt := "Working directory: " + s.workspace(a) + "\n" + req.Task
	if req.kind == "chat" {
		return prompt
	}
	var b strings.Builder
	if mem := s.memory.Context(); mem != "" {
		b.WriteString(mem)
		b.WriteString("\n")
	}
	shared := s.cfg.SharedPrompt
	if shared == "" {
		shared = "Multi-agent collaborative methodology:\n- Coordinate through the Team Leader and respect component boundaries.\n- Make minimal, verified changes; test thoroughly.\n- To delegate a subtask to a peer: ohagents delegate --to <agent-id> --task '<instructions>'\n- Never execute destructive host commands (e.g. force-delete, force-push)."
	}
	b.WriteString(fmt.Sprintf("=== SHARED TEAM METHODOLOGY ===\nLead Orchestrator: %s\n%s\n", s.activeLeaderID, shared))
	var peers []string
	for _, peer := range s.cfg.Agents {
		if peer.IsEnabled() && peer.Role != "monitor" {
			info := peer.ID + " (" + peer.App
			if peer.Kind != "" {
				info += ", " + peer.Kind
			}
			info += ")"
			if peer.Summary != "" {
				info += ": " + peer.Summary
			}
			peers = append(peers, "- "+info)
		}
	}
	if len(peers) > 0 {
		b.WriteString("Teammates for delegation:\n" + strings.Join(peers, "\n") + "\n")
	}
	b.WriteString(toolPreference + "\n===============================\n\n")
	if rulesBlock := s.cfg.FormatRulesForAgent(a.ID); rulesBlock != "" {
		b.WriteString(rulesBlock)
	}

	s.mu.RLock()
	if s.pendingPlan != nil && len(s.pendingPlan.Steps) > 0 {
		var planB strings.Builder
		fmt.Fprintf(&planB, "Plan ID: %s | Status: %s | Goal: %s\n", s.pendingPlan.ID, s.pendingPlan.Status, s.pendingPlan.Prompt)
		for _, st := range s.pendingPlan.Steps {
			stStatus := "pending"
			if res, ok := s.pendingPlan.Results[st.ID]; ok {
				stStatus = res.Status
			}
			assigned := st.Agent
			if assigned == "" {
				assigned = st.Kind
			}
			fmt.Fprintf(&planB, "- [%s] %s (@%s): %s\n", stStatus, st.ID, assigned, st.Task)
		}
		b.WriteString(fmt.Sprintf("=== TEAM ACTIVE PLAN ===\n%s========================\n\n", planB.String()))
	}
	s.mu.RUnlock()
	basePrompt := a.BasePrompt
	if basePrompt == "" {
		basePrompt = a.Prompt
	}
	if basePrompt == "" && s.cfg.BasePrompts != nil {
		if p, ok := s.cfg.BasePrompts[a.ID]; ok {
			basePrompt = p
		} else if p, ok := s.cfg.BasePrompts[a.Name]; ok {
			basePrompt = p
		}
	}
	if basePrompt != "" {
		b.WriteString(fmt.Sprintf("=== AGENT BASE PROMPT (%s) ===\n%s\n===============================\n\n", a.ID, basePrompt))
	}
	if a.Instructions != "" {
		b.WriteString(fmt.Sprintf("=== AGENT INSTRUCTIONS (%s) ===\n%s\n===============================\n\n", a.ID, a.Instructions))
	}
	if len(s.cfg.Security.BlockedCommands) > 0 {
		b.WriteString(fmt.Sprintf("Security rules: Destructive commands (%s) are strictly blocked.\n\n", strings.Join(s.cfg.Security.BlockedCommands, ", ")))
	}
	b.WriteString(s.workerContext(a, req))
	b.WriteString(prompt)
	return b.String()
}
