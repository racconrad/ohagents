package hub

import (
	"github.com/racconrad/ohagents/internal/config"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// discoverWorktrees identifies all active git worktrees and agent workspaces in the project.
func (s *Server) discoverWorktrees() []WorktreeInfo {
	return s.annotateWorktrees(s.gitWorktrees())
}

// annotateWorktrees adds the agent workspaces to the git worktrees. Callers hold s.mu.
func (s *Server) annotateWorktrees(listed []WorktreeInfo) []WorktreeInfo {
	root := s.projectRoot()
	worktreesMap := make(map[string]*WorktreeInfo, len(listed))
	for i := range listed {
		wt := listed[i]
		worktreesMap[wt.Path] = &wt
	}

	for _, a := range s.cfg.Agents {
		ws := s.workspace(a)
		info, exists := worktreesMap[ws]
		if !exists {
			rel, err := filepath.Rel(root, ws)
			if err != nil {
				rel = ws
			}
			info = &WorktreeInfo{Path: rel}
			worktreesMap[ws] = info
		}
		label := a.ID
		if a.Name != "" {
			label = a.Name
		}
		info.Agents = append(info.Agents, label)
		if st, ok := s.agentStates[a.ID]; ok && (st.Status == "WORKING" || st.Status == "PLANNING") {
			info.Active = true
		}
	}

	result := make([]WorktreeInfo, 0, len(worktreesMap))
	for _, wt := range worktreesMap {
		rel, err := filepath.Rel(root, wt.Path)
		if err == nil && !strings.HasPrefix(rel, "..") {
			wt.Path = rel
		}
		result = append(result, *wt)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Path < result[j].Path })
	return result
}

func (s *Server) workspace(a config.AgentConfig) string {
	return config.WorkspacePath(s.cfg.Project.Root, a)
}
func (s *Server) workspaceBusy(a config.AgentConfig) bool {
	return s.workspaceBusyExcluding(a, "")
}

func (s *Server) workspaceBusyExcluding(a config.AgentConfig, excludeID string) bool {
	path := s.workspace(a)
	for _, other := range s.cfg.Agents {
		if other.ID == excludeID {
			continue
		}
		if (s.agentStates[other.ID].Status == "WORKING" || s.attachedActive(other.ID)) && overlappingPaths(s.workspace(other), path) {
			return true
		}
	}
	return false
}

func overlappingPaths(a, b string) bool {
	inside := func(parent, child string) bool {
		rel, err := filepath.Rel(parent, child)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	return inside(a, b) || inside(b, a)
}

func (s *Server) projectRoot() string {
	root, err := filepath.Abs(s.cfg.Project.Root)
	if err != nil {
		return s.cfg.Project.Root
	}
	return root
}

// worktreeDiff returns the git diff and file status for a given worktree relative path.
func (s *Server) worktreeDiff(relPath string) (string, error) {
	target := s.projectRoot()
	if relPath != "" && relPath != "." {
		target = filepath.Join(s.projectRoot(), relPath)
	}

	if _, err := os.Stat(target); err != nil {
		return "", err
	}

	cmd := exec.Command("git", "-C", target, "diff", "HEAD")
	out, err := cmd.CombinedOutput()
	if err != nil || len(out) == 0 {
		cmdFallback := exec.Command("git", "-C", target, "diff")
		if fallbackOut, fErr := cmdFallback.CombinedOutput(); fErr == nil && len(fallbackOut) > 0 {
			out = fallbackOut
			err = nil
		}
	}

	statusCmd := exec.Command("git", "-C", target, "status", "--short")
	statusOut, _ := statusCmd.CombinedOutput()

	var result strings.Builder
	if len(statusOut) > 0 {
		result.WriteString("Files modified/untracked:\n")
		result.Write(statusOut)
		result.WriteString("\n")
	}

	if len(out) > 0 {
		result.WriteString("Diff:\n")
		result.Write(out)
	}

	if result.Len() == 0 {
		return "Clean working tree: no unstaged or uncommitted changes.", nil
	}
	return strings.TrimSpace(result.String()), nil
}
