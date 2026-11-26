package hub

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxPersistedTasks  = 50
	maxPersistedOutput = 6 << 10
	maxPersistedStderr = 2 << 10
	maxPersistedTask   = 4 << 10
)

// savedRequest adds the unexported fields of a queued DelegateRequest, which JSON would skip.
type savedRequest struct {
	DelegateRequest
	PlanOnly          bool   `json:"plan_only,omitempty"`
	Internal          bool   `json:"internal,omitempty"`
	Kind              string `json:"kind,omitempty"`
	RequiredWorkspace string `json:"required_workspace,omitempty"`
	RoutingTask       string `json:"routing_task,omitempty"`
	Role              string `json:"role,omitempty"`
	Full              bool   `json:"full,omitempty"`
	TaskID            string `json:"task_id,omitempty"`
	Worktree          string `json:"worktree,omitempty"`
	Branch            string `json:"branch,omitempty"`
}

func (r savedRequest) request() DelegateRequest {
	d := r.DelegateRequest
	d.planOnly, d.internal, d.kind, d.requiredWorkspace, d.routingTask, d.role, d.full = r.PlanOnly, r.Internal, r.Kind, r.RequiredWorkspace, r.RoutingTask, r.Role, r.Full
	d.taskID, d.worktree, d.branch = r.TaskID, r.Worktree, r.Branch
	return d
}

type savedQuestion struct {
	Prompt  string   `json:"prompt"`
	Execute bool     `json:"execute"`
	Q       question `json:"q"`
}

// runtimeFile is the hub state a user expects to survive a restart. Attach leases are left out on
// purpose: they expire in seconds and a restarted hub must not believe a CLI is still open.
type runtimeFile struct {
	Tasks    []TaskRecord   `json:"tasks,omitempty"`
	Queue    []savedRequest `json:"queue,omitempty"`
	Inbox    []string       `json:"inbox,omitempty"`
	Question *savedQuestion `json:"question,omitempty"`
}

// runtimeSnapshotLocked copies the state with bounded text. Caller must hold s.mu.
func (s *Server) runtimeSnapshotLocked() runtimeFile {
	rf := runtimeFile{Inbox: append([]string(nil), s.inbox...)}
	for _, t := range s.tasks[max(0, len(s.tasks)-maxPersistedTasks):] {
		t.Task = clipText(t.Task, maxPersistedTask, false)
		t.Output = clipText(t.Output, maxPersistedOutput, true)
		t.Stderr = clipText(t.Stderr, maxPersistedStderr, true)
		t.Stdout, t.LiveOutput = "", ""
		rf.Tasks = append(rf.Tasks, t)
	}
	for _, r := range s.queue {
		rf.Queue = append(rf.Queue, savedRequest{r, r.planOnly, r.internal, r.kind, r.requiredWorkspace, r.routingTask, r.role, r.full, r.taskID, r.worktree, r.branch})
	}
	if q := s.pendingQuestion; q != nil {
		rf.Question = &savedQuestion{q.prompt, q.execute, q.q}
	}
	return rf
}

// loadRuntimeState restores the saved state. A task that was running when the hub died
// comes back failed, never running: its process is gone.
func (s *Server) loadRuntimeState() {
	if s.cfg == nil || s.cfg.Project.Root == "" {
		return
	}
	data, err := os.ReadFile(runtimeStatePath(s.cfg.Project.Root))
	if err != nil {
		return
	}
	var rf runtimeFile
	if json.Unmarshal(data, &rf) != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	interrupted := 0
	now := time.Now()
	for _, t := range rf.Tasks {
		if t.Status == "running" {
			interrupted++
			t.Status, t.ProcessState, t.PID = "failed", "interrupted", 0
			t.Error = "interrupted: the hub stopped while this task was running"
			t.CompletedAt = now
			t.Duration = now.Sub(t.CreatedAt).Round(time.Second).String()
		}
		s.tasks = append(s.tasks, t)
	}
	for _, r := range rf.Queue {
		s.queue = append(s.queue, r.request())
	}
	s.inbox = rf.Inbox
	if q := rf.Question; q != nil {
		s.pendingQuestion = &pendingQuestion{prompt: q.Prompt, execute: q.Execute, q: q.Q}
	}
	if interrupted+len(s.queue)+len(s.inbox) > 0 {
		s.message("system", s.activeLeaderID, fmt.Sprintf("Restored after restart: %d task(s) interrupted, %d queued, %d message(s) waiting.", interrupted, len(s.queue), len(s.inbox)))
	}
}

// clipText keeps at most n bytes from the end (or the start) without cutting a rune.
func clipText(text string, n int, keepTail bool) string {
	if len(text) <= n {
		return text
	}
	if !keepTail {
		cut := n
		for cut > 0 && !utf8.RuneStart(text[cut]) {
			cut--
		}
		return text[:cut] + "…"
	}
	cut := len(text) - n
	for cut < len(text) && !utf8.RuneStart(text[cut]) {
		cut++
	}
	return "…" + strings.TrimLeft(text[cut:], "\n")
}
