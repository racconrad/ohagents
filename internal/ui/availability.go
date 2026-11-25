package ui

import "github.com/racconrad/ohagents/internal/hub"

// unavailable returns the glyph and short label of an agent the hub skips for new work; empty when it can take work.
func unavailable(agent *hub.AgentState) (string, string) {
	switch agent.Status {
	case "LIMITED":
		if agent.AvailableAt.IsZero() {
			return "", "limited"
		}
		return "", "limited until " + agent.AvailableAt.Local().Format("15:04")
	case "NEEDS_HUMAN":
		return "", "needs you"
	}
	return "", ""
}
