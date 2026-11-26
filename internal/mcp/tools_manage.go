package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/hub"
)

func manageToolDefinitions() []toolDefinition {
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
