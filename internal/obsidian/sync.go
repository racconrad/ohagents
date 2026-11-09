package obsidian

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// SyncResult captures the output and updated state after running tashnotes_sync.py.
type SyncResult struct {
	Output     string     `json:"output"`
	ScriptPath string     `json:"script_path"`
	Tasks      []TaskItem `json:"tasks,omitempty"`
}

// FindSyncScript locates tashnotes_sync.py by checking configuration, environment, PATH, and known vault locations.
func FindSyncScript(vaultPath string) (string, error) {
	if custom := os.Getenv("TASHNOTES_SYNC_BIN"); custom != "" {
		if _, err := os.Stat(custom); err == nil {
			return custom, nil
		}
	}
	if custom := os.Getenv("TASHNOTES_SCRIPT"); custom != "" {
		if _, err := os.Stat(custom); err == nil {
			return custom, nil
		}
	}

	var candidates []string

	if vaultPath != "" {
		candidates = append(candidates, filepath.Join(vaultPath, "System", "scripts", "tashnotes_sync.py"))
	}

	if envVault := os.Getenv("TASHNOTES_VAULT"); envVault != "" {
		candidates = append(candidates, filepath.Join(envVault, "System", "scripts", "tashnotes_sync.py"))
	}

	if path, err := exec.LookPath("tashnotes_sync.py"); err == nil {
		candidates = append(candidates, path)
	}

	candidates = append(candidates,
		"/mnt/me/me/trashnotes/System/scripts/tashnotes_sync.py",
		"/mnt/me/me/tashnotes/System/scripts/tashnotes_sync.py",
	)

	for _, cand := range candidates {
		if fi, err := os.Stat(cand); err == nil && !fi.IsDir() {
			return cand, nil
		}
	}

	return "", fmt.Errorf("tashnotes_sync.py not found in vault or PATH")
}

// RunSync executes tashnotes_sync.py sync and reloads updated tasks if tasksFile is provided.
func RunSync(ctx context.Context, vaultPath, tasksFile, project string) (*SyncResult, error) {
	scriptPath, err := FindSyncScript(vaultPath)
	if err != nil {
		return nil, err
	}

	var cmd *exec.Cmd
	var pyArgs []string

	pyBin, err := exec.LookPath("python3")
	if err != nil {
		pyBin, err = exec.LookPath("python")
	}

	if pyBin != "" {
		pyArgs = []string{scriptPath, "sync"}
		if project != "" {
			pyArgs = append(pyArgs, project)
		}
		cmd = exec.CommandContext(ctx, pyBin, pyArgs...)
	} else {
		directArgs := []string{"sync"}
		if project != "" {
			directArgs = append(directArgs, project)
		}
		cmd = exec.CommandContext(ctx, scriptPath, directArgs...)
	}

	cmd.Env = os.Environ()
	outBytes, runErr := cmd.CombinedOutput()
	outputStr := strings.TrimSpace(string(outBytes))

	if runErr != nil {
		if outputStr != "" {
			return nil, fmt.Errorf("tashnotes_sync.py failed (%w): %s", runErr, outputStr)
		}
		return nil, fmt.Errorf("tashnotes_sync.py failed: %w", runErr)
	}

	result := &SyncResult{
		Output:     outputStr,
		ScriptPath: scriptPath,
	}

	if tasksFile != "" {
		if _, err := os.Stat(tasksFile); err == nil {
			if tasks, err := ParseTasks(tasksFile); err == nil {
				result.Tasks = tasks
			}
		}
	}

	return result, nil
}
