package hub

import (
	"context"
	"os/exec"
	"strings"
	"time"
)

const (
	shellTimeout  = 60 * time.Second
	shellMaxBytes = 8 << 10
)

// runShell executes a user-typed "!command" in the project folder; no agent is involved.
func (s *Server) runShell(command string) {
	defer s.wg.Done()
	s.mu.RLock()
	root := s.projectRoot()
	s.mu.RUnlock()
	ctx, cancel := context.WithTimeout(s.ctx, shellTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "sh", "-c", command)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	if len(text) > shellMaxBytes {
		text = text[:shellMaxBytes] + "\n[output truncated]"
	}
	if err != nil {
		text += "\n[" + err.Error() + "]"
	}
	if strings.TrimSpace(text) == "" {
		text = "[no output]"
	}
	s.mu.Lock()
	s.conversation("shell", "", "```\n"+strings.TrimSpace(text)+"\n```", "final")
	s.mu.Unlock()
}
