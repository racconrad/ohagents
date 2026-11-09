package obsidian

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseTasksWithMetadata(t *testing.T) {
	tmpDir := t.TempDir()
	taskFile := filepath.Join(tmpDir, "Tasks.md")

	content := `# Project Tasks

## Siguiente acción
- [ ] [WP-01] Implementar validación de tokens
  - **Surface:** internal/auth/token.go, internal/auth/token_test.go
  - **Verify:** go test -v ./internal/auth -run TestTokenValidation
  - **Constraints:** No modificar internal/db
- [x] [WP-00] Configuración inicial
- [ ] [WP-02] Añadir endpoints REST
`
	if err := os.WriteFile(taskFile, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	tasks, err := ParseTasks(taskFile)
	if err != nil {
		t.Fatalf("ParseTasks failed: %v", err)
	}

	if len(tasks) != 3 {
		t.Fatalf("expected 3 tasks, got %d", len(tasks))
	}

	wp1 := tasks[0]
	if wp1.ID != "WP-01" || wp1.Completed {
		t.Errorf("task 0 incorrect: %+v", wp1)
	}
	if wp1.Surface != "internal/auth/token.go, internal/auth/token_test.go" {
		t.Errorf("surface not captured: %q", wp1.Surface)
	}
	if wp1.Verify != "go test -v ./internal/auth -run TestTokenValidation" {
		t.Errorf("verify command not captured: %q", wp1.Verify)
	}
	if wp1.Constraints != "No modificar internal/db" {
		t.Errorf("constraints not captured: %q", wp1.Constraints)
	}

	prompt := wp1.FullPrompt()
	if !strings.Contains(prompt, "Allowed Edit Surface") || !strings.Contains(prompt, "Verification Command") {
		t.Errorf("FullPrompt missing fields: %s", prompt)
	}
}
