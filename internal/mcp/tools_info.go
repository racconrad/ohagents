package mcp

import (
	"context"
	"fmt"
)

// Hook builds a report from state this package cannot reach (config file, CLI checks); the CLI wires it in.
type Hook func(context.Context) (any, error)

func infoToolDefinitions() []toolDefinition {
	empty := map[string]any{"type": "object", "properties": map[string]any{}}
	return []toolDefinition{
		{
			Name:        "list_models",
			Description: "List models and reasoning-effort levels per provider and agent, flagging configured models the CLI does not offer.",
			InputSchema: empty,
		},
		{
			Name:        "doctor",
			Description: "Check binary, hub, MCP, agent CLIs, clients, and tool rules. Read-only; sends no prompts.",
			InputSchema: empty,
		},
	}
}

func (s *Server) toolHook(ctx context.Context, name string, hook Hook) callToolResult {
	if hook == nil {
		return errorResult(fmt.Sprintf("%s is not available in this server", name))
	}
	out, err := hook(ctx)
	if err != nil {
		return errorResult(err.Error())
	}
	return jsonResult(out)
}
