package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/racconrad/ohagents/internal/hub"
)

const (
	defaultTimeout = 300
	maxTimeout     = 960
	maxTaskFile    = 1 << 20
)

var taskEfforts = []string{"auto", "low", "medium", "high", "max"}

// taskProperties are the per-task fields shared by run_task and run_parallel items.
func taskProperties() map[string]any {
	return map[string]any{
		"task":       map[string]any{"type": "string", "description": "Self-contained task instructions. Give task or task_file, not both."},
		"task_file":  map[string]any{"type": "string", "description": "Read the instructions from this file (absolute or relative to cwd; regular file, max 1 MiB)."},
		"agent":      map[string]any{"type": "string", "description": "Agent ID or name; omit for automatic routing. Required with session_id."},
		"model":      map[string]any{"type": "string", "description": "Model override supported by the agent."},
		"complexity": map[string]any{"type": "string", "enum": []string{"low", "medium", "high"}, "description": "Complexity hint for routing and effort."},
		"cwd":        map[string]any{"type": "string", "description": "Working directory for this task."},
		"effort":     map[string]any{"type": "string", "enum": taskEfforts, "description": "Reasoning effort for this task only (claude and codex agents)."},
		"session_id": map[string]any{"type": "string", "description": "Provider session to resume, from a previous result's session_id."},
		"isolation":  map[string]any{"type": "string", "enum": []string{"worktree"}, "description": "Run in a temporary git worktree on its own branch; cwd must be in a git repo."},
	}
}

func runToolDefinitions() []toolDefinition {
	runProps := taskProperties()
	runProps["wait"] = map[string]any{"type": "boolean", "description": "Wait for the result (default: true). false returns the task ID at once."}
	runProps["timeout_seconds"] = map[string]any{"type": "integer", "description": "Wait timeout in seconds (default: 300, max: 960)."}
	maps.Copy(runProps, outputProperties)
	parallelProps := map[string]any{
		"tasks": map[string]any{
			"type":        "array",
			"description": "Independent subtasks to run concurrently.",
			"items":       map[string]any{"type": "object", "properties": taskProperties()},
		},
		"wait":            map[string]any{"type": "boolean", "description": "Wait for all results (default: true). false returns every task ID at once."},
		"timeout_seconds": map[string]any{"type": "integer", "description": "Wait timeout in seconds (default: 300, max: 960)."},
	}
	maps.Copy(parallelProps, outputProperties)
	return []toolDefinition{
		{
			Name:        "run_task",
			Description: "Delegate a task to an agent or auto-route it. Waits up to timeout_seconds by default; wait=false returns the task ID. Busy agents queue the task.",
			InputSchema: map[string]any{"type": "object", "properties": runProps},
		},
		{
			Name:        "run_parallel",
			Description: "Dispatch independent tasks concurrently. wait=false returns all task IDs at once; poll them with wait_tasks.",
			InputSchema: map[string]any{"type": "object", "properties": parallelProps, "required": []string{"tasks"}},
		},
	}
}

type runTaskArgs struct {
	Task           string `json:"task"`
	TaskFile       string `json:"task_file,omitempty"`
	Agent          string `json:"agent,omitempty"`
	Model          string `json:"model,omitempty"`
	Complexity     string `json:"complexity,omitempty"`
	Cwd            string `json:"cwd,omitempty"`
	Effort         string `json:"effort,omitempty"`
	SessionID      string `json:"session_id,omitempty"`
	Isolation      string `json:"isolation,omitempty"`
	Wait           *bool  `json:"wait,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
	outputOpts
}

// taskText returns the instructions from task or task_file; exactly one must be set.
func (a runTaskArgs) taskText() (string, error) {
	hasTask, hasFile := strings.TrimSpace(a.Task) != "", strings.TrimSpace(a.TaskFile) != ""
	switch {
	case hasTask && hasFile:
		return "", fmt.Errorf("give task or task_file, not both")
	case hasTask:
		return a.Task, nil
	case !hasFile:
		return "", fmt.Errorf("task or task_file is required")
	}
	path := a.TaskFile
	if !filepath.IsAbs(path) {
		path = filepath.Join(a.Cwd, path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("task_file: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	switch {
	case err != nil:
		return "", fmt.Errorf("task_file: %w", err)
	case !info.Mode().IsRegular():
		return "", fmt.Errorf("task_file %s is not a regular file", path)
	case info.Size() > maxTaskFile:
		return "", fmt.Errorf("task_file %s is %d bytes, over the 1 MiB limit", path, info.Size())
	}
	data, err := io.ReadAll(io.LimitReader(f, maxTaskFile+1))
	if err != nil {
		return "", fmt.Errorf("task_file: %w", err)
	}
	if len(data) > maxTaskFile { // the file grew after Stat
		return "", fmt.Errorf("task_file %s is over the 1 MiB limit", path)
	}
	if strings.TrimSpace(string(data)) == "" {
		return "", fmt.Errorf("task_file %s is empty", path)
	}
	return string(data), nil
}

func (a runTaskArgs) timeout() int {
	if a.TimeoutSeconds <= 0 {
		return defaultTimeout
	}
	return min(a.TimeoutSeconds, maxTimeout)
}

func (s *Server) dispatchAndOptionallyWait(ctx context.Context, args runTaskArgs) (hub.TaskRecord, error) {
	task, err := args.taskText()
	if err != nil {
		return hub.TaskRecord{}, err
	}
	if args.Effort != "" && !slices.Contains(taskEfforts, args.Effort) {
		return hub.TaskRecord{}, fmt.Errorf("effort must be one of %s", strings.Join(taskEfforts, ", "))
	}
	if args.SessionID != "" && strings.TrimSpace(args.Agent) == "" {
		return hub.TaskRecord{}, fmt.Errorf("session_id needs agent: a session belongs to one provider")
	}
	payload := map[string]any{
		"from":       "mcp",
		"to":         args.Agent,
		"task":       task,
		"model":      args.Model,
		"complexity": args.Complexity,
		"cwd":        args.Cwd,
		"effort":     args.Effort,
		"session_id": args.SessionID,
		"isolation":  args.Isolation,
		"queue":      true,
	}
	var rec hub.TaskRecord
	if _, err := s.doJSON(ctx, http.MethodPost, "/delegate", payload, &rec); err != nil {
		return hub.TaskRecord{}, err
	}
	if args.Wait != nil && !*args.Wait {
		return rec, nil
	}
	final, err := s.waitTask(ctx, rec.ID, args.timeout())
	if err != nil {
		return hub.TaskRecord{}, fmt.Errorf("task %s started, but waiting for it failed: %w", rec.ID, err)
	}
	return final, nil
}

func (s *Server) waitTask(ctx context.Context, id string, timeout int) (hub.TaskRecord, error) {
	q := url.Values{}
	q.Set("id", id)
	q.Set("timeout", strconv.Itoa(timeout))
	q.Set("full", "1")
	var rec hub.TaskRecord
	_, err := s.doJSON(ctx, http.MethodGet, "/tasks/wait?"+q.Encode(), nil, &rec)
	return rec, err
}

func (s *Server) toolRunTask(ctx context.Context, raw json.RawMessage) callToolResult {
	var args runTaskArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult("invalid arguments: " + err.Error())
	}
	rec, err := s.dispatchAndOptionallyWait(ctx, args)
	if err != nil {
		return errorResult(err.Error())
	}
	res := jsonResult(args.view(rec))
	res.IsError = rec.Status == "failed"
	return res
}

func (s *Server) toolRunParallel(ctx context.Context, raw json.RawMessage) callToolResult {
	var args struct {
		Tasks          []runTaskArgs `json:"tasks"`
		Wait           *bool         `json:"wait,omitempty"`
		TimeoutSeconds int           `json:"timeout_seconds,omitempty"`
		outputOpts
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult("invalid arguments: " + err.Error())
	}
	if len(args.Tasks) == 0 {
		return errorResult("tasks list cannot be empty")
	}
	type itemResult struct {
		Index int    `json:"index"`
		Task  any    `json:"task,omitempty"`
		Error string `json:"error,omitempty"`
	}
	results := make([]itemResult, len(args.Tasks))
	ids := make([]string, len(args.Tasks))
	var wg sync.WaitGroup
	for i, item := range args.Tasks {
		item.Wait, item.TimeoutSeconds = args.Wait, args.TimeoutSeconds
		wg.Add(1)
		go func(idx int, req runTaskArgs) {
			defer wg.Done()
			rec, err := s.dispatchAndOptionallyWait(ctx, req)
			if err != nil {
				results[idx] = itemResult{Index: idx, Error: err.Error()}
				return
			}
			ids[idx] = rec.ID
			results[idx] = itemResult{Index: idx, Task: args.view(rec)}
		}(i, item)
	}
	wg.Wait()
	return jsonResult(map[string]any{"task_ids": slices.DeleteFunc(ids, func(id string) bool { return id == "" }), "results": results})
}
