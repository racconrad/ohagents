package config

import (
	"fmt"
	"slices"
	"strings"
)

// RulesForAgent returns the general rules, matching tool rules, and per-agent rules for agentID.
func (c *Config) RulesForAgent(agentID string) (general []string, tools []ToolRule, agentRules []string) {
	if c == nil {
		return nil, nil, nil
	}
	for _, r := range c.Rules.General {
		if s := strings.TrimSpace(r); s != "" {
			general = append(general, s)
		}
	}
	var agentTools []string
	for _, a := range c.Agents {
		if strings.EqualFold(a.ID, agentID) {
			for _, r := range a.Rules {
				if s := strings.TrimSpace(r); s != "" {
					agentRules = append(agentRules, s)
				}
			}
			agentTools = a.Tools
			break
		}
	}
	for _, tool := range c.Rules.Tools {
		if toolAppliesTo(tool, agentID, agentTools) {
			tools = append(tools, tool)
		}
	}
	return general, tools, agentRules
}

func toolAppliesTo(tool ToolRule, agentID string, agentTools []string) bool {
	if len(tool.Agents) == 0 {
		return true
	}
	for _, id := range tool.Agents {
		if strings.EqualFold(strings.TrimSpace(id), agentID) || strings.TrimSpace(id) == "*" {
			return true
		}
	}
	for _, name := range agentTools {
		if strings.EqualFold(strings.TrimSpace(name), tool.Name) {
			return true
		}
	}
	return false
}

// AssignedToolNames returns the names of all tool rules that apply to agentID.
func (c *Config) AssignedToolNames(agentID string) []string {
	_, tools, _ := c.RulesForAgent(agentID)
	names := make([]string, 0, len(tools))
	for _, t := range tools {
		if !slices.Contains(names, t.Name) {
			names = append(names, t.Name)
		}
	}
	return names
}

// FormatRulesForAgent builds a concise prompt block with all rules assigned to agentID.
// Returns an empty string when no rules apply.
func (c *Config) FormatRulesForAgent(agentID string) string {
	general, tools, agentRules := c.RulesForAgent(agentID)
	var lines []string
	for _, r := range general {
		lines = append(lines, "- "+r)
	}
	for _, t := range tools {
		rule := strings.TrimSpace(t.Rule)
		if rule == "" {
			rule = strings.TrimSpace(t.Description)
		}
		if rule != "" {
			lines = append(lines, fmt.Sprintf("- [%s] %s", t.Name, rule))
		}
	}
	for _, r := range agentRules {
		lines = append(lines, "- "+r)
	}
	if len(lines) == 0 {
		return ""
	}
	return "=== ASSIGNED RULES & TOOLS ===\n" + strings.Join(lines, "\n") + "\n==============================\n\n"
}
