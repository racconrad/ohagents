package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/hub"
	"github.com/racconrad/ohagents/internal/mcp"
)

func TestRealMCPBaselineFourParallelTasks(t *testing.T) {
	if os.Getenv("OHAGENTS_SMOKE") != "1" || testing.Short() {
		t.Skip("skipping real provider smoke test; set OHAGENTS_SMOKE=1 to run")
	}

	// Verify both CLIs are present
	if _, err := exec.LookPath("claude"); err != nil {
		t.Skip("claude CLI not on PATH")
	}
	if _, err := exec.LookPath("agy"); err != nil {
		t.Skip("agy CLI not on PATH")
	}

	baseDir := t.TempDir()
	cwd1 := filepath.Join(baseDir, "cwd1")
	cwd2 := filepath.Join(baseDir, "cwd2")
	cwd3 := filepath.Join(baseDir, "cwd3")
	cwd4 := filepath.Join(baseDir, "cwd4")
	for _, d := range []string{cwd1, cwd2, cwd3, cwd4} {
		_ = os.MkdirAll(d, 0755)
	}

	cfg := &config.Config{
		Project: config.ProjectConfig{Name: "smoke-test", Root: baseDir},
		Hub:     config.HubConfig{Listen: "127.0.0.1:0", MaxConcurrentTasks: 4},
		Orchestrator: config.OrchestratorConfig{
			Enabled:     true,
			AgentID:     "c1",
			MaxParallel: 4,
			MaxSteps:    4,
		},
		Agents: []config.AgentConfig{
			{
				ID:      "c1",
				Title:   "Claude 1",
				Role:    "leader",
				App:     "claude",
				Command: "claude",
				Model:   "haiku",
				Models:  []config.ModelConfig{{ID: "haiku", Tier: "low"}},
				Cwd:     cwd1,
			},
			{
				ID:      "c2",
				Title:   "Claude 2",
				Role:    "worker",
				App:     "claude",
				Command: "claude",
				Model:   "haiku",
				Models:  []config.ModelConfig{{ID: "haiku", Tier: "low"}},
				Cwd:     cwd2,
			},
			{
				ID:      "a1",
				Title:   "Agy 1",
				Role:    "worker",
				App:     "agy",
				Command: "agy",
				Model:   "gemini-3.8-flash-high",
				Models:  []config.ModelConfig{{ID: "gemini-3.8-flash-high", Tier: "low"}},
				Cwd:     cwd3,
			},
			{
				ID:      "a2",
				Title:   "Agy 2",
				Role:    "worker",
				App:     "agy",
				Command: "agy",
				Model:   "gemini-3.8-flash-high",
				Models:  []config.ModelConfig{{ID: "gemini-3.8-flash-high", Tier: "low"}},
				Cwd:     cwd4,
			},
		},
	}

	hubServer := hub.NewServer(cfg)
	t.Cleanup(func() { _ = hubServer.Shutdown(context.Background()) })
	ts := httptest.NewServer(hubServer.Handler())
	t.Cleanup(ts.Close)

	mcpSrv := mcp.NewServer(ts.URL, "smoke-test")

	callToolJSON := func(name string, payload map[string]any) (string, error) {
		argBytes, _ := json.Marshal(payload)
		reqBody, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"id":      1,
			"method":  "tools/call",
			"params": map[string]any{
				"name":      name,
				"arguments": json.RawMessage(argBytes),
			},
		})
		r := httptest.NewRecorder()
		in := strings.NewReader(string(reqBody) + "\n")
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := mcpSrv.Serve(ctx, in, r); err != nil {
			return "", err
		}
		var resp struct {
			Result struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
				IsError bool `json:"isError"`
			} `json:"result"`
			Error *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(r.Body.Bytes(), &resp); err != nil {
			return "", err
		}
		if resp.Error != nil {
			return "", fmt.Errorf("rpc error: %s", resp.Error.Message)
		}
		if len(resp.Result.Content) == 0 {
			return "", fmt.Errorf("empty content in result")
		}
		return resp.Result.Content[0].Text, nil
	}

	// Dispatch four very short text-only tasks with wait=false
	tasks := []map[string]any{
		{"agent": "c1", "task": "Print exactly: BASELINE_HAIKU_ALPHA and nothing else.", "cwd": cwd1},
		{"agent": "c2", "task": "Print exactly: BASELINE_HAIKU_BETA and nothing else.", "cwd": cwd2},
		{"agent": "a1", "task": "Print exactly: BASELINE_GEMINI_ALPHA and nothing else.", "cwd": cwd3},
		{"agent": "a2", "task": "Print exactly: BASELINE_GEMINI_BETA and nothing else.", "cwd": cwd4},
	}

	runOut, err := callToolJSON("run_parallel", map[string]any{
		"tasks": tasks,
		"wait":  false,
	})
	if err != nil {
		t.Fatalf("run_parallel failed: %v", err)
	}

	var runRes struct {
		TaskIDs []string `json:"task_ids"`
	}
	if err := json.Unmarshal([]byte(runOut), &runRes); err != nil || len(runRes.TaskIDs) != 4 {
		t.Fatalf("expected 4 task IDs, got out=%s err=%v", runOut, err)
	}

	t.Logf("Dispatched 4 tasks: %v", runRes.TaskIDs)

	// Check that all 4 are running (or queued) initially
	listOut, err := callToolJSON("list_tasks", map[string]any{})
	if err != nil {
		t.Fatalf("list_tasks failed: %v", err)
	}
	t.Logf("Initial list_tasks: %s", listOut)

	// Wait for all 4 tasks to finish via wait_tasks
	waitOut, err := callToolJSON("wait_tasks", map[string]any{
		"task_ids":        runRes.TaskIDs,
		"timeout_seconds": 90,
		"verbose":         true,
	})
	if err != nil {
		t.Fatalf("wait_tasks failed: %v", err)
	}
	t.Logf("wait_tasks result: %s", waitOut)

	var waitRes struct {
		Pending []string `json:"pending"`
		Results []struct {
			TaskID string         `json:"task_id"`
			Task   hub.TaskRecord `json:"task"`
		} `json:"results"`
		TimedOut bool `json:"timed_out"`
	}
	if err := json.Unmarshal([]byte(waitOut), &waitRes); err != nil {
		t.Fatalf("unmarshal wait_tasks failed: %v", err)
	}

	if len(waitRes.Pending) != 0 {
		t.Fatalf("expected 0 pending tasks, got %v", waitRes.Pending)
	}
	if len(waitRes.Results) != 4 {
		t.Fatalf("expected 4 completed tasks, got %d", len(waitRes.Results))
	}

	for _, item := range waitRes.Results {
		task := item.Task
		if task.Status != "completed" {
			t.Errorf("task %s status = %q, want 'completed' (error: %s)", task.ID, task.Status, task.Error)
		}
		t.Logf("Task %s (%s) output: %q", task.ID, task.To, task.Output)
	}
}
