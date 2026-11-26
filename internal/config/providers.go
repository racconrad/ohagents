package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/racconrad/ohagents/internal/safefile"
	"gopkg.in/yaml.v3"
)

// Provider is an agent backend selectable by its `app:` value. Binary is the CLI
// whose presence on PATH marks the provider as detected; empty means no fixed CLI.
type Provider struct {
	ID     string
	Binary string
}

// Providers lists every selectable provider in display order.
var Providers = []Provider{
	{ID: "claude", Binary: "claude"},
	{ID: "codex", Binary: "codex"},
	{ID: "agy", Binary: "agy"},
	{ID: "opencode", Binary: "opencode"},
	{ID: "acp"},
	{ID: "http"},
}

// IsProvider reports whether id names a selectable provider.
func IsProvider(id string) bool {
	for _, p := range Providers {
		if p.ID == id {
			return true
		}
	}
	return false
}

// CanonicalProvider maps aliases and recognized provider names to their canonical ID.
func CanonicalProvider(id string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(id)) {
	case "claude", "anthropic":
		return "claude", true
	case "codex", "openai", "chatgpt":
		return "codex", true
	case "agy", "antigravity", "gemini":
		return "agy", true
	case "opencode":
		return "opencode", true
	case "acp":
		return "acp", true
	case "http":
		return "http", true
	default:
		lower := strings.ToLower(strings.TrimSpace(id))
		if IsProvider(lower) {
			return lower, true
		}
		return "", false
	}
}

// ProviderTemplate returns the default agent used when a provider is enabled but has no agent yet.
func ProviderTemplate(id string) (AgentConfig, bool) {
	for _, a := range DefaultConfig().Agents {
		if a.App == id {
			return a, true
		}
	}
	if id == "opencode" {
		return AgentConfig{
			ID: "opencode", Title: "Worker: OpenCode", Role: "worker", App: "opencode",
			Command: "opencode", Model: "default", TokenLimit: 75000, Cwd: ".",
			Env: map[string]string{"ROLE": "worker", "AGENT_ID": "opencode"},
		}, true
	}
	return AgentConfig{}, false
}

// ProviderStates maps each provider used in the file to whether any of its agents is enabled.
func ProviderStates(path string) (map[string]bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file struct {
		Agents []AgentConfig `yaml:"agents"`
	}
	if err := yaml.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	states := map[string]bool{}
	for _, a := range file.Agents {
		if IsProvider(a.App) {
			states[a.App] = states[a.App] || a.IsEnabled()
		}
	}
	return states, nil
}

// UpdateProviders sets each provider agent's enabled flag to want(app, current), first adding a
// default agent for every provider in add that has none. It keeps the orchestrator on an enabled
// agent, refuses a result with no enabled agent, and returns notes describing side effects.
func UpdateProviders(path string, want func(app string, enabled bool) bool, add []string) ([]string, error) {
	doc, err := readYAMLDoc(path)
	if err != nil {
		return nil, err
	}
	root := doc.Content[0]
	agents := mapValue(root, "agents", yaml.SequenceNode)
	notes, err := addProviderAgents(agents, add)
	if err != nil {
		return nil, err
	}
	list, err := decodeAgents(agents)
	if err != nil {
		return nil, err
	}
	for i, a := range list {
		if !IsProvider(a.App) {
			continue
		}
		if next := want(a.App, a.IsEnabled()); next != a.IsEnabled() {
			setScalar(agents.Content[i], "enabled", strconv.FormatBool(next))
		}
	}
	more, err := repointOrchestrator(root, agents)
	if err != nil {
		return nil, err
	}
	notes = append(notes, more...)

	cfg := DefaultConfig()
	if err := doc.Decode(cfg); err != nil {
		return nil, err
	}
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("resulting config would be invalid: %w", err)
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return nil, err
	}
	return notes, safefile.Write(path, out, 0o600)
}

func addProviderAgents(agents *yaml.Node, add []string) ([]string, error) {
	var notes []string
	for _, id := range add {
		list, err := decodeAgents(agents)
		if err != nil {
			return nil, err
		}
		if hasAgent(list, func(a AgentConfig) bool { return a.App == id }) {
			continue
		}
		tpl, ok := ProviderTemplate(id)
		if !ok {
			notes = append(notes, fmt.Sprintf("provider %s has no agents and no default template; add one to agents.yaml", id))
			continue
		}
		base := tpl.ID
		for n := 2; hasAgent(list, func(a AgentConfig) bool { return a.ID == tpl.ID }); n++ {
			tpl.ID = fmt.Sprintf("%s-%d", base, n)
		}
		tpl.Role = "worker"
		var node yaml.Node
		if err := node.Encode(tpl); err != nil {
			return nil, err
		}
		agents.Content = append(agents.Content, &node)
		notes = append(notes, fmt.Sprintf("added default %s agent %q", id, tpl.ID))
	}
	return notes, nil
}

// repointOrchestrator moves the orchestrator to the first enabled agent when its agent is
// disabled, and promotes that agent to leader when no enabled leader remains.
func repointOrchestrator(root, agents *yaml.Node) ([]string, error) {
	list, err := decodeAgents(agents)
	if err != nil {
		return nil, err
	}
	if !hasAgent(list, AgentConfig.IsEnabled) {
		return nil, fmt.Errorf("refusing to disable every provider: at least one agent must stay enabled")
	}
	usable := func(a AgentConfig) bool { return a.IsEnabled() && a.Role != "monitor" }
	orch := mapValue(root, "orchestrator", yaml.MappingNode)
	current := scalarValue(orch, "agent_id")
	idx := indexAgent(list, func(a AgentConfig) bool { return a.ID == current && usable(a) })
	var notes []string
	if idx < 0 {
		idx = indexAgent(list, usable)
		if idx < 0 {
			return nil, fmt.Errorf("no enabled non-monitor agent can act as orchestrator")
		}
		setScalar(orch, "agent_id", list[idx].ID)
		setScalar(orch, "model", list[idx].Model)
		notes = append(notes, fmt.Sprintf("orchestrator re-pointed from %q to %q", current, list[idx].ID))
	}
	if !hasAgent(list, func(a AgentConfig) bool { return a.IsEnabled() && a.Role == "leader" }) {
		setScalar(agents.Content[idx], "role", "leader")
		notes = append(notes, fmt.Sprintf("agent %q promoted to leader (no enabled leader left)", list[idx].ID))
	}
	return notes, nil
}

func decodeAgents(agents *yaml.Node) ([]AgentConfig, error) {
	list := make([]AgentConfig, len(agents.Content))
	for i, item := range agents.Content {
		if err := item.Decode(&list[i]); err != nil {
			return nil, fmt.Errorf("decode agent %d: %w", i, err)
		}
	}
	return list, nil
}

func indexAgent(list []AgentConfig, match func(AgentConfig) bool) int {
	for i, a := range list {
		if match(a) {
			return i
		}
	}
	return -1
}

func hasAgent(list []AgentConfig, match func(AgentConfig) bool) bool {
	return indexAgent(list, match) >= 0
}
