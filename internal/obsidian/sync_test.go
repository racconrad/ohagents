package obsidian

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindSyncScript(t *testing.T) {
	tmpDir := t.TempDir()
	scriptsDir := filepath.Join(tmpDir, "System", "scripts")
	if err := os.MkdirAll(scriptsDir, 0755); err != nil {
		t.Fatal(err)
	}

	fakeScript := filepath.Join(scriptsDir, "tashnotes_sync.py")
	if err := os.WriteFile(fakeScript, []byte("#!/usr/bin/env python3\nprint('ok')\n"), 0755); err != nil {
		t.Fatal(err)
	}

	found, err := FindSyncScript(tmpDir)
	if err != nil {
		t.Fatalf("expected script to be found, got error: %v", err)
	}
	if found != fakeScript {
		t.Errorf("expected %s, got %s", fakeScript, found)
	}
}

func TestRunSyncMockScript(t *testing.T) {
	tmpDir := t.TempDir()
	scriptsDir := filepath.Join(tmpDir, "System", "scripts")
	if err := os.MkdirAll(scriptsDir, 0755); err != nil {
		t.Fatal(err)
	}

	mockScript := filepath.Join(scriptsDir, "tashnotes_sync.py")
	scriptContent := `import sys
if len(sys.argv) > 2:
    print(f"synced {sys.argv[2]} -> Projects/Mock")
else:
    print("synced all -> Projects/Mock")
`
	if err := os.WriteFile(mockScript, []byte(scriptContent), 0755); err != nil {
		t.Fatal(err)
	}

	taskFile := filepath.Join(tmpDir, "Tasks.md")
	taskContent := `# Tasks
- [ ] [TASK-01] First task
- [x] [TASK-02] Second task
`
	if err := os.WriteFile(taskFile, []byte(taskContent), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. Run sync with specific project
	res, err := RunSync(context.Background(), tmpDir, taskFile, "my-proj")
	if err != nil {
		t.Fatalf("RunSync failed: %v", err)
	}
	if !strings.Contains(res.Output, "synced my-proj") {
		t.Errorf("unexpected output: %s", res.Output)
	}
	if len(res.Tasks) != 2 {
		t.Errorf("expected 2 tasks parsed, got %d", len(res.Tasks))
	}
	if res.Tasks[0].ID != "TASK-01" || res.Tasks[0].Completed {
		t.Errorf("unexpected task 0: %+v", res.Tasks[0])
	}
	if res.Tasks[1].ID != "TASK-02" || !res.Tasks[1].Completed {
		t.Errorf("unexpected task 1: %+v", res.Tasks[1])
	}

	// 2. Run sync without project
	resAll, err := RunSync(context.Background(), tmpDir, taskFile, "")
	if err != nil {
		t.Fatalf("RunSync without project failed: %v", err)
	}
	if !strings.Contains(resAll.Output, "synced all") {
		t.Errorf("unexpected output: %s", resAll.Output)
	}
}

func TestFindSyncScriptSystemVault(t *testing.T) {
	vault := "/mnt/me/me/trashnotes"
	if _, err := os.Stat(filepath.Join(vault, "System", "scripts", "tashnotes_sync.py")); err != nil {
		t.Skip("system vault tashnotes_sync.py not present")
	}
	script, err := FindSyncScript(vault)
	if err != nil {
		t.Fatalf("failed finding system tashnotes_sync.py: %v", err)
	}
	if !strings.HasSuffix(script, "tashnotes_sync.py") {
		t.Errorf("expected tashnotes_sync.py, got %s", script)
	}
}
