package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/memory"
	"github.com/racconrad/ohagents/internal/provider"
	"github.com/racconrad/ohagents/internal/usage"
	"maps"
	"net"
	"net/http"
	"strings"
	"time"
)

func NewServer(cfg *config.Config) *Server {
	ctx, cancel := context.WithCancel(context.Background())
	s := &Server{cfg: cfg, agentStates: make(map[string]*AgentState), tasks: []TaskRecord{}, chatHistory: []ChatMessage{}, agentReserved: map[string]int64{}, agentUnverified: map[string]int64{}, runs: map[string]context.CancelFunc{}, runner: provider.Runner{}, check: provider.Check, ctx: ctx, cancel: cancel, usage: usage.NewCache(), memory: memory.Open(cfg.Project.Root), attached: map[string]time.Time{}, effortOverride: map[string]string{}, mode: modePlan, tokensByModel: make(map[string]int64), tokensBySkill: make(map[string]int64), idleTimeout: defaultIdleTimeout, quotaApprovals: make(map[string]string)}
	for _, a := range cfg.Agents {
		s.agentStates[a.ID] = newAgentState(a)
		if a.Role == "leader" {
			s.activeLeaderID = a.ID
			s.activeLeaderModel = a.Model
		}
	}
	if cfg.Orchestrator.AgentID != "" {
		s.activeLeaderID = cfg.Orchestrator.AgentID
		if a, ok := s.agent(cfg.Orchestrator.AgentID); ok {
			s.activeLeaderModel = a.Model
		}
	}
	if cfg.Orchestrator.Model != "" {
		s.activeLeaderModel = cfg.Orchestrator.Model
	}
	for id, st := range s.agentStates {
		st.Role = "worker"
		if id == s.activeLeaderID {
			st.Role = "leader"
		}
	}
	s.loadMainChatHistory()
	s.loadProviderSessions()
	s.loadRuntimeState()
	s.message("system", s.activeLeaderID, "Ready. CLI readiness is not authentication; provider errors are shown with each task.")
	s.wg.Add(1)
	go s.queueLoop()
	s.wg.Add(1)
	go s.persistLoop()
	return s
}
func (s *Server) resolveAgentID(id string) string {
	id = strings.TrimPrefix(strings.TrimSpace(id), "@")
	if id == "leader" || id == "orchestrator" {
		return s.activeLeaderID
	}
	if s.cfg != nil {
		for _, a := range s.cfg.Agents {
			if strings.EqualFold(a.ID, id) || (a.Name != "" && strings.EqualFold(a.Name, id)) {
				return a.ID
			}
		}
	}
	return id
}

func (s *Server) agent(id string) (config.AgentConfig, bool) {
	id = s.resolveAgentID(id)
	for _, a := range s.cfg.Agents {
		if a.ID == id {
			return a, true
		}
	}
	return config.AgentConfig{}, false
}
func (s *Server) message(sender, id, text string) {
	channel := "team"
	if sender == "user" || sender == "orchestrator" {
		channel = "direct"
	}
	s.messageWithChannel(sender, id, text, channel)
}

func (s *Server) messageWithChannel(sender, id, text, channel string) {
	if channel == "" {
		channel = "team"
		if sender == "user" || sender == "orchestrator" {
			channel = "direct"
		}
	}
	s.markDirty()
	s.chatHistory = append(s.chatHistory, ChatMessage{Kind: "telemetry", ID: fmt.Sprintf("msg-%d", time.Now().UnixNano()), Sender: sender, AgentID: id, Text: text, CreatedAt: time.Now(), Channel: channel})
}

// Handler returns the hub HTTP handler for in-process servers and tests.
func (s *Server) Handler() http.Handler { return s.handler() }

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/status", s.handleStatus)
	mux.HandleFunc("/delegate", s.handleDelegate)
	mux.HandleFunc("/chat", s.handleChat)
	mux.HandleFunc("/stream", s.handleStream)
	mux.HandleFunc("/chat/summary", s.handleChatSummary)
	mux.HandleFunc("/chat/resume", s.handleChatSummary)
	mux.HandleFunc("/leader/switch", s.handleLeaderSwitch)
	mux.HandleFunc("/rules", s.handleRules)
	mux.HandleFunc("/tasks", s.handleTasksList)
	mux.HandleFunc("/tokens/reset", s.handleTokenReset)
	mux.HandleFunc("/panic", s.handlePanic)
	mux.HandleFunc("/queue/cancel", s.handleQueueCancel)
	mux.HandleFunc("/session/clear", s.handleSessionClear)
	mux.HandleFunc("/session/reset", s.handleSessionClear)
	mux.HandleFunc("/agents/attach", s.handleAgentAttach)
	mux.HandleFunc("/agents/session", s.handleAgentSession)
	mux.HandleFunc("/tasks/cancel", s.handleTaskCancel)
	mux.HandleFunc("/tasks/wait", s.handleTaskWait)
	mux.HandleFunc("/tasks/peek", s.handleTaskPeek)
	mux.HandleFunc("/tasks/cleanup", s.handleTasksCleanup)
	mux.HandleFunc("/agents/configure", s.handleAgentConfigure)
	mux.HandleFunc("/agents/add", s.handleAgentAdd)
	mux.HandleFunc("/agents/reset", s.handleAgentReset)
	mux.HandleFunc("/agents/reactivate", s.handleAgentReactivate)
	mux.HandleFunc("/tasks/solve", s.handleTaskSolve)
	mux.HandleFunc("/skills", s.handleSkills)
	mux.HandleFunc("/mcp", s.handleMCP)
	mux.HandleFunc("/mcp/refresh", s.handleMCPRefresh)
	mux.HandleFunc("/worktrees/diff", s.handleWorktreeDiff)
	mux.HandleFunc("/quota/approve", s.handleQuotaApprove)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != "" {
			http.Error(w, "browser origins are not allowed", http.StatusForbidden)
			return
		}
		limit := int64(64 << 10)
		if r.URL.Path == "/delegate" {
			limit = 2 << 20 // room for a 1 MiB task_file prompt after JSON escaping
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		mux.ServeHTTP(w, r)
	})
}
func (s *Server) Start() error {
	addr := s.cfg.Hub.Listen
	if addr == "" {
		addr = "127.0.0.1:9099"
	}
	if !strings.HasPrefix(addr, "127.0.0.1:") && !strings.HasPrefix(addr, "localhost:") {
		return fmt.Errorf("hub must bind to localhost")
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	return s.Serve(listener)
}
func (s *Server) Serve(listener net.Listener) error {
	s.mu.Lock()
	s.httpServer = &http.Server{Handler: s.handler(), ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, ReadHeaderTimeout: 3 * time.Second}
	server := s.httpServer
	s.mu.Unlock()
	go s.suggestEnvironment()
	return server.Serve(listener)
}
func (s *Server) Shutdown(ctx context.Context) error {
	s.mu.Lock()
	s.cancel()
	server := s.httpServer
	s.mu.Unlock()
	var err error
	if server != nil {
		err = server.Shutdown(ctx)
	}
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-ctx.Done():
		err = ctx.Err()
	}
	s.flushState()
	return err
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "active_leader": s.activeLeaderID, "circuit_tripped": s.circuitTripped, "total_tokens": s.totalTokens})
}
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	connections := map[string]string{}
	for _, a := range s.cfg.Agents {
		switch {
		case !a.IsEnabled():
			connections[a.ID] = "disabled"
		case s.check(a) != nil:
			connections[a.ID] = "unavailable"
		default:
			connections[a.ID] = "cli_ready"
		}
	}
	query := parseStatusQuery(r)
	gitTrees := s.gitWorktrees()
	s.mu.Lock()
	states := []AgentState{}
	for _, a := range s.cfg.Agents {
		st := s.agentStates[a.ID]
		// Watchdog: normalize orphaned WORKING status if no process run is active
		if st.Status == "WORKING" {
			if st.ActiveTaskID == "" || s.runs[st.ActiveTaskID] == nil {
				st.Status = "IDLE"
				st.ActiveTask = ""
				st.ActiveTaskID = ""
				st.Attention = false
			}
		}
		st.Connection = connections[a.ID]
		st.Workspace = s.workspace(a)
		st.ReservedTokens = s.agentReserved[a.ID]
		st.UnverifiedTokens = s.agentUnverified[a.ID]
		st.Attached = s.attachedActive(a.ID)
		st.EffortOverride, st.Effort = s.effortOverride[a.ID], a.EffortOf(st.Model)
		st.Attention = st.Status == "WORKING" && !st.LastActivityAt.IsZero() && time.Since(st.LastActivityAt) > 90*time.Second
		st.Rules = append([]string(nil), a.Rules...)
		st.Tools = s.cfg.AssignedToolNames(a.ID)
		view := *st
		view.Activity = st.Activity.snapshot(st.Status)
		states = append(states, view)
	}
	sortByPriority(states)
	planStartStr := ""
	if !s.planStartedAt.IsZero() {
		planStartStr = s.planStartedAt.Format(time.RFC3339)
	}
	tokenBreakdown := map[string]any{
		"by_model":          maps.Clone(s.tokensByModel),
		"by_skill":          maps.Clone(s.tokensBySkill),
		"prompt_tokens":     s.promptTokens,
		"completion_tokens": s.completionTokens,
	}
	payload := map[string]any{"agents": states, "active_leader_id": s.activeLeaderID, "active_leader_model": s.activeLeaderModel, "total_tokens": s.totalTokens, "max_tokens": s.cfg.TokenSafeguard.MaxSessionTokens, "reserved_tokens": s.reservedTokens, "unverified_tokens": s.unverifiedTokens, "usage_known": s.unverifiedTokens == 0, "circuit_tripped": s.circuitTripped, "terminal_mode": "standalone", "planning": s.planning, "mode": s.mode, "flow": append([]FlowStep(nil), s.flow...), "pending_plan": s.pendingPlan != nil, "queue": s.queueView(), "project_root": s.projectRoot(), "provider_usage": s.usage.Get(s.providers()), "worktrees": s.annotateWorktrees(gitTrees), "plan_started_at": planStartStr, "plan_duration": s.planDuration, "token_breakdown": tokenBreakdown, "rules": s.cfg.Rules}
	s.addStatusLists(payload, query)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, payload)
}

func (s *Server) providers() []string {
	seen := map[string]bool{}
	var names []string
	for _, a := range s.cfg.Agents {
		p := strings.ToLower(strings.TrimSpace(a.App))
		if p != "" && !seen[p] {
			seen[p] = true
			names = append(names, p)
		}
	}
	return names
}

// panicStop terminates all active runs, clears queued tasks, and halts working agents.
func (s *Server) panicStop() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, cancel := range s.runs {
		cancel()
	}
	s.runs = map[string]context.CancelFunc{}

	for i := range s.tasks {
		if s.tasks[i].Status == "running" || s.tasks[i].Status == "queued" {
			s.tasks[i].Status = "canceled"
			s.tasks[i].Error = "Panic stop triggered"
			s.tasks[i].CompletedAt = time.Now()
			s.tasks[i].ProcessState = "killed"
		}
	}

	s.planning = false
	s.queue, s.inbox, s.pendingPlan = nil, nil, nil

	for id, st := range s.agentStates {
		if st.Status == "WORKING" {
			st.Status = "IDLE"
			st.ActiveTask = ""
			st.ActiveTaskID = ""
			st.ProcessState = "stopped"
			st.Attention = false
		}
		s.agentReserved[id] = 0
	}
	s.reservedTokens = 0

	s.message("system", s.activeLeaderID, "󰀦 PANIC STOP: All active tasks and executions were halted.")
	s.conversation("orchestrator", s.activeLeaderID, "󰀦 Botón de pánico activado: Todas las tareas en ejecución y agentes han sido detenidos de inmediato.", "final")
}

// clearSession resets chat history, tokens, and ephemeral memory context to prevent cache accumulation.
func (s *Server) clearSession() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.archiveChatLocked()
	s.chatHistory = []ChatMessage{}
	s.flow, s.pendingPlan, s.pendingQuestion = nil, nil, nil
	s.totalTokens = 0
	s.unverifiedTokens = 0
	s.promptTokens = 0
	s.completionTokens = 0
	s.tokensByModel = make(map[string]int64)
	s.tokensBySkill = make(map[string]int64)
	s.planStartedAt = time.Time{}
	s.planDuration = ""
	s.circuitTripped = false
	for id, st := range s.agentStates {
		st.TokensUsed = 0
		st.UsageKnown = true
		s.agentUnverified[id] = 0
	}
	if s.memory != nil {
		_ = s.memory.Forget()
	}
	s.clearPersistedChat()
	s.clearProviderSessionsLocked()
	s.message("system", s.activeLeaderID, "Session reset: conversation history, token counters, and memory cache cleared.")
	s.conversation("orchestrator", s.activeLeaderID, "Sesión reiniciada con éxito. Historial, caché de contexto y contadores de tokens han sido limpiados para no acumular caché.", "final")
}
