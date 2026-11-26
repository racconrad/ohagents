package mcp

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/racconrad/ohagents/internal/hub"
)

func taskToolDefinitions() []toolDefinition {
	getProps := map[string]any{"task_id": map[string]any{"type": "string", "description": "Task ID from run_task or run_parallel."}}
	maps.Copy(getProps, outputProperties)
	return []toolDefinition{
		{
			Name:        "get_task",
			Description: "Get a task's status, duration, tokens, session_id, files_changed, and output.",
			InputSchema: map[string]any{"type": "object", "properties": getProps, "required": []string{"task_id"}},
		},
		{
			Name:        "list_tasks",
			Description: "List recent or active tasks, optionally filtered by status or agent.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"status": map[string]any{"type": "string", "enum": []string{"queued", "running", "completed", "failed", "canceled"}},
					"agent":  map[string]any{"type": "string", "description": "Optional agent ID filter."},
					"limit":  map[string]any{"type": "integer", "description": "Maximum number of tasks to return (default: 20)."},
				},
			},
		},
		{
			Name:        "cancel_task",
			Description: "Cancel a running or queued task by task_id.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"task_id": map[string]any{"type": "string", "description": "Task ID to cancel."}},
				"required":   []string{"task_id"},
			},
		},
		{
			Name:        "cleanup_tasks",
			Description: "Drop completed, failed, and canceled tasks from hub memory and remove their clean worktrees. Worktrees with uncommitted changes are kept.",
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
		},
	}
}

func (s *Server) toolGetTask(ctx context.Context, raw json.RawMessage) callToolResult {
	var args struct {
		TaskID string `json:"task_id"`
		outputOpts
	}
	if err := json.Unmarshal(raw, &args); err != nil || strings.TrimSpace(args.TaskID) == "" {
		return errorResult("task_id is required")
	}
	var rec hub.TaskRecord
	if _, err := s.doJSON(ctx, http.MethodGet, "/tasks?full=1&id="+url.QueryEscape(args.TaskID), nil, &rec); err != nil {
		return errorResult(err.Error())
	}
	return jsonResult(args.view(rec))
}

func (s *Server) toolListTasks(ctx context.Context, raw json.RawMessage) callToolResult {
	var args struct {
		Status string `json:"status,omitempty"`
		Agent  string `json:"agent,omitempty"`
		Limit  int    `json:"limit,omitempty"`
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &args)
	}
	q := url.Values{}
	if args.Status != "" {
		q.Set("status", args.Status)
	}
	if args.Agent != "" {
		q.Set("agent", args.Agent)
	}
	if args.Limit > 0 {
		q.Set("limit", strconv.Itoa(args.Limit))
	}
	path := "/tasks"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}
	var tasks []hub.TaskRecord
	if _, err := s.doJSON(ctx, http.MethodGet, path, nil, &tasks); err != nil {
		return errorResult(err.Error())
	}
	return jsonResult(map[string]any{"tasks": tasks})
}

func (s *Server) toolCancelTask(ctx context.Context, raw json.RawMessage) callToolResult {
	var args struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || strings.TrimSpace(args.TaskID) == "" {
		return errorResult("task_id is required")
	}
	var out map[string]any
	if _, err := s.doJSON(ctx, http.MethodPost, "/tasks/cancel", map[string]string{"task_id": args.TaskID}, &out); err != nil {
		return errorResult(err.Error())
	}
	return jsonResult(out)
}

func (s *Server) toolCleanupTasks(ctx context.Context) callToolResult {
	var out hub.CleanupResult
	if _, err := s.doJSON(ctx, http.MethodPost, "/tasks/cleanup", map[string]any{}, &out); err != nil {
		return errorResult(err.Error())
	}
	return jsonResult(out)
}
