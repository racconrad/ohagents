package hub

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (s *Server) archiveDir() string {
	return filepath.Join(filepath.Dir(sessionStoragePath(s.cfg.Project.Root)), "archive", strings.TrimSuffix(filepath.Base(sessionStoragePath(s.cfg.Project.Root)), ".json"))
}

// archiveChatLocked moves the saved chat, with its pending plan, into the history. Caller must hold s.mu.
func (s *Server) archiveChatLocked() {
	if s.cfg == nil || s.cfg.Project.Root == "" {
		return
	}
	dir := s.archiveDir()
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	_ = os.Rename(sessionStoragePath(s.cfg.Project.Root), filepath.Join(dir, strconv.FormatInt(time.Now().UnixNano(), 10)+".json"))
}

type archivedChat struct {
	path string
	PersistedChat
}

// archivedChats returns this project's saved conversations, newest first.
func (s *Server) archivedChats() []archivedChat {
	files, _ := filepath.Glob(filepath.Join(s.archiveDir(), "*.json"))
	sort.Sort(sort.Reverse(sort.StringSlice(files)))
	var out []archivedChat
	for _, f := range files {
		data, err := os.ReadFile(f)
		var c archivedChat
		if err != nil || json.Unmarshal(data, &c.PersistedChat) != nil {
			continue
		}
		c.path = f
		out = append(out, c)
	}
	return out
}

// historyCommand answers "/history" and "/restore <n>". Caller must hold s.mu.
func (s *Server) historyCommand(clean string) string {
	chats := s.archivedChats()
	arg := strings.TrimSpace(strings.TrimPrefix(clean, "/restore"))
	if strings.HasPrefix(clean, "/history") {
		if len(chats) == 0 {
			return "No saved conversations. /clear saves the current one here."
		}
		var b strings.Builder
		for i, c := range chats {
			title := ""
			for _, m := range c.Messages {
				if m.Kind == "user" {
					title = clipTask(m.Text)
					break
				}
			}
			plan := ""
			if c.Plan != nil {
				plan = " · pending plan"
			}
			fmt.Fprintf(&b, "%d. %s · %d messages%s · %s\n", i+1, c.UpdatedAt.Format("02 Jan 15:04"), len(c.Messages), plan, title)
		}
		return b.String() + "\nRestore one with /restore <number>."
	}
	n, err := strconv.Atoi(arg)
	if err != nil || n < 1 || n > len(chats) {
		return "Usage: /restore <number> from /history."
	}
	if s.planning {
		return "An orchestration is running; wait for it or use /panic before restoring."
	}
	c := chats[n-1]
	s.archiveChatLocked()
	_ = os.Remove(c.path)
	s.chatHistory, s.pendingPlan, s.flow = append([]ChatMessage(nil), c.Messages...), c.Plan, c.Flow
	s.reconcilePlansLocked()
	s.saveMainChatHistoryLocked()
	note := "Conversation restored."
	if c.Plan != nil {
		if c.Plan.ID != "" {
			note += fmt.Sprintf(" Send /go %s to continue the pending plan.", c.Plan.ID)
		} else {
			note += " Send /go to continue the pending plan."
		}
	}
	return note
}
