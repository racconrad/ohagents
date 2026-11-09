package obsidian

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSyncPlanToTasksLifeCycle(t *testing.T) {
	tmpDir := t.TempDir()
	taskFile := filepath.Join(tmpDir, "Tasks.md")

	initial := `# Project Tasks

## Siguiente acción
- [ ] [WP-01] Existing task

## En progreso

## Completadas
`
	if err := os.WriteFile(taskFile, []byte(initial), 0600); err != nil {
		t.Fatal(err)
	}

	plan := PlanDoc{
		ID:        "plan-test-01",
		Prompt:    "Build new streaming endpoints",
		Status:    "proposed",
		CreatedAt: time.Now(),
		Steps: []PlanStepDoc{
			{ID: "step-1", Agent: "vulcan", Task: "Implement handler", Status: "pending"},
			{ID: "step-2", Agent: "sentinel", Task: "Verify unit tests", DependsOn: []string{"step-1"}, Status: "pending"},
		},
	}

	// 1. Propose plan -> inserts under ## Siguiente acción
	if err := SyncPlanToTasks(taskFile, plan); err != nil {
		t.Fatalf("SyncPlanToTasks failed: %v", err)
	}

	data, err := os.ReadFile(taskFile)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, "plan-test-01") || !strings.Contains(content, "step-1") {
		t.Fatalf("plan not inserted into tasks: %s", content)
	}

	// Check ParseTasks finds step-1
	tasks, err := ParseTasks(taskFile)
	if err != nil {
		t.Fatalf("ParseTasks failed: %v", err)
	}
	foundStep1 := false
	for _, tk := range tasks {
		if tk.ID == "step-1" {
			foundStep1 = true
			if tk.Completed {
				t.Fatalf("expected step-1 pending")
			}
		}
	}
	if !foundStep1 {
		t.Fatalf("ParseTasks did not recognize step-1 from plan")
	}

	// 2. Plan approved & running -> updates status and moves to ## En progreso
	plan.Status = "running"
	if err := SyncPlanToTasks(taskFile, plan); err != nil {
		t.Fatalf("SyncPlanToTasks running failed: %v", err)
	}

	// 3. Complete step-1
	if err := UpdatePlanStepStatus(taskFile, "plan-test-01", "step-1", "done"); err != nil {
		t.Fatalf("UpdatePlanStepStatus failed: %v", err)
	}

	data, _ = os.ReadFile(taskFile)
	content = string(data)
	if !strings.Contains(content, "- [x] [step-1]") {
		t.Fatalf("expected step-1 to be checked [x], got:\n%s", content)
	}

	// 4. Plan completed -> moves under ## Completadas
	plan.Status = "completed"
	plan.Steps[0].Status = "done"
	plan.Steps[1].Status = "done"
	if err := SyncPlanToTasks(taskFile, plan); err != nil {
		t.Fatalf("SyncPlanToTasks completed failed: %v", err)
	}

	data, _ = os.ReadFile(taskFile)
	content = string(data)
	compIdx := strings.Index(content, "## Completadas")
	planIdx := strings.Index(content, "plan-test-01")
	if compIdx == -1 || planIdx == -1 || planIdx < compIdx {
		t.Fatalf("expected completed plan to be under ## Completadas, got:\n%s", content)
	}
}
