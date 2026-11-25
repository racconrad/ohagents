package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/hub"
)

func toolDefinitions() []toolDefinition {
	return []toolDefinition{
		{
			Name:        "list_agents",
			Description: "List configured agents with status (IDLE/WORKING/LIMITED/ERROR), model, role, availability, assigned rules, and assigned tools.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "run_task",
			Description: "Delegate a task to a specific agent or auto-select the best available worker. Waits for completion by default (set wait=false for async execution).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"task":            map[string]any{"type": "string", "description": "Clear, self-contained task instructions for the agent."},
					"agent":           map[string]any{"type": "string", "description": "Optional agent ID or name (omit for automatic routing)."},
					"model":           map[string]any{"type": "string", "description": "Optional model override supported by the agent."},
					"complexity":      map[string]any{"type": "string", "enum": []string{"low", "medium", "high"}, "description": "Optional task complexity hint for routing/effort."},
					"cwd":             map[string]any{"type": "string", "description": "Optional working directory override for this task."},
					"wait":            map[string]any{"type": "boolean", "description": "Wait for the task to finish and return its output (default: true)."},
					"timeout_seconds": map[string]any{"type": "integer", "description": "Wait timeout in seconds (default: 300, max: 960)."},
				},
				"required": []string{"task"},
			},
		},
		{
			Name:        "run_parallel",
			Description: "Dispatch multiple independent tasks concurrently across agents in a single call and optionally wait for all results.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"tasks": map[string]any{
						"type":        "array",
						"description": "Independent subtasks to run concurrently.",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"agent":      map[string]any{"type": "string"},
								"task":       map[string]any{"type": "string"},
								"model":      map[string]any{"type": "string"},
								"complexity": map[string]any{"type": "string", "enum": []string{"low", "medium", "high"}},
								"cwd":        map[string]any{"type": "string"},
							},
							"required": []string{"task"},
						},
					},
					"wait":            map[string]any{"type": "boolean", "description": "Wait for all tasks to finish (default: true)."},
					"timeout_seconds": map[string]any{"type": "integer", "description": "Per-task wait timeout in seconds (default: 300)."},
				},
				"required": []string{"tasks"},
			},
		},
		{
			Name:        "get_task",
			Description: "Get status, output, error, duration, and token usage for a task by task_id.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"task_id": map[string]any{"type": "string", "description": "Task identifier returned by run_task or run_parallel."},
				},
				"required": []string{"task_id"},
			},
		},
		{
			Name:        "list_tasks",
			Description: "List recent or active tasks, optionally filtered by status or agent.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"status": map[string]any{"type": "string", "enum": []string{"running", "completed", "failed", "canceled"}},
					"agent":  map[string]any{"type": "string", "description": "Optional agent ID filter."},
					"limit":  map[string]any{"type": "integer", "description": "Maximum number of tasks to return (default: 20)."},
				},
			},
		},
		{
			Name:        "cancel_task",
			Description: "Cancel an active running task by task_id.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"task_id": map[string]any{"type": "string", "description": "Running task ID to cancel."},
				},
				"required": []string{"task_id"},
			},
		},
		{
			Name:        "manage_agent",
			Description: "Add, configure, reactivate, or promote an agent (model, effort, enabled, base_prompt, per-agent rules, assigned tools).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action":      map[string]any{"type": "string", "enum": []string{"add", "configure", "reactivate", "set_leader"}},
					"agent_id":    map[string]any{"type": "string", "description": "Target agent ID."},
					"name":        map[string]any{"type": "string", "description": "Display name (for add)."},
					"app":         map[string]any{"type": "string", "description": "Provider driver: claude, codex, agy, acp, opencode, http (for add)."},
					"command":     map[string]any{"type": "string", "description": "Optional CLI command override (for add)."},
					"model":       map[string]any{"type": "string", "description": "Model ID."},
					"effort":      map[string]any{"type": "string", "description": "Reasoning effort: auto, low, medium, high, max (for configure)."},
					"kind":        map[string]any{"type": "string", "description": "Specialty label e.g. coder, reviewer, researcher (for add)."},
					"summary":     map[string]any{"type": "string", "description": "Short specialty summary (for add)."},
					"enabled":     map[string]any{"type": "boolean", "description": "Enable or disable agent (for configure)."},
					"base_prompt": map[string]any{"type": "string", "description": "Persona/system instructions for the agent."},
					"rules":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Behavioral rules applied to this agent."},
					"tools":       map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Tool rule names assigned to this agent (e.g. codegraph, engram)."},
				},
				"required": []string{"action", "agent_id"},
			},
		},
		{
			Name:        "manage_rules",
			Description: "Inspect or configure general rules, reusable tool rules (e.g. codegraph, engram, linters), and per-agent rule/tool assignments.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action":    map[string]any{"type": "string", "enum": []string{"get", "set_general", "upsert_tool", "remove_tool", "set_agent"}},
					"general":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "General rules for all agents (for set_general)."},
					"tool_name": map[string]any{"type": "string", "description": "Tool rule name to remove (for remove_tool)."},
					"tool": map[string]any{
						"type":        "object",
						"description": "Tool rule definition (for upsert_tool).",
						"properties": map[string]any{
							"name":        map[string]any{"type": "string"},
							"command":     map[string]any{"type": "string"},
							"skill":       map[string]any{"type": "string"},
							"file":        map[string]any{"type": "string"},
							"description": map[string]any{"type": "string"},
							"rule":        map[string]any{"type": "string"},
							"agents":      map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
							"required":    map[string]any{"type": "boolean"},
						},
					},
					"agent_id": map[string]any{"type": "string", "description": "Agent ID (for set_agent)."},
					"rules":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Per-agent rules (for set_agent)."},
					"tools":    map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Explicit tool names for this agent (for set_agent)."},
				},
				"required": []string{"action"},
			},
		},
	}
}

func (s *Server) callTool(ctx context.Context, params callToolParams) callToolResult {
	switch params.Name {
	case "list_agents":
		return s.toolListAgents(ctx)
	case "run_task":
		return s.toolRunTask(ctx, params.Arguments)
	case "run_parallel":
		return s.toolRunParallel(ctx, params.Arguments)
	case "get_task":
		return s.toolGetTask(ctx, params.Arguments)
	case "list_tasks":
		return s.toolListTasks(ctx, params.Arguments)
	case "cancel_task":
		return s.toolCancelTask(ctx, params.Arguments)
	case "manage_agent":
		return s.toolManageAgent(ctx, params.Arguments)
	case "manage_rules":
		return s.toolManageRules(ctx, params.Arguments)
	default:
		return errorResult(fmt.Sprintf("unknown tool: %s", params.Name))
	}
}

func (s *Server) doJSON(ctx context.Context, method, path string, body any, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, s.hubURL+path, reader)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(data))
		if msg == "" {
			msg = http.StatusText(resp.StatusCode)
		}
		return resp.StatusCode, fmt.Errorf("hub HTTP %d: %s", resp.StatusCode, msg)
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return resp.StatusCode, err
		}
	}
	return resp.StatusCode, nil
}

func (s *Server) toolListAgents(ctx context.Context) callToolResult {
	var status struct {
		Agents         []hub.AgentState   `json:"agents"`
		ActiveLeaderID string             `json:"active_leader_id"`
		ProjectRoot    string             `json:"project_root"`
		Rules          config.RulesConfig `json:"rules"`
	}
	if _, err := s.doJSON(ctx, http.MethodGet, "/status?chat_limit=0&tasks_limit=0", nil, &status); err != nil {
		return errorResult(err.Error())
	}
	return jsonResult(map[string]any{
		"active_leader_id": status.ActiveLeaderID,
		"project_root":     status.ProjectRoot,
		"agents":           status.Agents,
		"rules":            status.Rules,
	})
}

type runTaskArgs struct {
	Task           string `json:"task"`
	Agent          string `json:"agent,omitempty"`
	Model          string `json:"model,omitempty"`
	Complexity     string `json:"complexity,omitempty"`
	Cwd            string `json:"cwd,omitempty"`
	Wait           *bool  `json:"wait,omitempty"`
	TimeoutSeconds int    `json:"timeout_seconds,omitempty"`
}

func (s *Server) dispatchAndOptionallyWait(ctx context.Context, args runTaskArgs) (hub.TaskRecord, error) {
	if strings.TrimSpace(args.Task) == "" {
		return hub.TaskRecord{}, fmt.Errorf("task is required")
	}
	payload := map[string]any{
		"from":       "mcp",
		"to":         args.Agent,
		"task":       args.Task,
		"model":      args.Model,
		"complexity": args.Complexity,
		"cwd":        args.Cwd,
	}
	var rec hub.TaskRecord
	if _, err := s.doJSON(ctx, http.MethodPost, "/delegate", payload, &rec); err != nil {
		return hub.TaskRecord{}, err
	}
	shouldWait := true
	if args.Wait != nil {
		shouldWait = *args.Wait
	}
	if !shouldWait {
		return rec, nil
	}
	timeout := args.TimeoutSeconds
	if timeout <= 0 {
		timeout = 300
	}
	q := url.Values{}
	q.Set("id", rec.ID)
	q.Set("timeout", strconv.Itoa(timeout))
	var finalRec hub.TaskRecord
	if _, err := s.doJSON(ctx, http.MethodGet, "/tasks/wait?"+q.Encode(), nil, &finalRec); err != nil {
		return rec, err
	}
	return finalRec, nil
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
	if rec.Status == "failed" {
		res := jsonResult(rec)
		res.IsError = true
		return res
	}
	return jsonResult(rec)
}

func (s *Server) toolRunParallel(ctx context.Context, raw json.RawMessage) callToolResult {
	var args struct {
		Tasks          []runTaskArgs `json:"tasks"`
		Wait           *bool         `json:"wait,omitempty"`
		TimeoutSeconds int           `json:"timeout_seconds,omitempty"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult("invalid arguments: " + err.Error())
	}
	if len(args.Tasks) == 0 {
		return errorResult("tasks list cannot be empty")
	}
	type itemResult struct {
		Index int             `json:"index"`
		Task  *hub.TaskRecord `json:"task,omitempty"`
		Error string          `json:"error,omitempty"`
	}
	results := make([]itemResult, len(args.Tasks))
	var wg sync.WaitGroup
	for i, item := range args.Tasks {
		item.Wait = args.Wait
		if item.TimeoutSeconds <= 0 {
			item.TimeoutSeconds = args.TimeoutSeconds
		}
		wg.Add(1)
		go func(idx int, req runTaskArgs) {
			defer wg.Done()
			rec, err := s.dispatchAndOptionallyWait(ctx, req)
			if err != nil {
				results[idx] = itemResult{Index: idx, Error: err.Error()}
				return
			}
			results[idx] = itemResult{Index: idx, Task: &rec}
		}(i, item)
	}
	wg.Wait()
	return jsonResult(map[string]any{"results": results})
}

func (s *Server) toolGetTask(ctx context.Context, raw json.RawMessage) callToolResult {
	var args struct {
		TaskID string `json:"task_id"`
	}
	if err := json.Unmarshal(raw, &args); err != nil || strings.TrimSpace(args.TaskID) == "" {
		return errorResult("task_id is required")
	}
	var rec hub.TaskRecord
	if _, err := s.doJSON(ctx, http.MethodGet, "/tasks?id="+url.QueryEscape(args.TaskID), nil, &rec); err != nil {
		return errorResult(err.Error())
	}
	return jsonResult(rec)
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

func (s *Server) toolManageAgent(ctx context.Context, raw json.RawMessage) callToolResult {
	var args struct {
		Action     string    `json:"action"`
		AgentID    string    `json:"agent_id"`
		Name       string    `json:"name,omitempty"`
		App        string    `json:"app,omitempty"`
		Command    string    `json:"command,omitempty"`
		Model      string    `json:"model,omitempty"`
		Effort     string    `json:"effort,omitempty"`
		Kind       string    `json:"kind,omitempty"`
		Summary    string    `json:"summary,omitempty"`
		Enabled    *bool     `json:"enabled,omitempty"`
		BasePrompt *string   `json:"base_prompt,omitempty"`
		Rules      *[]string `json:"rules,omitempty"`
		Tools      *[]string `json:"tools,omitempty"`
	}
	if err := json.Unmarshal(raw, &args); err != nil {
		return errorResult("invalid arguments: " + err.Error())
	}
	var out any
	switch args.Action {
	case "add":
		req := hub.AgentAddRequest{
			ID:      args.AgentID,
			Name:    args.Name,
			App:     args.App,
			Command: args.Command,
			Kind:    args.Kind,
			Summary: args.Summary,
			Model:   args.Model,
		}
		if args.BasePrompt != nil {
			req.BasePrompt = *args.BasePrompt
		}
		if args.Rules != nil {
			req.Rules = *args.Rules
		}
		if args.Tools != nil {
			req.Tools = *args.Tools
		}
		if _, err := s.doJSON(ctx, http.MethodPost, "/agents/add", req, &out); err != nil {
			return errorResult(err.Error())
		}
	case "configure":
		req := hub.AgentConfigureRequest{
			AgentID:    args.AgentID,
			Model:      args.Model,
			Effort:     args.Effort,
			Enabled:    args.Enabled,
			BasePrompt: args.BasePrompt,
			Rules:      args.Rules,
			Tools:      args.Tools,
		}
		if _, err := s.doJSON(ctx, http.MethodPost, "/agents/configure", req, &out); err != nil {
			return errorResult(err.Error())
		}
	case "reactivate":
		if _, err := s.doJSON(ctx, http.MethodPost, "/agents/reactivate", map[string]string{"agent_id": args.AgentID}, &out); err != nil {
			return errorResult(err.Error())
		}
	case "set_leader":
		if _, err := s.doJSON(ctx, http.MethodPost, "/leader/switch", map[string]string{"leader_id": args.AgentID, "model": args.Model}, &out); err != nil {
			return errorResult(err.Error())
		}
	default:
		return errorResult(fmt.Sprintf("unknown action %q", args.Action))
	}
	return jsonResult(out)
}

func (s *Server) toolManageRules(ctx context.Context, raw json.RawMessage) callToolResult {
	var req hub.RulesRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return errorResult("invalid arguments: " + err.Error())
	}
	var out any
	if strings.EqualFold(req.Action, "get") || req.Action == "" {
		if _, err := s.doJSON(ctx, http.MethodGet, "/rules", nil, &out); err != nil {
			return errorResult(err.Error())
		}
		return jsonResult(out)
	}
	if _, err := s.doJSON(ctx, http.MethodPost, "/rules", req, &out); err != nil {
		return errorResult(err.Error())
	}
	return jsonResult(out)
}
