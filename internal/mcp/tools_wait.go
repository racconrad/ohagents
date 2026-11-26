package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/racconrad/ohagents/internal/hub"
)

const (
	maxWaitTasks      = 32
	defaultPeekWindow = 10
	maxPeekWindow     = 60
)

func waitToolDefinitions() []toolDefinition {
	waitProps := map[string]any{
		"task_ids":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Task IDs to wait for (max 32)."},
		"timeout_seconds": map[string]any{"type": "integer", "description": "Wait at most this long for all tasks (default: 300, max: 960)."},
	}
	maps.Copy(waitProps, outputProperties)
	return []toolDefinition{
		{
			Name:        "wait_tasks",
			Description: "Wait until every listed task finishes or the timeout passes. Returns each result and the IDs still pending.",
			InputSchema: map[string]any{"type": "object", "properties": waitProps, "required": []string{"task_ids"}},
		},
		{
			Name:        "peek_task",
			Description: "Show what a running task is doing: its current step and the tool calls started in the last window_seconds. No raw tool output.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"task_id":        map[string]any{"type": "string", "description": "Task ID to inspect."},
					"window_seconds": map[string]any{"type": "integer", "description": "How far back to list steps (default: 10, max: 60)."},
				},
				"required": []string{"task_id"},
			},
		},
	}
}

func (s *Server) toolWaitTasks(ctx context.Context, raw json.RawMessage) callToolResult {
	var args struct {
		TaskIDs        []string `json:"task_ids"`
		TimeoutSeconds int      `json:"timeout_seconds,omitempty"`
		outputOpts
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult("invalid arguments: " + err.Error())
	}
	if len(args.TaskIDs) == 0 || len(args.TaskIDs) > maxWaitTasks {
		return errorResult(fmt.Sprintf("task_ids needs 1 to %d IDs", maxWaitTasks))
	}
	timeout := runTaskArgs{TimeoutSeconds: args.TimeoutSeconds}.timeout()
	type itemResult struct {
		TaskID string `json:"task_id"`
		Task   any    `json:"task,omitempty"`
		Error  string `json:"error,omitempty"`
	}
	results := make([]itemResult, len(args.TaskIDs))
	pending := make([]bool, len(args.TaskIDs))
	var wg sync.WaitGroup
	for i, id := range args.TaskIDs {
		wg.Add(1)
		go func() { // concurrent waits share one deadline instead of adding up
			defer wg.Done()
			rec, err := s.waitTask(ctx, strings.TrimSpace(id), timeout)
			if err != nil {
				results[i] = itemResult{TaskID: id, Error: err.Error()}
				return
			}
			pending[i] = rec.Status == "running" || rec.Status == "queued"
			results[i] = itemResult{TaskID: id, Task: args.view(rec)}
		}()
	}
	wg.Wait()
	still := []string{}
	for i, p := range pending {
		if p {
			still = append(still, args.TaskIDs[i])
		}
	}
	return jsonResult(map[string]any{"results": results, "pending": still, "timed_out": len(still) > 0})
}

func (s *Server) toolPeekTask(ctx context.Context, raw json.RawMessage) callToolResult {
	var args struct {
		TaskID        string `json:"task_id"`
		WindowSeconds int    `json:"window_seconds,omitempty"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || strings.TrimSpace(args.TaskID) == "" {
		return errorResult("task_id is required")
	}
	window := args.WindowSeconds
	if window <= 0 {
		window = defaultPeekWindow
	}
	q := url.Values{}
	q.Set("id", args.TaskID)
	q.Set("window", strconv.Itoa(min(window, maxPeekWindow)))
	var peek hub.TaskPeek
	if _, err := s.doJSON(ctx, http.MethodGet, "/tasks/peek?"+q.Encode(), nil, &peek); err != nil {
		return errorResult(err.Error())
	}
	return jsonResult(peek)
}
