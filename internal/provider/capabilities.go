package provider

import "github.com/racconrad/ohagents/internal/config"

// Lean reports whether a Claude run skips the user's skills and MCP servers, which cost ~15k tokens on every call.
// A profile brings its own tools, so it runs full unless the agent says otherwise.
func Lean(agent config.AgentConfig) bool {
	switch agent.Capabilities {
	case "lean":
		return true
	case "full":
		return false
	}
	return agent.Profile == ""
}
