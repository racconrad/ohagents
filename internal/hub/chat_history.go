package hub

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// PersistedChat holds the saved main chat history for a project session.
type PersistedChat struct {
	ProjectRoot string        `json:"project_root"`
	UpdatedAt   time.Time     `json:"updated_at"`
	Messages    []ChatMessage `json:"messages"`
	Plan        *taskPlan     `json:"plan,omitempty"`
	Flow        []FlowStep    `json:"flow,omitempty"`
}

func sessionStoragePath(projectRoot string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.TempDir()
	}
	dir := filepath.Join(home, ".config", "kagents", "sessions")
	_ = os.MkdirAll(dir, 0700)

	// A relative root such as "." would make every project share one history file.
	if abs, err := filepath.Abs(projectRoot); err == nil {
		projectRoot = abs
	}
	h := sha256.Sum256([]byte(projectRoot))
	name := "chat_" + hex.EncodeToString(h[:8]) + ".json"
	return filepath.Join(dir, name)
}

// saveMainChatHistoryLocked schedules a write of the chat; persistLoop does it off the lock.
func (s *Server) saveMainChatHistoryLocked() { s.markDirty() }

// chatSnapshotLocked is what gets written for the main chat. Caller must hold s.mu.
func (s *Server) chatSnapshotLocked() PersistedChat {
	// Main chat messages, worker questions and plan step results (the team channel
	// messages other agents rely on); raw telemetry is excluded.
	var mainChat []ChatMessage
	for _, m := range s.chatHistory {
		if m.Kind == "user" || m.Kind == "final" || m.Kind == "chat" || m.Kind == "flow" || m.Kind == "route" || m.Kind == "result" {
			mainChat = append(mainChat, m)
		}
	}
	return PersistedChat{ProjectRoot: s.cfg.Project.Root, UpdatedAt: time.Now(), Messages: mainChat, Plan: s.pendingPlan, Flow: s.flow}
}

// loadMainChatHistory loads previously saved main chat history for this project.
func (s *Server) loadMainChatHistory() {
	if s.cfg == nil || s.cfg.Project.Root == "" {
		return
	}
	path := sessionStoragePath(s.cfg.Project.Root)
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}

	var saved PersistedChat
	if err := json.Unmarshal(data, &saved); err != nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.chatHistory) == 0 && (len(saved.Messages) > 0 || saved.Plan != nil) {
		s.chatHistory = append([]ChatMessage(nil), saved.Messages...)
		s.pendingPlan, s.flow = saved.Plan, saved.Flow
		s.reconcilePlansLocked()
	}
}

// clearPersistedChat deletes saved chat history for this project.
func (s *Server) clearPersistedChat() {
	if s.cfg == nil || s.cfg.Project.Root == "" {
		return
	}
	path := sessionStoragePath(s.cfg.Project.Root)
	_ = os.Remove(path)
}
