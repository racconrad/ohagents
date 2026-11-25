package hub

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// toolPreference enforces generic tool-call efficiency without coupling to any external service.
const toolPreference = "Tool call efficiency rules:\n" +
	"1. Multi-Tool Calling: execute independent tool calls in parallel within a single turn instead of sequential roundtrips.\n" +
	"2. Compact Payloads: read files with targeted line ranges; keep CLI output concise.\n" +
	"3. Delegation: delegate broad searches or independent work to specialized workers to preserve orchestrator context."

// environmentTips checks only the tool rules explicitly configured in agents.yaml.
func (s *Server) environmentTips() []string {
	if s.cfg == nil || len(s.cfg.Rules.Tools) == 0 {
		return nil
	}
	root := s.cfg.Project.Root
	var tips []string
	for _, tool := range s.cfg.Rules.Tools {
		missing := false
		var reason string
		if tool.Command != "" {
			if _, err := exec.LookPath(tool.Command); err != nil {
				missing = true
				reason = "command not installed or not in PATH"
			}
		}
		if tool.File != "" && !missing {
			if _, err := os.Stat(filepath.Join(root, tool.File)); err != nil {
				missing = true
				reason = "not initialized in project"
			}
		}
		if tool.Skill != "" && !missing {
			if !s.hasSkill(tool.Skill) {
				missing = true
				reason = "skill not found in skill library"
			}
		}
		if missing {
			desc := tool.Description
			if desc == "" {
				desc = tool.Rule
			}
			if desc == "" {
				desc = reason
			} else {
				desc = desc + " (" + reason + ")"
			}
			tips = append(tips, fmt.Sprintf("%s: %s", tool.Name, desc))
		}
	}
	return tips
}

func (s *Server) hasSkill(name string) bool {
	for _, sk := range s.discoverSkills() {
		if sk.Name == name {
			return true
		}
	}
	return false
}

// suggestEnvironment posts missing configured tool tips once; a repeat start stays quiet.
func (s *Server) suggestEnvironment() {
	tips := s.environmentTips()
	if len(tips) == 0 {
		return
	}
	text := "Missing configured tools for this project:\n- " + strings.Join(tips, "\n- ")
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.chatHistory {
		if m.Text == text {
			return
		}
	}
	s.conversation("system", s.activeLeaderID, text, "final")
}
