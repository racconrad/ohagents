package hub

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/obsidian"
)

func TestPlanObsidianSyncAndWorkerVisibility(t *testing.T) {
	tempDir := t.TempDir()
	tasksFile := filepath.Join(tempDir, "Tasks.md")

	initialTasks := `# Kitty Agents · Tasks

## Siguiente acción
- [ ] TASK-01: Existing task

## En progreso

## Completadas
`
	if err := os.WriteFile(tasksFile, []byte(initialTasks), 0600); err != nil {
		t.Fatal(err)
	}

	cfg := config.DefaultConfig()
	cfg.Project.Root = tempDir
	cfg.Obsidian.Enabled = true
	cfg.Obsidian.TasksFile = tasksFile
	cfg.Agents = []config.AgentConfig{
		{ID: "codex", Name: "Forge", Role: "leader", Model: "gpt-6.1-sol"},
		{ID: "vulcan", Name: "Vulcan", Role: "worker", Kind: "coder", Model: "gpt-6.1-sol"},
		{ID: "sentinel", Name: "Sentinel", Role: "worker", Kind: "reviewer", Model: "gemini-flash"},
	}

	s := NewServer(cfg)
	s.check = func(config.AgentConfig) error { return nil }
	defer s.Shutdown(context.Background())

	plan := taskPlan{
		ID:        "plan-20261108-test",
		Prompt:    "Refactor streaming and test runner",
		Status:    PlanProposed,
		CreatedAt: time.Now(),
		Steps: []planStep{
			{ID: "step-1", Agent: "vulcan", Task: "Implement streaming endpoints", Kind: "coder"},
			{ID: "step-2", Agent: "sentinel", Task: "Verify unit test coverage", Kind: "reviewer", DependsOn: []string{"step-1"}},
		},
		Results: make(map[string]StepResult),
	}

	// 1. Plan proposed -> written to Obsidian Tasks.md
	s.syncPlanToObsidian(&plan)

	data, err := os.ReadFile(tasksFile)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, "plan-20261108-test") || !strings.Contains(content, "step-1") {
		t.Fatalf("proposed plan not found in Tasks.md:\n%s", content)
	}

	// 2. ParseTasks finds step-1
	parsed, err := obsidian.ParseTasks(tasksFile)
	if err != nil {
		t.Fatalf("ParseTasks failed: %v", err)
	}
	found := false
	for _, tk := range parsed {
		if tk.ID == "step-1" {
			found = true
			if tk.Completed {
				t.Fatalf("expected step-1 pending")
			}
		}
	}
	if !found {
		t.Fatalf("expected step-1 recognized in ParseTasks: %+v", parsed)
	}

	// 3. Check worker prompt visibility
	s.mu.Lock()
	s.pendingPlan = &plan
	s.mu.Unlock()

	workerPrompt := s.taskPrompt(cfg.Agents[1], DelegateRequest{
		From: "codex",
		To:   "vulcan",
		Task: "Implement streaming endpoints",
	})
	if !strings.Contains(workerPrompt, "=== TEAM ACTIVE PLAN (OBSIDIAN SYNCED) ===") ||
		!strings.Contains(workerPrompt, "Refactor streaming and test runner") ||
		!strings.Contains(workerPrompt, "step-1 (@vulcan)") {
		t.Fatalf("worker prompt missing active team plan context:\n%s", workerPrompt)
	}

	// 4. Update step-1 status in Obsidian
	s.updatePlanStepInObsidian(plan.ID, "step-1", "done")
	data, _ = os.ReadFile(tasksFile)
	content = string(data)
	if !strings.Contains(content, "- [x] [step-1]") {
		t.Fatalf("expected step-1 checked [x] in Tasks.md:\n%s", content)
	}

	// 5. Complete entire plan
	plan.Status = PlanDone
	plan.Results["step-1"] = StepResult{StepID: "step-1", Status: "done"}
	plan.Results["step-2"] = StepResult{StepID: "step-2", Status: "done"}
	s.syncPlanToObsidian(&plan)

	data, _ = os.ReadFile(tasksFile)
	content = string(data)
	compIdx := strings.Index(content, "## Completadas")
	planIdx := strings.Index(content, "plan-20261108-test")
	if compIdx == -1 || planIdx == -1 || planIdx < compIdx {
		t.Fatalf("expected completed plan to move under ## Completadas:\n%s", content)
	}
}
