package main

import (
	"bytes"
	"context"
	"encoding/json"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/mcp"
	"github.com/racconrad/ohagents/internal/provider"
)

type configuredModel struct {
	ID     string `json:"id"`
	Tier   string `json:"tier,omitempty"`
	Effort string `json:"effort,omitempty"`
	Note   string `json:"note,omitempty"`
}

type agentModels struct {
	ID         string            `json:"id"`
	Model      string            `json:"model"`
	TaskEffort bool              `json:"task_effort"` // takes the per-task effort of run_task
	Configured []configuredModel `json:"configured"`
}

type providerModels struct {
	Provider string               `json:"provider"`
	Listed   bool                 `json:"listed"` // false: the CLI cannot report its models
	Error    string               `json:"error,omitempty"`
	Models   []provider.ModelInfo `json:"models,omitempty"`
	Agents   []agentModels        `json:"agents"`
}

// modelsReport is the structured form of `ohagents models` for enabled agents.
func modelsReport(cfg *config.Config, list modelLister) []providerModels {
	var out []providerModels
	index := map[string]int{}
	for _, agent := range cfg.Agents {
		if !agent.IsEnabled() {
			continue
		}
		i, seen := index[agent.App]
		if !seen {
			available, ok, err := list(agent)
			p := providerModels{Provider: agent.App, Listed: ok && err == nil, Models: available}
			if err != nil {
				p.Error = err.Error()
			}
			i, index[agent.App] = len(out), len(out)
			out = append(out, p)
		}
		p := &out[i]
		am := agentModels{ID: agent.ID, Model: agent.Model, TaskEffort: provider.SupportsEffort(agent.App), Configured: []configuredModel{}}
		for _, m := range agent.Models {
			am.Configured = append(am.Configured, configuredModel{ID: m.ID, Tier: m.Tier, Effort: m.Effort, Note: modelNote(m, p.Models, p.Listed)})
		}
		p.Agents = append(p.Agents, am)
	}
	return out
}

// mcpHooks gives the MCP server list_models and doctor, reloading the config on every call.
func mcpHooks(srv *mcp.Server, confPath string) {
	srv.Models = func(context.Context) (any, error) {
		cfg, err := config.Load(confPath)
		if err != nil {
			return nil, err
		}
		return map[string]any{"providers": modelsReport(cfg, provider.AvailableModels), "task_efforts": []string{"auto", "low", "medium", "high", "max"}}, nil
	}
	srv.Doctor = func(context.Context) (any, error) {
		cfg, err := config.Load(confPath)
		if err != nil {
			return nil, err
		}
		var buf bytes.Buffer
		_ = diagnoseWithEnv(cfg, &buf, true, defaultDoctorEnv()) // failures are reported inside the JSON as healthy=false
		return json.RawMessage(buf.Bytes()), nil
	}
}
