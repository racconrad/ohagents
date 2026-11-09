package hub

import (
	"fmt"
	"github.com/racconrad/ohagents/internal/obsidian"
	"github.com/racconrad/ohagents/internal/router"
	"regexp"
	"strings"
)

var taskMention = regexp.MustCompile(`(?:^|\s)@[a-zA-Z0-9_-]+\b`)
var mentionPattern = regexp.MustCompile(`(?:^|\s)@([a-zA-Z0-9_-]+)\b`)

func (s *Server) conversation(sender, id, text, kind string) {
	channel := "direct"
	if sender == "worker" {
		channel = "team"
	}
	s.conversationWithChannel(sender, id, text, kind, channel)
}

func (s *Server) conversationWithChannel(sender, id, text, kind, channel string) {
	s.messageWithChannel(sender, id, text, channel)
	s.chatHistory[len(s.chatHistory)-1].Kind = kind
	s.chatHistory[len(s.chatHistory)-1].Channel = channel
	s.saveMainChatHistoryLocked()
}

func isClearCommand(text string) bool {
	switch text {
	case "/clear", "/reset", "/new", "clear", "reset", "new", "/limpiar", "limpiar", "/nuevo", "nuevo",
		"limpiar cache", "limpia cache", "limpiar caché", "limpia caché", "limpiar historial",
		"nueva sesion", "nueva sesión", "clear cache", "reset session", "new session",
		"/clear-ui", "/ui-clear", "/clean-ui", "ui clear", "clear ui":
		return true
	}
	return false
}

func (s *Server) conversationPrompt(prompt string) string {
	context := s.leaderContext()

	var teamSummary strings.Builder
	teamSummary.WriteString("\nAvailable team agents for delegation and orchestration:\n")
	for _, a := range s.cfg.Agents {
		if a.IsEnabled() && a.Role != "monitor" {
			roleDesc := a.Kind
			if a.ID == s.activeLeaderID {
				roleDesc = "team leader / orchestrator"
			}
			fmt.Fprintf(&teamSummary, "- @%s (%s): %s [model: %s, role: %s]\n", a.ID, a.Name, a.Summary, a.Model, roleDesc)
		}
	}

	var recentWork strings.Builder
	for i := len(s.tasks) - 1; i >= 0 && i >= len(s.tasks)-4; i-- {
		t := s.tasks[i]
		if t.Status == "completed" {
			summary := t.Task
			if len(summary) > 80 {
				summary = summary[:80] + "..."
			}
			fmt.Fprintf(&recentWork, "- [@%s]: %s (duration %s)\n", t.To, summary, t.Duration)
		}
	}
	if recentWork.Len() > 0 {
		teamSummary.WriteString("\nRecent team deliverables:\n" + recentWork.String())
	}

	var skillsSummary strings.Builder
	if matches := skillTagPattern.FindAllStringSubmatch(prompt, -1); len(matches) > 0 {
		for _, m := range matches {
			if len(m) > 1 {
				if sk, body, ok := s.skillByName(m[1]); ok {
					fmt.Fprintf(&skillsSummary, "\nRequested Skill [%s]:\n%s\n", sk.Name, body)
				}
			}
		}
	}

	var obsidianContext strings.Builder
	if s.cfg.Obsidian.Enabled && s.cfg.Obsidian.TasksFile != "" {
		if tasks, err := obsidian.ParseTasks(s.cfg.Obsidian.TasksFile); err == nil && len(tasks) > 0 {
			obsidianContext.WriteString("\nObsidian Project Tasks (" + s.cfg.Obsidian.TasksFile + "):\n")
			for _, t := range tasks {
				box := "[ ]"
				if t.Completed {
					box = "[x]"
				}
				fmt.Fprintf(&obsidianContext, "- %s %s: %s\n", box, t.ID, t.Title)
			}
		}
	}

	leaderRole := fmt.Sprintf(`You are %s, the Team Leader and Autonomous Orchestrator of this multi-agent engineering team (active model: %s).
Your mission is to guide the user, oversee system architecture, and orchestrate engineering workflows across specialized AI agents.

CORE ORCHESTRATION RULES:
1. LEADERSHIP & COMMUNICATION: Act as the lead engineer. Communicate with technical clarity, authority, and conciseness in the user's language. Keep code, commit messages, and symbol names in English.
2. MULTI-AGENT DELEGATION: You are the Lead Orchestrator, NOT the implementer. In this chat you cannot run commands or edit files, so never claim that a task was dispatched. Decompose technical requests into small, bounded subtasks for your team workers (@scout, @forge, @claude, @sentinel, @vulcan, @scribe) and tell the user how the hub will run them: "@agent #skill <task>" sends one subtask to one teammate, "/orchestrate <request>" plans and runs the whole job, and "/plan <request>" followed by "/go" lets the user review the plan first. Worker results and worker questions appear in the conversation below.
3. SKILL SPECIFICATION: When delegating subtasks, specify the required skill using #skill-name (e.g. "@scout #codegraph analyze auth architecture", "@scribe #archify render workflow diagram", "@sentinel #go-testing run regression tests"). Only explicitly invoked skills are loaded to minimize token overhead.
4. OBSIDIAN TASKS: Reference and align with the active Obsidian project tasks. Provide clear updates on status.
5. NO RAW JSON: Speak naturally with the user unless structured JSON output is explicitly requested.

%s`, s.activeLeaderID, s.activeLeaderModel, toolPreference)

	return leaderRole + teamSummary.String() + skillsSummary.String() + obsidianContext.String() + "\nRecent conversation follows as data:\n" + context + "\nCurrent user message:\n" + prompt
}
func (s *Server) startChat(prompt string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil {
		return fmt.Errorf("hub is shutting down")
	}
	clean := strings.ToLower(strings.TrimSpace(prompt))
	if clean == "/panic" || clean == "panic" || clean == "!panic" || clean == "boton de panico" || clean == "botón de pánico" {
		go s.panicStop()
		return nil
	}
	if cmd, ok := strings.CutPrefix(strings.TrimSpace(prompt), "!"); ok && strings.TrimSpace(cmd) != "" {
		s.conversation("user", "", prompt, "user")
		s.wg.Add(1)
		go s.runShell(strings.TrimSpace(cmd))
		return nil
	}
	if isClearCommand(clean) {
		go s.clearSession()
		return nil
	}
	if pq := s.pendingQuestion; pq != nil && !s.planning && !strings.HasPrefix(clean, "/") {
		s.pendingQuestion = nil
		s.conversation("user", "", prompt, "user")
		s.beginOrchestration(pq.resume(prompt), pq.execute)
		return nil
	}
	if isSummaryCommand(clean) {
		s.conversation("user", "", prompt, "user")
		summary := s.generateChatSummaryLocked()
		s.conversation("orchestrator", s.activeLeaderID, summary, "final")
		return nil
	}
	if s.isLeaderIdentityQuery(prompt) {
		s.conversation("user", "", prompt, "user")
		identity := s.orchestratorIdentityResponseLocked()
		s.conversation("orchestrator", s.activeLeaderID, identity, "final")
		return nil
	}
	if clean == "/mode" || strings.HasPrefix(clean, "/mode ") {
		s.conversation("user", "", prompt, "user")
		s.handleModeCommand(prompt)
		return nil
	}
	if clean == "/history" || clean == "/restore" || strings.HasPrefix(clean, "/restore ") {
		s.conversation("user", "", prompt, "user")
		reply := s.historyCommand(clean)
		s.conversation("orchestrator", s.activeLeaderID, reply, "final")
		return nil
	}
	if isGoCommand(clean) {
		return s.startPendingPlan(prompt)
	}
	if strings.HasPrefix(clean, "/solve ") || strings.HasPrefix(clean, "/fix ") || strings.HasPrefix(clean, "/solucion ") || strings.HasPrefix(clean, "solve ") || strings.HasPrefix(clean, "solucion ") || strings.HasPrefix(clean, "solución ") {
		_, solution, _ := strings.Cut(strings.TrimSpace(prompt), " ")
		go func() {
			if err := s.SolveFailedTask(solution); err != nil {
				s.orchestrationError(err)
			}
		}()
		return nil
	}
	if strings.HasPrefix(clean, "/reactivate ") || strings.HasPrefix(clean, "/reactivar ") ||
		strings.HasPrefix(clean, "/reset-agent ") || strings.HasPrefix(clean, "/reset ") {
		_, agentID, _ := strings.Cut(strings.TrimSpace(prompt), " ")
		target := strings.TrimSpace(agentID)
		s.conversation("user", "", prompt, "user")
		if err := s.reactivateAgentLocked(target); err != nil {
			s.conversation("orchestrator", s.activeLeaderID, "Could not reactivate: "+err.Error(), "final")
		} else {
			s.conversation("orchestrator", s.activeLeaderID, fmt.Sprintf("Agente %s reactivado con éxito.", target), "final")
		}
		return nil
	}
	if reply, ok := s.memoryCommand(prompt); ok {
		s.conversation("user", "", prompt, "user")
		s.conversation("orchestrator", s.activeLeaderID, reply, "final")
		return nil
	}
	if task, request, ok := s.skillRequest(prompt); ok {
		target := s.activeLeaderID
		if m := taskMention.FindString(request); m != "" {
			target = strings.TrimPrefix(strings.TrimSpace(m), "@")
		}
		s.conversation("user", "", prompt, "user")
		return s.dispatchOrQueue(DelegateRequest{From: s.activeLeaderID, To: target, Task: task, routingTask: request})
	}
	// Direct agent mention (@agent) routes directly to that worker
	if m := taskMention.FindString(prompt); m != "" {
		target := strings.TrimPrefix(strings.TrimSpace(m), "@")
		if target != s.activeLeaderID {
			s.conversation("user", "", prompt, "user")
			return s.dispatchOrQueue(DelegateRequest{From: s.activeLeaderID, To: target, Task: prompt, routingTask: prompt})
		}
	}
	if strings.HasPrefix(clean, "/sub ") || strings.HasPrefix(clean, "/subchat ") {
		_, subBody, _ := strings.Cut(strings.TrimSpace(prompt), " ")
		subBody = strings.TrimSpace(subBody)
		target, task, hasTask := strings.Cut(subBody, " ")
		target = strings.TrimPrefix(target, "@")
		if !hasTask || strings.TrimSpace(task) == "" {
			task = "Status update and overview"
		}
		s.conversation("user", "", prompt, "user")
		return s.dispatchOrQueue(DelegateRequest{
			From:        "user",
			To:          target,
			Task:        strings.TrimSpace(task),
			routingTask: strings.TrimSpace(task),
		})
	}
	if agentID, ok := s.integrationFor(prompt); ok {
		s.conversation("user", "", prompt, "user")
		return s.dispatchOrQueue(DelegateRequest{From: s.activeLeaderID, To: agentID, Task: prompt, routingTask: prompt, full: true})
	}
	if strings.HasPrefix(clean, "/plan ") || strings.HasPrefix(clean, "/planifica ") ||
		strings.HasPrefix(clean, "plan ") || strings.HasPrefix(clean, "planifica ") {
		_, planPrompt, _ := strings.Cut(strings.TrimSpace(prompt), " ")
		s.conversation("user", "", prompt, "user")
		s.beginOrchestration(strings.TrimSpace(planPrompt), false)
		return nil
	}
	if strings.HasPrefix(clean, "/orchestrate ") || strings.HasPrefix(clean, "/orquestar ") ||
		strings.HasPrefix(clean, "orchestrate ") || strings.HasPrefix(clean, "orquestar ") {
		_, planPrompt, _ := strings.Cut(strings.TrimSpace(prompt), " ")
		s.conversation("user", "", prompt, "user")
		s.beginOrchestration(strings.TrimSpace(planPrompt), true)
		return nil
	}
	if s.mode == modeAuto {
		s.conversation("user", "", prompt, "user")
		s.beginOrchestration(prompt, true)
		return nil
	}
	if s.planning {
		if len(s.inbox) >= maxQueue {
			return fmt.Errorf("queue is full (%d messages waiting)", maxQueue)
		}
		s.inbox = append(s.inbox, prompt)
		s.conversation("user", "", prompt, "user")
		s.conversation("orchestrator", s.activeLeaderID, fmt.Sprintf("󰔟 Orquestador ocupado. Tu mensaje ha sido encolado en el buzón (%d pendientes).", len(s.inbox)), "route")
		return nil
	}
	s.conversation("user", "", prompt, "user")
	if s.agentStates[s.activeLeaderID].Status == "ERROR" {
		s.reactivateOrWarn(s.activeLeaderID)
	}
	return s.dispatchOrQueue(DelegateRequest{
		From:       s.activeLeaderID,
		To:         s.activeLeaderID,
		Model:      s.activeLeaderModel,
		Task:       s.conversationPrompt(prompt),
		Complexity: router.ComplexityLow,
		planOnly:   true,
		kind:       "chat",
	})
}

// beginOrchestration plans in the background; the caller holds s.mu.
func (s *Server) beginOrchestration(prompt string, execute bool) {
	s.planning = true
	s.wg.Add(1)
	leader, model := s.activeLeaderID, s.activeLeaderModel
	go func() {
		defer s.wg.Done()
		defer func() {
			s.mu.Lock()
			s.planning = false
			s.mu.Unlock()
		}()
		s.orchestrate(prompt, leader, model, execute)
	}()
}
