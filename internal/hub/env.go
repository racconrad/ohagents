package hub

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// toolPreference steers agents to the cheapest reliable sources before they reach for other skills and enforces tool call efficiency.
const toolPreference = "Tool preference and optimization rules:\n" +
	"1. Sources: for project docs, plans, and tasks, consult the obsidian-manage skill first; for code structure and symbols use codegraph before grep or broad file reads.\n" +
	"2. Multi-Tool Calling: execute independent tool calls in parallel within a single turn instead of sequential roundtrips.\n" +
	"3. Compact Payloads: read files with targeted line ranges (StartLine/EndLine); pipe verbose CLI commands through head, tail, or grep.\n" +
	"4. Delegation: delegate broad multi-file searches or verbose research to specialized workers to preserve the orchestrator context."

// environmentTips lists the missing pieces of the project setup, based on configurable prerequisites in agents.yaml.
func (s *Server) environmentTips() []string {
	root := s.cfg.Project.Root
	var tips []string

	if s.cfg.Prerequisites.Enabled && len(s.cfg.Prerequisites.Tools) > 0 {
		for _, tool := range s.cfg.Prerequisites.Tools {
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
					desc = reason
				} else {
					desc = desc + " (" + reason + ")"
				}
				tips = append(tips, fmt.Sprintf("%s: %s", tool.Name, desc))
			}
		}
		return tips
	}

	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		tips = append(tips, "git: this folder is not a repository. Run `git init`.")
	}
	if _, err := exec.LookPath("engram"); err != nil {
		tips = append(tips, "engram: not installed, so agents lose memory between sessions.")
	}
	if _, err := os.Stat(filepath.Join(root, ".codegraph")); err != nil {
		tips = append(tips, "codegraph: no index. Run `codegraph init` so agents can query code structure.")
	}
	if !s.hasSkill("obsidian-manage") {
		tips = append(tips, "obsidian: the obsidian-manage skill was not found, so plans and tasks have no vault.")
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

// suggestEnvironment posts the setup tips once; a repeat start with the same tips stays quiet.
func (s *Server) suggestEnvironment() {
	tips := s.environmentTips()
	if len(tips) == 0 {
		return
	}
	text := "Suggested setup for this project:\n- " + strings.Join(tips, "\n- ")
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.chatHistory {
		if m.Text == text {
			return
		}
	}
	s.conversation("system", s.activeLeaderID, text, "final")
}
