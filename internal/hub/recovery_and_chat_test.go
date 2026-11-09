package hub

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
)

func TestReactivateAgentResetsErrorState(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{}, nil
	})
	s.agentStates["agy"].Status = "ERROR"
	s.agentStates["agy"].Attention = true
	s.agentStates["agy"].ActiveTask = "some old task"
	s.agentReserved["agy"] = 1000

	if err := s.ReactivateAgent("agy"); err != nil {
		t.Fatalf("ReactivateAgent failed: %v", err)
	}

	st := s.agentStates["agy"]
	if st.Status != "IDLE" || st.Attention || st.ActiveTask != "" {
		t.Fatalf("agent state was not reset properly: %+v", st)
	}
	if s.agentReserved["agy"] != 0 {
		t.Fatalf("reserved tokens not cleared: %d", s.agentReserved["agy"])
	}
}

func TestSolveFailedTaskInjectsUserSolution(t *testing.T) {
	var mu sync.Mutex
	var dispatchedTask string
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		mu.Lock()
		dispatchedTask = req.Prompt
		mu.Unlock()
		return provider.Result{Output: "success", UsageKnown: true, OutputTokens: 5}, nil
	})

	s.lastFailedTask = &TaskRecord{
		ID:   "task-fail-1",
		To:   "codex",
		Task: "write python server",
	}
	s.lastFailedAgent = "codex"

	userSolution := "use port 8080 and bind to 127.0.0.1"
	if err := s.SolveFailedTask(userSolution); err != nil {
		t.Fatalf("SolveFailedTask failed: %v", err)
	}

	// Wait a moment for async execution
	time.Sleep(50 * time.Millisecond)

	mu.Lock()
	captured := dispatchedTask
	mu.Unlock()

	if !strings.Contains(captured, "write python server") || !strings.Contains(captured, userSolution) {
		t.Fatalf("user solution was not injected into prompt: %q", captured)
	}
}

func TestMainChatPersistenceRestoresOnlyMainChat(t *testing.T) {
	tmpDir := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.Project.Root = tmpDir
	s := NewServer(cfg)
	defer s.Shutdown(context.Background())

	// Add various messages
	s.mu.Lock()
	s.conversation("user", "", "hello orchestrator", "user")
	s.conversation("orchestrator", s.activeLeaderID, "welcome", "final")
	// Telemetry message should NOT be in main chat persistence
	s.message("worker", "codex", "internal telemetry log")
	s.mu.Unlock()
	s.flushState()

	// Verify persistence file exists
	path := sessionStoragePath(tmpDir)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("persisted chat file was not created: %v", err)
	}

	// Create a new server for same project
	s2 := NewServer(cfg)
	defer s2.Shutdown(context.Background())

	s2.mu.RLock()
	defer s2.mu.RUnlock()
	if len(s2.chatHistory) < 2 {
		t.Fatalf("expected main chat messages to be restored, got %d", len(s2.chatHistory))
	}

	hasUser, hasFinal, hasInternalTelemetry := false, false, false
	for _, m := range s2.chatHistory {
		if m.Kind == "user" {
			hasUser = true
		}
		if m.Kind == "final" {
			hasFinal = true
		}
		if strings.Contains(m.Text, "internal telemetry log") {
			hasInternalTelemetry = true
		}
	}

	if !hasUser || !hasFinal {
		t.Fatalf("missing user or final messages in restored chat: %+v", s2.chatHistory)
	}
	if hasInternalTelemetry {
		t.Fatalf("worker telemetry was erroneously persisted: %+v", s2.chatHistory)
	}
}

func TestClearArchivesChatAndRestoreBringsBackPlan(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Project.Root = t.TempDir()
	s := NewServer(cfg)
	defer s.Shutdown(context.Background())
	s.mu.Lock()
	s.conversation("user", "", "build the thing", "user")
	s.pendingPlan = &taskPlan{Steps: []planStep{{ID: "step-1", Task: "do it"}}}
	s.saveMainChatHistoryLocked()
	s.mu.Unlock()
	s.flushState()

	s2 := NewServer(cfg) // exiting and reopening keeps the plan
	if s2.pendingPlan == nil {
		t.Fatal("pending plan was not restored after restart")
	}
	s2.Shutdown(context.Background())

	s.clearSession()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pendingPlan != nil || !strings.Contains(s.historyCommand("/history"), "build the thing") {
		t.Fatalf("clear did not archive: %q", s.historyCommand("/history"))
	}
	if reply := s.historyCommand("/restore 1"); !strings.Contains(reply, "/go") || s.pendingPlan == nil {
		t.Fatalf("restore failed: %q", reply)
	}
}

func TestHandleChatGracefulErrorNoHTTPErrors(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Project.Root = t.TempDir()
	s := NewServer(cfg)
	defer s.Shutdown(context.Background())

	// Disable all workers to force a routing failure
	s.mu.Lock()
	for i := range s.cfg.Agents {
		if s.cfg.Agents[i].Role == "worker" {
			f := false
			s.cfg.Agents[i].Enabled = &f
		}
	}
	s.mu.Unlock()

	body := strings.NewReader(`{"message":"@agy implement unit test"}`)
	req := httptest.NewRequest("POST", "/chat", body)
	w := httptest.NewRecorder()
	s.handleChat(w, req)

	// Must be 200 OK, not 409 Conflict or 500 Internal Server Error
	if w.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200 OK for handled error, got %d (body: %s)", w.Code, w.Body.String())
	}

	s.mu.RLock()
	defer s.mu.RUnlock()

	// Check that chat history contains user message and orchestrator response with solution options
	var hasUser, hasOrchestratorSolution bool
	for _, m := range s.chatHistory {
		if m.Kind == "user" && strings.Contains(m.Text, "@agy implement unit test") {
			hasUser = true
		}
		if m.Kind == "final" && m.Sender == "orchestrator" && strings.Contains(m.Text, "Recovery options") {
			hasOrchestratorSolution = true
		}
	}
	if !hasUser {
		t.Fatal("expected user message to be recorded in chat history")
	}
	if !hasOrchestratorSolution {
		t.Fatal("expected orchestrator recovery options to be posted in chat history")
	}
}

func TestSolveBlockedPlanStepWithMention(t *testing.T) {
	planExecuted := false
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		if req.Agent.ID == "agy" {
			planExecuted = true
			return provider.Result{Output: "done by agy"}, nil
		}
		return provider.Result{Output: "default"}, nil
	})

	s.mu.Lock()
	s.pendingPlan = &taskPlan{
		ID:            "plan-blocked-1",
		Status:        PlanBlocked,
		BlockedReason: "no available worker has a capable configured model",
		FailedStep:    "step-3",
		Steps: []planStep{
			{ID: "step-1", Agent: "codex", Task: "step 1 done"},
			{ID: "step-3", Agent: "invalid-agent", Task: "perform refactoring"},
		},
		Results: map[string]StepResult{
			"step-1": {StepID: "step-1", Status: "done", Output: "step 1 done"},
		},
	}
	s.mu.Unlock()

	// Use /solve mentioning @agy to redirect the blocked step
	if err := s.SolveFailedTask("please delegate to @agy to fix this"); err != nil {
		t.Fatalf("SolveFailedTask failed: %v", err)
	}

	// Wait briefly for execution
	time.Sleep(100 * time.Millisecond)

	s.mu.RLock()
	defer s.mu.RUnlock()
	if !planExecuted {
		t.Fatal("expected step to be executed on redirected agent agy")
	}
}

func TestResetAgentInChat(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{}, nil
	})

	s.mu.Lock()
	s.agentStates["agy"].Status = "ERROR"
	s.mu.Unlock()

	if err := s.startChat("/reset-agent agy"); err != nil {
		t.Fatalf("expected /reset-agent to succeed, got %v", err)
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.agentStates["agy"].Status != "IDLE" {
		t.Fatalf("expected agy status to be IDLE, got %s", s.agentStates["agy"].Status)
	}
}

func TestChatWithLeaderNeverBlockedByWorkerTokenLimit(t *testing.T) {
	var chatReceived bool
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		chatReceived = true
		return provider.Result{Output: "¡Listo!", UsageKnown: true, OutputTokens: 10}, nil
	})

	s.mu.Lock()
	for i := range s.cfg.Agents {
		if s.cfg.Agents[i].ID == s.activeLeaderID {
			s.cfg.Agents[i].TokenLimit = 500
		}
	}
	s.agentStates[s.activeLeaderID].TokensUsed = 800
	s.totalTokens = 800
	s.cfg.TokenSafeguard.MaxSessionTokens = 500000
	s.mu.Unlock()

	if err := s.startChat("hazlo"); err != nil {
		t.Fatalf("chat with leader must not be blocked by worker token limit: %v", err)
	}

	time.Sleep(50 * time.Millisecond)

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.circuitTripped {
		t.Fatal("circuit breaker must not trip when agent limit is exceeded while session has budget")
	}
	if !chatReceived {
		t.Fatal("chat message was not delivered to leader")
	}
}

func TestGoApprovalWithoutPendingPlanResumesChatApproval(t *testing.T) {
	var mu sync.Mutex
	var approvedPrompt string
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		mu.Lock()
		approvedPrompt = req.Prompt
		mu.Unlock()
		return provider.Result{Output: "Ejecutando plan...", UsageKnown: true, OutputTokens: 10}, nil
	})

	s.mu.Lock()
	s.pendingPlan = nil
	s.chatHistory = append(s.chatHistory,
		ChatMessage{Kind: "user", Sender: "user", Text: "haz un plan"},
		ChatMessage{Kind: "final", Sender: "orchestrator", Text: "¿Autorizas iniciar con la Fase 0?"},
	)
	s.mu.Unlock()

	if err := s.startChat("/go"); err != nil {
		t.Fatalf("expected /go to forward approval to leader when pendingPlan is nil, got: %v", err)
	}

	time.Sleep(50 * time.Millisecond)

	mu.Lock()
	captured := approvedPrompt
	mu.Unlock()

	if !strings.Contains(captured, "apruebo la propuesta y el plan planteado") {
		t.Fatalf("expected approval to be passed in prompt, got: %s", captured)
	}
}

func TestSolveWithoutFailedTaskDispatchesInstructionToLeader(t *testing.T) {
	var mu sync.Mutex
	var instructionPrompt string
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		mu.Lock()
		instructionPrompt = req.Prompt
		mu.Unlock()
		return provider.Result{Output: "Entendido, coordinando.", UsageKnown: true, OutputTokens: 10}, nil
	})

	s.mu.Lock()
	s.tasks = nil
	s.lastFailedTask = nil
	s.pendingPlan = nil
	s.mu.Unlock()

	if err := s.SolveFailedTask("por favor ejecuta con codex"); err != nil {
		t.Fatalf("SolveFailedTask should not fail when no failed task, got: %v", err)
	}

	time.Sleep(50 * time.Millisecond)

	mu.Lock()
	captured := instructionPrompt
	mu.Unlock()

	if !strings.Contains(captured, "por favor ejecuta con codex") {
		t.Fatalf("expected instruction to be dispatched to leader, got: %s", captured)
	}
}

func TestCircuitBreakerTripsOnlyOnSessionBudget(t *testing.T) {
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		return provider.Result{Output: "ok", UsageKnown: true, InputTokens: 50, OutputTokens: 50}, nil
	})

	s.mu.Lock()
	s.cfg.TokenSafeguard.MaxSessionTokens = 100000
	for i := range s.cfg.Agents {
		if s.cfg.Agents[i].ID == "codex" {
			s.cfg.Agents[i].TokenLimit = 100
		}
	}
	s.agentStates["codex"].TokensUsed = 150
	s.totalTokens = 150
	s.mu.Unlock()

	_, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "some task"})
	if err == nil {
		t.Fatal("expected dispatch to codex to fail due to agent limit")
	}

	s.mu.RLock()
	tripped := s.circuitTripped
	s.mu.RUnlock()
	if tripped {
		t.Fatal("circuit breaker must NOT trip on individual agent limit")
	}

	s.mu.Lock()
	s.totalTokens = 100000
	s.mu.Unlock()

	_, err = s.Dispatch(context.Background(), DelegateRequest{To: "leader", Task: "some leader task"})
	if err == nil {
		t.Fatal("expected dispatch to fail on session limit")
	}

	s.mu.RLock()
	tripped = s.circuitTripped
	s.mu.RUnlock()
	if !tripped {
		t.Fatal("circuit breaker MUST trip on session limit")
	}
}
