package config

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/racconrad/ohagents/internal/safefile"
	"gopkg.in/yaml.v3"
)

type AgentConfig struct {
	Enabled            *bool             `yaml:"enabled,omitempty" json:"enabled,omitempty"`
	Models             []ModelConfig     `yaml:"models,omitempty" json:"models,omitempty"`
	ID                 string            `yaml:"id" json:"id"`
	Name               string            `yaml:"name,omitempty" json:"name,omitempty"` // short display name; falls back to ID
	Title              string            `yaml:"title" json:"title"`
	Role               string            `yaml:"role" json:"role"` // "leader", "worker", "monitor"
	App                string            `yaml:"app" json:"app"`   // "claude", "codex", "agy", "opencode", "custom"
	Command            string            `yaml:"command" json:"command"`
	CommandTemplate    string            `yaml:"command_template,omitempty" json:"command_template,omitempty"` // e.g. "{{.Cmd}} exec {{.Prompt}} --model {{.Model}}"
	Model              string            `yaml:"model,omitempty" json:"model,omitempty"`
	TokenLimit         int64             `yaml:"token_limit,omitempty" json:"token_limit,omitempty"` // safeguard per agent
	Args               []string          `yaml:"args,omitempty" json:"args,omitempty"`
	Cwd                string            `yaml:"cwd,omitempty" json:"cwd,omitempty"`
	Worktree           string            `yaml:"worktree,omitempty" json:"worktree,omitempty"`
	Env                map[string]string `yaml:"env,omitempty" json:"env,omitempty"`
	Kind               string            `yaml:"kind,omitempty" json:"kind,omitempty"`         // free label: coder, reviewer, researcher
	Priority           int               `yaml:"priority,omitempty" json:"priority,omitempty"` // 1 = first; 0 = unset, listed last
	Icon               string            `yaml:"icon,omitempty" json:"icon,omitempty"`
	Summary            string            `yaml:"summary,omitempty" json:"summary,omitempty"`
	EffortByComplexity map[string]string `yaml:"effort_by_complexity,omitempty" json:"effort_by_complexity,omitempty"` // task complexity -> effort, overrides the model effort
	Capabilities       string            `yaml:"capabilities,omitempty" json:"capabilities,omitempty"`                 // claude only: lean skips skills and MCP, full loads them
	Profile            string            `yaml:"profile,omitempty" json:"profile,omitempty"`                           // provider-native preset: claude --agent, codex --profile, agy --agent
	Instructions       string            `yaml:"instructions,omitempty" json:"instructions,omitempty"`                 // role prompt added to every task
	BasePrompt         string            `yaml:"base_prompt,omitempty" json:"base_prompt,omitempty"`                   // agent-specific base persona or system instructions
	Prompt             string            `yaml:"prompt,omitempty" json:"prompt,omitempty"`                             // alias for base_prompt
	Tasks              []string          `yaml:"tasks,omitempty" json:"tasks,omitempty"`                               // what this agent is for
	Rules              []string          `yaml:"rules,omitempty" json:"rules,omitempty"`                               // agent-specific behavioral rules
	Tools              []string          `yaml:"tools,omitempty" json:"tools,omitempty"`                               // named tool rules explicitly assigned to this agent
}

type ModelRoutingConfig struct {
	Enabled bool   `yaml:"enabled" json:"enabled"`
	Low     string `yaml:"low" json:"low"`       // Fast / cheap: haiku, flash, mini
	Medium  string `yaml:"medium" json:"medium"` // Balanced: sonnet, gpt-4o
	High    string `yaml:"high" json:"high"`     // Deep reasoning: opus, o3-mini, pro
}

type TokenSafeguardConfig struct {
	MaxSessionTokens int64 `yaml:"max_session_tokens" json:"max_session_tokens"`
	MaxTaskTokens    int64 `yaml:"max_task_tokens" json:"max_task_tokens"`
	WarnThresholdPct int   `yaml:"warn_threshold_pct" json:"warn_threshold_pct"` // e.g. 80%
}

// ToolRule defines a configurable external tool/service rule (e.g. codegraph, engram, linters)
// checked for readiness and injected into matching agents' prompts.
type ToolRule struct {
	Name        string   `yaml:"name" json:"name"`
	Command     string   `yaml:"command,omitempty" json:"command,omitempty"`
	Skill       string   `yaml:"skill,omitempty" json:"skill,omitempty"`
	File        string   `yaml:"file,omitempty" json:"file,omitempty"`
	Description string   `yaml:"description,omitempty" json:"description,omitempty"`
	Rule        string   `yaml:"rule,omitempty" json:"rule,omitempty"`
	Agents      []string `yaml:"agents,omitempty" json:"agents,omitempty"` // empty applies to all agents
	Required    bool     `yaml:"required,omitempty" json:"required,omitempty"`
}

// RulesConfig holds general rules and tool-specific rules assigned across agents.
type RulesConfig struct {
	General []string   `yaml:"general,omitempty" json:"general,omitempty"`
	Tools   []ToolRule `yaml:"tools,omitempty" json:"tools,omitempty"`
}

type HubConfig struct {
	Listen string `yaml:"listen" json:"listen"`
	// MaxConcurrentTasks caps provider processes running at once; 0 falls back to orchestrator.max_parallel, then 4.
	MaxConcurrentTasks int `yaml:"max_concurrent_tasks,omitempty" json:"max_concurrent_tasks,omitempty"`
}

type WeeklyQuotaConfig struct {
	Enabled           bool     `yaml:"enabled" json:"enabled"`
	MinRemainingPct   *float64 `yaml:"min_remaining_pct,omitempty" json:"min_remaining_pct,omitempty"`
	Providers         []string `yaml:"providers,omitempty" json:"providers,omitempty"`
	ApprovalTokenHash string   `yaml:"approval_token_hash,omitempty" json:"-"`
}

func (w WeeklyQuotaConfig) EffectiveMinRemainingPct() float64 {
	if w.MinRemainingPct == nil {
		return 10.0
	}
	return *w.MinRemainingPct
}

func (w WeeklyQuotaConfig) Protects(provider string) bool {
	if !w.Enabled {
		return false
	}
	canon, ok := CanonicalProvider(provider)
	if !ok {
		return false
	}
	for _, p := range w.Providers {
		if c, ok := CanonicalProvider(p); ok && c == canon {
			return true
		}
	}
	return false
}

// MaxConcurrent is the effective cap on tasks running at once.
func (c *Config) MaxConcurrent() int {
	switch {
	case c.Hub.MaxConcurrentTasks > 0:
		return c.Hub.MaxConcurrentTasks
	case c.Orchestrator.MaxParallel > 0:
		return c.Orchestrator.MaxParallel
	}
	return 4
}

type SecurityConfig struct {
	PanicEnabled    bool     `yaml:"panic_enabled" json:"panic_enabled"`
	ConfirmActions  bool     `yaml:"confirm_actions" json:"confirm_actions"`
	BlockedCommands []string `yaml:"blocked_commands,omitempty" json:"blocked_commands,omitempty"`
}

type ProjectConfig struct {
	Name string `yaml:"name" json:"name"`
	Root string `yaml:"root" json:"root"`
}

type Config struct {
	Orchestrator   OrchestratorConfig   `yaml:"orchestrator" json:"orchestrator"`
	Project        ProjectConfig        `yaml:"project" json:"project"`
	Hub            HubConfig            `yaml:"hub" json:"hub"`
	WeeklyQuota    WeeklyQuotaConfig    `yaml:"weekly_quota,omitempty" json:"weekly_quota,omitempty"`
	ModelRouting   ModelRoutingConfig   `yaml:"model_routing" json:"model_routing"`
	TokenSafeguard TokenSafeguardConfig `yaml:"token_safeguard" json:"token_safeguard"`
	Security       SecurityConfig       `yaml:"security" json:"security"`
	Rules          RulesConfig          `yaml:"rules,omitempty" json:"rules,omitempty"`
	SharedPrompt   string               `yaml:"shared_prompt,omitempty" json:"shared_prompt,omitempty"`
	BasePrompts    map[string]string    `yaml:"base_prompts,omitempty" json:"base_prompts,omitempty"`
	Agents         []AgentConfig        `yaml:"agents" json:"agents"`
	Source         string               `yaml:"-" json:"-"` // file that new agents are persisted to
}

// DefaultConfig returns a minimal, portable default multi-agent configuration.
func DefaultConfig() *Config {
	return &Config{
		Orchestrator: OrchestratorConfig{Enabled: true, AgentID: "leader", MaxParallel: 2, MaxSteps: 6},
		Project: ProjectConfig{
			Name: "ohagents",
			Root: ".",
		},
		Hub: HubConfig{
			Listen: "127.0.0.1:9099",
		},
		WeeklyQuota: WeeklyQuotaConfig{
			Enabled:   false,
			Providers: []string{},
		},
		ModelRouting: ModelRoutingConfig{
			Enabled: true,
			Low:     "haiku",
			Medium:  "sonnet",
			High:    "opus",
		},
		TokenSafeguard: TokenSafeguardConfig{
			MaxSessionTokens: 50000000,
			MaxTaskTokens:    15000000,
			WarnThresholdPct: 80,
		},
		Security: SecurityConfig{
			PanicEnabled:    true,
			ConfirmActions:  false,
			BlockedCommands: []string{"rm -rf /", "git push --force", "mkfs"},
		},
		SharedPrompt: "Multi-agent collaborative methodology:\n- Coordinate through the Team Leader and respect component boundaries.\n- Make minimal, verified changes; test thoroughly.\n- To delegate a subtask to a peer: ohagents delegate --to <agent-id> --task '<instructions>'\n- Never execute destructive host commands (e.g. force-delete, force-push).",
		Rules:        RulesConfig{},
		Agents: []AgentConfig{
			{
				ID:         "leader",
				Title:      "Team Leader (Claude)",
				Role:       "leader",
				App:        "claude",
				Command:    "claude",
				Model:      "sonnet",
				Models:     []ModelConfig{{ID: "haiku", Tier: "low"}, {ID: "sonnet", Tier: "medium"}, {ID: "opus", Tier: "high"}},
				TokenLimit: 100000,
				Cwd:        ".",
				Env: map[string]string{
					"ROLE":         "leader",
					"OHAGENTS_HUB": "http://127.0.0.1:9099",
				},
			},
			{
				ID:         "codex",
				Title:      "Worker: Codex",
				Role:       "worker",
				App:        "codex",
				Command:    "codex",
				Model:      "default",
				TokenLimit: 75000,
				Cwd:        ".",
				Env: map[string]string{
					"ROLE":     "worker",
					"AGENT_ID": "codex",
				},
			},
			{
				ID:         "agy",
				Title:      "Worker: Antigravity",
				Role:       "worker",
				App:        "agy",
				Command:    "agy",
				Model:      "default",
				TokenLimit: 75000,
				Cwd:        ".",
				Env: map[string]string{
					"ROLE":     "worker",
					"AGENT_ID": "agy",
				},
			},
		},
	}
}

// GlobalConfigPath returns the canonical path to the user's global configuration file.
func GlobalConfigPath() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		base = filepath.Join(home, ".config")
	}
	primary := filepath.Join(base, "ohagents", "agents.yaml")
	if _, err := os.Stat(primary); err == nil {
		return primary
	}
	// Fall back to legacy path if it exists and the new one has not been created yet.
	legacy := filepath.Join(base, "kagents", "agents.yaml")
	if _, err := os.Stat(legacy); err == nil {
		return legacy
	}
	return primary
}

// Load reads and parses a YAML configuration file, merging with global configuration when available.
func Load(path string) (*Config, error) {
	cfg := DefaultConfig()

	// 1. Load global configuration if it exists
	globalPath := GlobalConfigPath()
	hasGlobal := false
	if globalPath != "" {
		if globalData, err := os.ReadFile(globalPath); err == nil {
			if err := yaml.Unmarshal(globalData, cfg); err != nil {
				return nil, fmt.Errorf("parse global config yaml (%s): %w", globalPath, err)
			}
			hasGlobal = true
		}
	}

	// 2. Load project-specific configuration
	projectFile := path
	if projectFile == "" {
		projectFile = "agents.yaml"
	}

	projectData, err := os.ReadFile(projectFile)
	if err != nil {
		// If an explicit non-default path was specified, fail if not found
		if path != "" && path != "agents.yaml" {
			return nil, fmt.Errorf("read config file: %w", err)
		}
		// If default agents.yaml is missing but global config exists, use global config
		if hasGlobal {
			if err := cfg.Validate(); err != nil {
				return nil, fmt.Errorf("validate config: %w", err)
			}
			cfg.Source = globalPath
			return cfg, nil
		}
		return nil, fmt.Errorf("read config file: %w", err)
	}

	projectCfg := *cfg
	projectCfg.Source = projectFile
	if err := yaml.Unmarshal(projectData, &projectCfg); err != nil {
		return nil, fmt.Errorf("parse config yaml: %w", err)
	}

	// Merge agents: project agents override or extend global agents by ID
	if len(projectCfg.Agents) > 0 && hasGlobal {
		agentMap := make(map[string]AgentConfig)
		for _, a := range cfg.Agents {
			agentMap[a.ID] = a
		}
		for _, a := range projectCfg.Agents {
			agentMap[a.ID] = a
		}
		var mergedAgents []AgentConfig
		for _, a := range projectCfg.Agents {
			mergedAgents = append(mergedAgents, a)
			delete(agentMap, a.ID)
		}
		for _, a := range cfg.Agents {
			if remaining, exists := agentMap[a.ID]; exists {
				mergedAgents = append(mergedAgents, remaining)
			}
		}
		projectCfg.Agents = mergedAgents
	}

	if err := projectCfg.Validate(); err != nil {
		return nil, fmt.Errorf("validate config: %w", err)
	}

	return &projectCfg, nil
}

// Save writes configuration to a YAML file.
func (c *Config) Save(path string) error {
	data, err := yaml.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	return safefile.Write(path, data, 0o600)
}

// WorkspacePath is the directory an agent works in: its worktree or cwd, relative to the project root.
func WorkspacePath(root string, a AgentConfig) string {
	path := a.Cwd
	if a.Worktree != "" {
		path = a.Worktree
	}
	if path == "" {
		path = root
	} else if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	if real, err := filepath.EvalSymlinks(absolute); err == nil {
		return real
	}
	return absolute
}
