package provider

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// claudeBlock is one content block of an assistant message in Claude's stream-json output.
type claudeBlock struct {
	Type  string `json:"type"`
	Text  string `json:"text"`
	Name  string `json:"name"`
	Input struct {
		Skill string `json:"skill"`
	} `json:"input"`
}

type claudeEvent struct {
	Type       string `json:"type"`
	Subtype    string `json:"subtype"`
	Skills     []any  `json:"skills"`
	MCPServers []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"mcp_servers"`
	Message struct {
		Content []claudeBlock `json:"content"`
	} `json:"message"`
}

// activity counts the skills and MCP servers a run actually called.
type activity struct {
	skills map[string]int
	mcp    map[string]int
}

func (a *activity) add(b claudeBlock) {
	switch {
	case b.Type != "tool_use":
	case b.Name == "Skill" && b.Input.Skill != "":
		if a.skills == nil {
			a.skills = map[string]int{}
		}
		a.skills[b.Input.Skill]++
	case strings.HasPrefix(b.Name, "mcp__"):
		server, _, _ := strings.Cut(strings.TrimPrefix(b.Name, "mcp__"), "__")
		if a.mcp == nil {
			a.mcp = map[string]int{}
		}
		a.mcp[server]++
	}
}

// names renders "name" or "name×N", sorted.
func names(counts map[string]int) []string {
	var out []string
	for name, n := range counts {
		if n > 1 {
			name = fmt.Sprintf("%s×%d", name, n)
		}
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Filter keeps only the events needed to decode the run (tool results are dropped so the output limit is not hit)
// and turns each into a short, readable progress line.
func (claudeDriver) Filter(line []byte) (keep []byte, progress string) {
	var event claudeEvent
	if json.Unmarshal(line, &event) != nil {
		return nil, ""
	}
	switch event.Type {
	case "result":
		return line, ""
	case "system":
		if event.Subtype != "init" {
			return nil, ""
		}
		return line, fmt.Sprintf("loaded: %d skills, %d MCP servers", len(event.Skills), len(event.MCPServers))
	case "assistant":
		var parts []string
		for _, b := range event.Message.Content {
			switch {
			case b.Type == "tool_use" && b.Name == "Skill":
				parts = append(parts, "skill "+b.Input.Skill)
			case b.Type == "tool_use" && strings.HasPrefix(b.Name, "mcp__"):
				parts = append(parts, "mcp "+strings.ReplaceAll(strings.TrimPrefix(b.Name, "mcp__"), "__", "."))
			case b.Type == "tool_use":
				parts = append(parts, "tool "+b.Name)
			case b.Type == "text" && strings.TrimSpace(b.Text) != "":
				parts = append(parts, clipLine(b.Text, 160))
			}
		}
		return line, strings.Join(parts, " | ")
	}
	return nil, ""
}

func clipLine(text string, limit int) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > limit {
		return string(r[:limit-1]) + "…"
	}
	return text
}

// claudeActivity scans the kept events for skill and MCP calls.
func claudeActivity(data []byte) (skills, mcp []string) {
	var a activity
	for _, line := range bytes.Split(data, []byte("\n")) {
		var event claudeEvent
		if len(line) == 0 || json.Unmarshal(line, &event) != nil || event.Type != "assistant" {
			continue
		}
		for _, b := range event.Message.Content {
			a.add(b)
		}
	}
	return names(a.skills), names(a.mcp)
}
