package hub

import (
	"context"
	"github.com/racconrad/ohagents/internal/provider"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGreetingDispatchesToOrchestrator(t *testing.T) {
	calls := make(chan provider.Request, 2)
	s := executionServer(t, func(_ context.Context, r provider.Request) (provider.Result, error) {
		calls <- r
		return provider.Result{Output: "Hola, ¿en qué puedo ayudarte hoy?", UsageKnown: true}, nil
	})
	if err := s.startChat("hola"); err != nil {
		t.Fatal(err)
	}
	s.mu.RLock()
	id := s.tasks[0].ID
	s.mu.RUnlock()
	waitTask(t, s, id)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call to orchestrator, got %d", len(calls))
	}
	r := <-calls
	if r.Agent.ID != "leader" || !r.PlanOnly {
		t.Fatalf("greeting was not routed to leader orchestrator: %+v", r)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	last := s.chatHistory[len(s.chatHistory)-1]
	if last.Kind != "final" || !strings.Contains(last.Text, "Hola") {
		t.Fatalf("unexpected greeting reply: %+v", last)
	}
}
func TestQuestionUsesPrincipalOnceWithoutPlanner(t *testing.T) {
	calls := make(chan provider.Request, 2)
	s := executionServer(t, func(_ context.Context, r provider.Request) (provider.Result, error) {
		calls <- r
		return provider.Result{Output: "A concise explanation.", UsageKnown: true}, nil
	})
	if err := s.startChat("¿Qué es una interfaz?"); err != nil {
		t.Fatal(err)
	}
	s.mu.RLock()
	id := s.tasks[0].ID
	s.mu.RUnlock()
	waitTask(t, s, id)
	if len(calls) != 1 {
		t.Fatalf("got %d provider calls", len(calls))
	}
	r := <-calls
	if r.Agent.ID != "leader" || !r.PlanOnly || strings.Contains(r.Prompt, "Return only one JSON") {
		t.Fatalf("question routed through planner: %+v", r)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if last := s.chatHistory[len(s.chatHistory)-1]; last.Kind != "final" || last.Text != "A concise explanation." {
		t.Fatalf("wrong reply: %+v", last)
	}
}
func TestExplicitWorkerMentionRoutesToWorker(t *testing.T) {
	calls := make(chan provider.Request, 2)
	s := executionServer(t, func(_ context.Context, r provider.Request) (provider.Result, error) {
		calls <- r
		return provider.Result{Output: "done", UsageKnown: true}, nil
	})
	if err := s.startChat("@codex Implement a search filter"); err != nil {
		t.Fatal(err)
	}
	s.mu.RLock()
	id := s.tasks[0].ID
	s.mu.RUnlock()
	waitTask(t, s, id)
	if len(calls) != 1 || (<-calls).Agent.ID != "codex" {
		t.Fatal("explicit worker task did not route to worker")
	}
}

func TestConversationalTaskRoutesToOrchestrator(t *testing.T) {
	calls := make(chan provider.Request, 2)
	s := executionServer(t, func(_ context.Context, r provider.Request) (provider.Result, error) {
		calls <- r
		return provider.Result{Output: "I can orchestrate this task across the team.", UsageKnown: true}, nil
	})
	if err := s.startChat("Implement a search filter"); err != nil {
		t.Fatal(err)
	}
	s.mu.RLock()
	id := s.tasks[0].ID
	s.mu.RUnlock()
	waitTask(t, s, id)
	if len(calls) != 1 {
		t.Fatalf("expected 1 call, got %d", len(calls))
	}
	r := <-calls
	if r.Agent.ID != "leader" || !r.PlanOnly {
		t.Fatalf("general prompt without @agent was not routed to orchestrator: %+v", r)
	}
}

func TestPlanRequestDoesNotExecuteWorkers(t *testing.T) {
	calls := make(chan provider.Request, 3)
	s := executionServer(t, func(_ context.Context, r provider.Request) (provider.Result, error) {
		calls <- r
		return provider.Result{Output: `{"steps":[{"id":"one","task":"Inspect the existing implementation","depends_on":[]}]}`, UsageKnown: true}, nil
	})
	if err := s.startChat("/plan Haz un plan para refactorizar auth"); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(2 * time.Second)
	for {
		s.mu.RLock()
		active := s.planning
		s.mu.RUnlock()
		if !active {
			break
		}
		select {
		case <-deadline:
			t.Fatal("plan did not finish")
		case <-time.After(time.Millisecond):
		}
	}
	if len(calls) != 1 {
		t.Fatalf("planning-only request invoked %d providers", len(calls))
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	last := s.chatHistory[len(s.chatHistory)-1]
	if last.Kind != "final" || !strings.Contains(last.Text, "Inspect the existing implementation") || strings.HasPrefix(last.Text, "{") {
		t.Fatalf("unfriendly plan reply: %+v", last)
	}
}

func TestDirectOrchestratorConversationWithoutIntentGuessing(t *testing.T) {
	prompts := []string{
		"Haz un plan para refactorizar auth",
		"reviza obsdiann dime el plan pendiente que estaba escrtio",
		"dime qué tareas hay pendientes",
		"revisa las notas del proyecto",
		"muestra el estado actual",
		"necesito que el parser soporte archivos grandes",
		"puedes arreglar el login que falla en móvil?",
		"ok perfecto",
		"hay algún test para el parser?",
	}
	for _, prompt := range prompts {
		calls := make(chan provider.Request, 1)
		s := executionServer(t, func(_ context.Context, r provider.Request) (provider.Result, error) {
			calls <- r
			return provider.Result{Output: "Entendido, coordinando.", UsageKnown: true}, nil
		})
		if err := s.startChat(prompt); err != nil {
			t.Fatalf("startChat(%q) failed: %v", prompt, err)
		}
		s.mu.RLock()
		id := s.tasks[0].ID
		s.mu.RUnlock()
		waitTask(t, s, id)
		r := <-calls
		if r.Agent.ID != "leader" || !r.PlanOnly {
			t.Fatalf("prompt %q was not handled directly by leader: %+v", prompt, r)
		}
	}
}

func TestClearCommandVariants(t *testing.T) {
	variants := []string{"/clear", "/reset", "/clear-ui", "/ui-clear", "/clean-ui", "ui clear", "clear ui", "limpiar cache"}
	for _, v := range variants {
		if !isClearCommand(v) {
			t.Errorf("expected isClearCommand(%q) to be true", v)
		}
	}
}

func TestSkillTagInjectionInTask(t *testing.T) {
	calls := make(chan provider.Request, 1)
	s := executionServer(t, func(_ context.Context, r provider.Request) (provider.Result, error) {
		calls <- r
		return provider.Result{Output: "diagram rendered", UsageKnown: true}, nil
	})
	tmpDir := t.TempDir()
	skillDir := filepath.Join(tmpDir, ".skills", "mockarch")
	_ = os.MkdirAll(skillDir, 0755)
	_ = os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("---\nname: mockarch\ndescription: Render diagrams\n---\nRules for diagram rendering"), 0644)
	s.cfg.Project.Root = tmpDir

	if err := s.startChat("@codex #mockarch generate diagram"); err != nil {
		t.Fatal(err)
	}
	s.mu.RLock()
	id := s.tasks[0].ID
	s.mu.RUnlock()
	waitTask(t, s, id)

	r := <-calls
	if !strings.Contains(r.Prompt, "Rules for diagram rendering") {
		t.Fatalf("expected skill instructions in task prompt, got: %s", r.Prompt)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.tasks[0].Skills) != 1 || s.tasks[0].Skills[0] != "mockarch" {
		t.Fatalf("expected mockarch recorded in task skills, got: %+v", s.tasks[0].Skills)
	}
}
