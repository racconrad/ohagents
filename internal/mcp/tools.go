package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func toolDefinitions() []toolDefinition {
	defs := manageToolDefinitions()[:1] // list_agents first: callers start there
	defs = append(defs, runToolDefinitions()...)
	defs = append(defs, waitToolDefinitions()...)
	defs = append(defs, taskToolDefinitions()...)
	defs = append(defs, manageToolDefinitions()[1:]...)
	return append(defs, infoToolDefinitions()...)
}

func (s *Server) callTool(ctx context.Context, params callToolParams) callToolResult {
	switch params.Name {
	case "list_agents":
		return s.toolListAgents(ctx)
	case "run_task":
		return s.toolRunTask(ctx, params.Arguments)
	case "run_parallel":
		return s.toolRunParallel(ctx, params.Arguments)
	case "wait_tasks":
		return s.toolWaitTasks(ctx, params.Arguments)
	case "peek_task":
		return s.toolPeekTask(ctx, params.Arguments)
	case "get_task":
		return s.toolGetTask(ctx, params.Arguments)
	case "list_tasks":
		return s.toolListTasks(ctx, params.Arguments)
	case "cancel_task":
		return s.toolCancelTask(ctx, params.Arguments)
	case "cleanup_tasks":
		return s.toolCleanupTasks(ctx)
	case "manage_agent":
		return s.toolManageAgent(ctx, params.Arguments)
	case "manage_rules":
		return s.toolManageRules(ctx, params.Arguments)
	case "list_models":
		return s.toolHook(ctx, "list_models", s.Models)
	case "doctor":
		return s.toolHook(ctx, "doctor", s.Doctor)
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
