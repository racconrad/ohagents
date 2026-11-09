package hub

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/provider"
)

type deltaStatus struct {
	Tasks       []TaskRecord  `json:"tasks"`
	ChatHistory []ChatMessage `json:"chat_history"`
	TasksDelta  bool          `json:"tasks_delta"`
	ChatDelta   bool          `json:"chat_delta"`
	TasksTotal  int           `json:"tasks_total"`
	ChatTotal   int           `json:"chat_total"`
}

func fetchDelta(t *testing.T, s *Server, q url.Values) deltaStatus {
	t.Helper()
	w := httptest.NewRecorder()
	s.handleStatus(w, httptest.NewRequest(http.MethodGet, "/status?"+q.Encode(), nil))
	var out deltaStatus
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func seededServer(t *testing.T, n int) *Server {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) { return provider.Result{}, nil })
	s.chatHistory = nil
	for i := 0; i < n; i++ {
		s.chatHistory = append(s.chatHistory, ChatMessage{ID: fmt.Sprintf("msg-%d", i), Kind: "chat", Text: "hello"})
		s.tasks = append(s.tasks, TaskRecord{ID: fmt.Sprintf("task-%d", i), Status: "completed", Output: "out"})
	}
	return s
}

func TestStatusWithoutDeltaReturnsEverything(t *testing.T) {
	s := seededServer(t, 50)
	got := fetchDelta(t, s, url.Values{})
	if len(got.ChatHistory) != 50 || len(got.Tasks) != 50 || got.ChatDelta || got.TasksDelta {
		t.Fatalf("legacy call changed: %d chat, %d tasks, delta %v/%v", len(got.ChatHistory), len(got.Tasks), got.ChatDelta, got.TasksDelta)
	}
}

func TestStatusFirstLoadThenOnlyNewItems(t *testing.T) {
	s := seededServer(t, 50)
	first := fetchDelta(t, s, StatusQueryValues(nil, nil))
	if len(first.ChatHistory) != 50 || first.ChatDelta || first.ChatTotal != 50 {
		t.Fatalf("first load must be full: %+v", first.ChatDelta)
	}
	s.mu.Lock()
	s.chatHistory = append(s.chatHistory, ChatMessage{ID: "msg-new", Kind: "chat", Text: "new"})
	s.tasks = append(s.tasks, TaskRecord{ID: "task-new", Status: "running"})
	s.mu.Unlock()
	got := fetchDelta(t, s, StatusQueryValues(first.ChatHistory, first.Tasks))
	if !got.ChatDelta || len(got.ChatHistory) != 1 || got.ChatHistory[0].ID != "msg-new" || got.ChatTotal != 51 {
		t.Fatalf("chat delta: %+v", got.ChatHistory)
	}
	if !got.TasksDelta || len(got.Tasks) != 1 || got.Tasks[0].ID != "task-new" || got.TasksTotal != 51 {
		t.Fatalf("task delta: %+v", got.Tasks)
	}
}

func TestStatusDeltaResendsOnlyChangedTasks(t *testing.T) {
	s := seededServer(t, 50)
	s.tasks[49].Status = "running"
	s.tasks[3].Status = "running"
	first := fetchDelta(t, s, StatusQueryValues(nil, nil))
	idle := fetchDelta(t, s, StatusQueryValues(first.ChatHistory, first.Tasks))
	if len(idle.Tasks) != 0 || len(idle.ChatHistory) != 0 {
		t.Fatalf("unchanged state resent %d tasks, %d messages", len(idle.Tasks), len(idle.ChatHistory))
	}
	s.mu.Lock()
	s.tasks[3].Output, s.tasks[3].Status = "finished", "completed"
	s.chatHistory[49].Kind = "route"
	s.mu.Unlock()
	got := fetchDelta(t, s, StatusQueryValues(first.ChatHistory, first.Tasks))
	if len(got.Tasks) != 1 || got.Tasks[0].ID != "task-3" || got.Tasks[0].Output != "finished" {
		t.Fatalf("old open task update missed: %+v", got.Tasks)
	}
	if len(got.ChatHistory) != 1 || got.ChatHistory[0].Kind != "route" {
		t.Fatalf("edited tail message missed: %+v", got.ChatHistory)
	}
}

func TestStatusDeltaFallsBackToFullAfterReset(t *testing.T) {
	s := seededServer(t, 50)
	first := fetchDelta(t, s, StatusQueryValues(nil, nil))
	s.clearSession()
	s.mu.Lock()
	s.chatHistory = append(s.chatHistory, ChatMessage{ID: "after-clear", Kind: "chat"})
	s.mu.Unlock()
	got := fetchDelta(t, s, StatusQueryValues(first.ChatHistory, first.Tasks))
	if got.ChatDelta || got.ChatHistory[len(got.ChatHistory)-1].ID != "after-clear" || len(got.ChatHistory) != got.ChatTotal {
		t.Fatalf("stale client must get a full reload, got delta=%v %d items", got.ChatDelta, len(got.ChatHistory))
	}
	other := seededServer(t, 10) // a restarted hub holds different ids
	other.chatHistory[9].ID = "restarted"
	if got := fetchDelta(t, other, StatusQueryValues(first.ChatHistory, first.Tasks)); got.ChatDelta {
		t.Fatal("client ahead of the hub must be reset")
	}
}

func TestWorktreeListingIsCached(t *testing.T) {
	s := seededServer(t, 0)
	s.wtCache.entries = []WorktreeInfo{{Path: "cached"}}
	s.wtCache.root, s.wtCache.at = s.projectRoot(), time.Now()
	if got := s.gitWorktrees(); len(got) != 1 || got[0].Path != "cached" {
		t.Fatalf("fresh cache bypassed: %+v", got)
	}
}
