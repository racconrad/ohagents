package hub

import (
	"regexp"
	"strings"
)

// integrationFor finds the agent configured for a keyword in the message, so the request runs with that CLI's own skills and MCP.
func (s *Server) integrationFor(prompt string) (string, bool) {
	text := strings.ToLower(prompt)
	for _, in := range s.cfg.Orchestrator.Integrations {
		for _, word := range in.Keywords {
			if word != "" && regexp.MustCompile(`\b`+regexp.QuoteMeta(strings.ToLower(word))+`\b`).MatchString(text) {
				return in.Agent, true
			}
		}
	}
	return "", false
}
