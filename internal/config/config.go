package config

import (
	"fmt"
	"os"
	"path/filepath"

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

type PrerequisiteTool struct {
	Name        string `yaml:"name" json:"name"`
	Command     string `yaml:"command,omitempty" json:"command,omitempty"`
	Skill       string `yaml:"skill,omitempty" json:"skill,omitempty"`
	File        string `yaml:"file,omitempty" json:"file,omitempty"`
	Description string `yaml:"description,omitempty" json:"description,omitempty"`
	Required    bool   `yaml:"required,omitempty" json:"required,omitempty"`
}

type PrerequisitesConfig struct {
	Enabled bool               `yaml:"enabled" json:"enabled"`
	Tools   []PrerequisiteTool `yaml:"tools" json:"tools"`
}

type ObsidianConfig struct {
	Enabled   bool   `yaml:"enabled" json:"enabled"`
	VaultPath string `yaml:"vault_path,omitempty" json:"vault_path,omitempty"`
	TasksFile string `yaml:"tasks_file,omitempty" json:"tasks_file,omitempty"` // e.g. "Projects/MyProject/Tasks.md"
}

type KittyConfig struct {
	Socket             string `yaml:"socket" json:"socket"`
	Layout             string `yaml:"layout" json:"layout"`
	AllowRemoteControl string `yaml:"allow_remote_control" json:"allow_remote_control"`
	ShowDashboardPane  bool   `yaml:"show_dashboard_pane" json:"show_dashboard_pane"`
}

type HubConfig struct {
	Listen string `yaml:"listen" json:"listen"`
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
	Kitty          KittyConfig          `yaml:"kitty" json:"kitty"`
	Hub            HubConfig            `yaml:"hub" json:"hub"`
	ModelRouting   ModelRoutingConfig   `yaml:"model_routing" json:"model_routing"`
	TokenSafeguard TokenSafeguardConfig `yaml:"token_safeguard" json:"token_safeguard"`
	Security       SecurityConfig       `yaml:"security" json:"security"`
	Obsidian       ObsidianConfig       `yaml:"obsidian" json:"obsidian"`
	Prerequisites  PrerequisitesConfig  `yaml:"prerequisites,omitempty" json:"prerequisites,omitempty"`
	SharedPrompt   string               `yaml:"shared_prompt,omitempty" json:"shared_prompt,omitempty"`
	BasePrompts    map[string]string    `yaml:"base_prompts,omitempty" json:"base_prompts,omitempty"`
	Agents         []AgentConfig        `yaml:"agents" json:"agents"`
	Source         string               `yaml:"-" json:"-"` // file that new agents are persisted to
}

// DefaultSocketPath returns a secure, user-isolated socket path.
func DefaultSocketPath() string {
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")
	if runtimeDir != "" {
		return filepath.Join(runtimeDir, "kagents.sock")
	}
	return filepath.Join(os.TempDir(), fmt.Sprintf("kagents-%d.sock", os.Getuid()))
}

// DefaultConfig returns a secure default multi-agent configuration with routing, safeguard, and obsidian support.
func DefaultConfig() *Config {
	return &Config{
		Orchestrator: OrchestratorConfig{Enabled: true, AgentID: "leader", MaxParallel: 2, MaxSteps: 6},
		Project: ProjectConfig{
			Name: "agent-mesh",
			Root: ".",
		},
		Kitty: KittyConfig{
			Socket:             DefaultSocketPath(),
			Layout:             "splits",
			AllowRemoteControl: "socket-only",
			ShowDashboardPane:  true,
		},
		Hub: HubConfig{
			Listen: "127.0.0.1:9099",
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
		SharedPrompt: "Multi-agent collaborative methodology:\n- Coordinate through the Team Leader and respect component boundaries.\n- Make minimal, verified changes; test thoroughly.\n- To delegate a subtask to a peer: kagents delegate --to <agent-id> --task '<instructions>'\n- To redirect work or ask the orchestrator to reassign: kagents delegate --to leader --task '<details>'\n- Never execute destructive host commands (e.g. force-delete, force-push).",
		Obsidian: ObsidianConfig{
			Enabled:   false,
			VaultPath: "",
			TasksFile: "Tasks.md",
		},
		Prerequisites: PrerequisitesConfig{
			Enabled: true,
			Tools: []PrerequisiteTool{
				{Name: "git", Command: "git", File: ".git", Description: "Version control and worktree management"},
				{Name: "codegraph", Command: "codegraph", Skill: "codegraph", File: ".codegraph", Description: "Codebase structural graph navigation"},
				{Name: "engram", Command: "engram", Description: "Persistent memory and context coordination"},
				{Name: "obsidian-manage", Skill: "obsidian-manage", Description: "Obsidian documentation, phases and tasks synchronization"},
			},
		},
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
					"ROLE":        "leader",
					"KAGENTS_HUB": "http://127.0.0.1:9099",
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
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "kagents", "agents.yaml")
	}
	home, err := os.UserHomeDir()
	if err == nil {
		return filepath.Join(home, ".config", "kagents", "agents.yaml")
	}
	return ""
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
	return os.WriteFile(path, data, 0600)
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
