package hub

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// worktreeTTL keeps /status from running `git worktree list` on every poll.
const worktreeTTL = 5 * time.Second

type worktreeCache struct {
	mu      sync.Mutex
	at      time.Time
	root    string
	entries []WorktreeInfo
}

// gitWorktrees lists the git worktrees of the project. It shells out, so callers must not hold s.mu.
func (s *Server) gitWorktrees() []WorktreeInfo {
	root := s.projectRoot()
	c := &s.wtCache
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.root != root || time.Since(c.at) > worktreeTTL {
		c.root, c.at, c.entries = root, time.Now(), listGitWorktrees(root)
	}
	return append([]WorktreeInfo(nil), c.entries...)
}

func listGitWorktrees(root string) []WorktreeInfo {
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		return nil
	}
	cmd := exec.Command("git", "worktree", "list", "--porcelain")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var listed []WorktreeInfo
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "worktree "):
			listed = append(listed, WorktreeInfo{Path: strings.TrimPrefix(line, "worktree ")})
		case len(listed) == 0:
		case strings.HasPrefix(line, "HEAD "):
			listed[len(listed)-1].Head = strings.TrimPrefix(line, "HEAD ")
		case strings.HasPrefix(line, "branch "):
			listed[len(listed)-1].Branch = strings.TrimPrefix(strings.TrimPrefix(line, "branch "), "refs/heads/")
		}
	}
	return listed
}
