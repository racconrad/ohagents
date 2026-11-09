package hub

import (
	"fmt"
	"strings"
)

const (
	leaderContextBudget = 16 << 10 // about 4k tokens of what happened outside the leader's own session
	leaderEntryMax      = 3 << 10
	leaderEntryMin      = 256
	leaderContextLines  = 40
)

// leaderSees says whether a chat entry belongs in the leader's context: user messages,
// replies, worker results and questions workers asked the orchestrator.
func (s *Server) leaderSees(m ChatMessage) bool {
	switch m.Kind {
	case "user", "result":
		return true
	case "final":
		if m.Channel == "team" {
			return m.Sender == "worker"
		}
		return m.AgentID == s.activeLeaderID || m.Sender == "orchestrator"
	}
	return false
}

func (s *Server) leaderLabel(m ChatMessage) string {
	switch {
	case m.Kind == "result" || m.Sender == "worker":
		return "@" + m.AgentID + " (team)"
	case m.Sender == "orchestrator" && m.AgentID != "" && m.AgentID != s.activeLeaderID:
		return "@" + m.AgentID + " (result)"
	}
	return m.Sender
}

// leaderContext picks the newest relevant entries that fit the budget, oldest first.
// Filtering happens before the cut, and an oversized message is clipped, never dropped.
// The caller holds s.mu.
func (s *Server) leaderContext() string {
	var lines []string
	used := 0
	for i := len(s.chatHistory) - 1; i >= 0 && len(lines) < leaderContextLines; i-- {
		m := s.chatHistory[i]
		if !s.leaderSees(m) {
			continue
		}
		prefix := s.leaderLabel(m) + ": "
		room := leaderContextBudget - used - len(prefix) - 1
		if room < leaderEntryMin {
			break
		}
		line := prefix + clipTo(m.Text, min(leaderEntryMax, room)) + "\n"
		used += len(line)
		lines = append(lines, line)
	}
	var b strings.Builder
	for i := len(lines) - 1; i >= 0; i-- {
		fmt.Fprint(&b, lines[i])
	}
	return b.String()
}
