package hub

import (
	"context"
	"github.com/racconrad/ohagents/internal/config"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLeaderIdentityAndSmalltalkQueries(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents = []config.AgentConfig{
		{ID: "codex", Name: "Forge", Role: "leader", Model: "gpt-6.1-sol", Models: []config.ModelConfig{{ID: "gpt-6.1-sol"}}},
		{ID: "agy", Name: "Scout", Role: "worker", Kind: "coder", Model: "gemini-flash", Summary: "everyday coding"},
		{ID: "agy-coder", Name: "Pixel", Role: "worker", Kind: "coder", Model: "gemini-flash", Summary: "unit tests and refactoring"},
	}
	s := NewServer(cfg)
	s.check = func(config.AgentConfig) error { return nil }
	defer s.Shutdown(context.Background())

	for _, query := range []string{
		"quien es el orquestador",
		"quién es el orquestador",
		"quien es el lider",
		"who is the orchestrator",
		"quien es oruqetsador",
	} {
		if !s.isLeaderIdentityQuery(query) {
			t.Errorf("expected %q to be recognized as leader identity query", query)
		}
	}

	resp := s.orchestratorIdentityResponse()
	if !strings.Contains(resp, "Forge") || !strings.Contains(resp, "codex") || !strings.Contains(resp, "Scout") {
		t.Fatalf("identity response missing key details: %s", resp)
	}

	err := s.startChat("quien es el orquestador")
	if err != nil {
		t.Fatalf("startChat failed: %v", err)
	}
	s.mu.RLock()
	last := s.chatHistory[len(s.chatHistory)-1]
	s.mu.RUnlock()
	if !strings.Contains(last.Text, "Forge") {
		t.Fatalf("expected last message to contain leader identity, got: %s", last.Text)
	}
}

func TestChatSummaryGeneration(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents = []config.AgentConfig{
		{ID: "codex", Name: "Forge", Role: "leader", Model: "gpt-6.1-sol"},
		{ID: "agy", Name: "Scout", Role: "worker", Model: "gemini-flash"},
	}
	s := NewServer(cfg)
	s.check = func(config.AgentConfig) error { return nil }
	defer s.Shutdown(context.Background())

	for _, cmd := range []string{"/summary", "/resume", "/resumen", "resume chat", "resumen de sesion"} {
		if !isSummaryCommand(cmd) {
			t.Errorf("expected %q to be recognized as summary command", cmd)
		}
	}

	summary := s.generateChatSummary()
	if !strings.Contains(summary, "Resumen de Sesión") || !strings.Contains(summary, "Forge") {
		t.Fatalf("summary missing expected headers: %s", summary)
	}

	err := s.startChat("/summary")
	if err != nil {
		t.Fatalf("startChat /summary failed: %v", err)
	}
	s.mu.RLock()
	last := s.chatHistory[len(s.chatHistory)-1]
	s.mu.RUnlock()
	if !strings.Contains(last.Text, "Resumen de Sesión") {
		t.Fatalf("expected chat history to receive summary, got: %s", last.Text)
	}
}

func TestAgentResetEndpoint(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents = []config.AgentConfig{
		{ID: "agy", Name: "Scout", Role: "worker", Model: "gemini-flash"},
	}
	s := NewServer(cfg)
	defer s.Shutdown(context.Background())

	s.agentStates["agy"].Status = "ERROR"

	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/agents/reset", strings.NewReader(`{"agent_id":"agy"}`))
	s.handleAgentReset(w, r)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d: %s", w.Code, w.Body.String())
	}
	if s.agentStates["agy"].Status != "IDLE" {
		t.Fatalf("expected status IDLE, got %s", s.agentStates["agy"].Status)
	}
}

func TestBalancePlanAssignments(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents = []config.AgentConfig{
		{ID: "codex", Role: "leader"},
		{ID: "agy", Role: "worker", Kind: "coder"},
		{ID: "agy-coder", Role: "worker", Kind: "coder"},
		{ID: "claude", Role: "worker", Kind: "reviewer"},
	}
	s := NewServer(cfg)
	defer s.Shutdown(context.Background())

	plan := taskPlan{
		Steps: []planStep{
			{ID: "step-1", Agent: "agy", Task: "Core edits"},
			{ID: "step-2", Agent: "agy", Task: "Write unit tests"},
			{ID: "step-3", Agent: "agy", Task: "Code review", Kind: "reviewer"},
		},
	}

	s.balancePlan(&plan)

	// Since all steps were assigned to "agy", balancePlan should distribute them
	agentsUsed := map[string]bool{}
	for _, st := range plan.Steps {
		agentsUsed[st.Agent] = true
	}
	if len(agentsUsed) <= 1 {
		t.Fatalf("expected plan to be distributed across multiple agents, got %v", plan.Steps)
	}
	if plan.Steps[2].Agent != "claude" {
		t.Fatalf("expected reviewer step to match claude kind, got %s", plan.Steps[2].Agent)
	}
}

func TestWorkerErrorSolutions(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents = []config.AgentConfig{
		{ID: "codex", Name: "Forge", Role: "leader", Model: "gpt-6.1-sol"},
		{ID: "agy", Name: "Scout", Role: "worker", Model: "gemini-flash"},
		{ID: "agy-coder", Name: "Pixel", Role: "worker", Model: "gemini-flash"},
	}
	s := NewServer(cfg)
	defer s.Shutdown(context.Background())

	sol := s.errorSolutions("agy", "CLI exited with status 1: token limit exceeded")
	if !strings.Contains(sol, "Pixel") || !strings.Contains(sol, "/reset-agent agy") || !strings.Contains(sol, "/tokens") {
		t.Fatalf("expected rich error solutions, got:\n%s", sol)
	}
}

func TestKeepRemainingResumesWithoutReplanning(t *testing.T) {
	s := &Server{}
	plan := taskPlan{Steps: []planStep{{ID: "a", Task: "first"}, {ID: "b", Task: "second", DependsOn: []string{"a"}}}}
	s.keepRemaining(plan, map[string]TaskRecord{"a": {Output: "result-a"}})
	if s.pendingPlan == nil || len(s.pendingPlan.Steps) != 1 || s.pendingPlan.Steps[0].ID != "b" || len(s.pendingPlan.Steps[0].DependsOn) != 0 || !strings.Contains(s.pendingPlan.Steps[0].Task, "result-a") {
		t.Fatalf("unexpected pending plan: %+v", s.pendingPlan)
	}
}

func TestClipOutputHeadAndTail(t *testing.T) {
	short := "short output"
	if clipOutput(short) != short {
		t.Fatalf("expected short output unchanged, got: %s", clipOutput(short))
	}

	large := strings.Repeat("A", 5000) + "MIDDLE" + strings.Repeat("Z", 5000)
	clipped := clipOutput(large)
	if len(clipped) > 8200 {
		t.Fatalf("clipped output too long: %d bytes", len(clipped))
	}
	if !strings.HasPrefix(clipped, "AAAA") {
		t.Fatalf("clipped output should preserve head: %s", clipped[:50])
	}
	if !strings.HasSuffix(clipped, "ZZZZ") {
		t.Fatalf("clipped output should preserve tail: %s", clipped[len(clipped)-50:])
	}
	if !strings.Contains(clipped, "bytes omitted for efficiency") {
		t.Fatalf("clipped output should have omission marker: %s", clipped)
	}
}
