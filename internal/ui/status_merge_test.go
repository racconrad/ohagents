package ui

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/hub"
)

func msgs(ids ...string) []hub.ChatMessage {
	var out []hub.ChatMessage
	for _, id := range ids {
		out = append(out, hub.ChatMessage{ID: id, Kind: "chat", Text: id})
	}
	return out
}

func TestStatusFirstLoadThenDelta(t *testing.T) {
	m := NewDashboardModel("")
	q := m.pollQuery()
	if q.Get("chat_len") != "" || q.Get("delta") != "1" {
		t.Fatalf("first poll must ask for everything: %v", q)
	}
	m.mergeStatusLists(statusResponseMsg{ChatHistory: msgs("a", "b"), ChatTotal: 2, Tasks: []hub.TaskRecord{{ID: "t1", Status: "running"}}, TasksTotal: 1})
	q = m.pollQuery()
	if q.Get("chat_len") != "2" || q.Get("chat_tail") != "b" || q.Get("tasks_tail") != "t1" || len(q["task_known"]) != 1 {
		t.Fatalf("second poll must describe held data: %v", q)
	}
	finished := hub.TaskRecord{ID: "t1", Status: "completed", Output: "done"}
	m.mergeStatusLists(statusResponseMsg{ChatHistory: msgs("c"), ChatDelta: true, ChatTotal: 3, Tasks: []hub.TaskRecord{finished, {ID: "t2"}}, TasksDelta: true, TasksTotal: 2})
	if len(m.chatHistory) != 3 || m.chatHistory[2].ID != "c" || m.needFull {
		t.Fatalf("chat merge: %+v", m.chatHistory)
	}
	if len(m.tasks) != 2 || m.tasks[0].Output != "done" || m.tasks[1].ID != "t2" {
		t.Fatalf("task merge replaces by id and appends: %+v", m.tasks)
	}
}

func TestStatusResetReplacesLists(t *testing.T) {
	m := NewDashboardModel("")
	m.mergeStatusLists(statusResponseMsg{ChatHistory: msgs("a", "b", "c"), ChatTotal: 3})
	ver := m.dataVer
	m.mergeStatusLists(statusResponseMsg{ChatHistory: msgs("x"), ChatTotal: 1}) // hub answered with a full list after a clear or restart
	if len(m.chatHistory) != 1 || m.chatHistory[0].ID != "x" || m.dataVer == ver {
		t.Fatalf("full response must replace the lists: %+v", m.chatHistory)
	}
}

func TestStatusCountMismatchForcesFullReload(t *testing.T) {
	m := NewDashboardModel("")
	m.mergeStatusLists(statusResponseMsg{ChatHistory: msgs("a", "b"), ChatTotal: 2})
	m.mergeStatusLists(statusResponseMsg{ChatHistory: msgs("c"), ChatDelta: true, ChatTotal: 9})
	if !m.needFull || m.pollQuery().Get("chat_len") != "" {
		t.Fatal("inconsistent delta must trigger a full reload")
	}
	m.mergeStatusLists(statusResponseMsg{ChatHistory: msgs("a", "b", "c"), ChatTotal: 3})
	if m.needFull {
		t.Fatal("full reload should clear the flag")
	}
}

func TestIdleDeltaKeepsViewVersion(t *testing.T) {
	m := NewDashboardModel("")
	m.mergeStatusLists(statusResponseMsg{ChatHistory: msgs("a"), ChatTotal: 1})
	ver := m.dataVer
	m.mergeStatusLists(statusResponseMsg{ChatDelta: true, ChatTotal: 1, TasksDelta: true})
	if m.dataVer != ver {
		t.Fatal("empty delta invalidated the render cache")
	}
}

func TestOversizedResponseIsReportedNotOffline(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Repeat("x", maxResponseBytes+1)))
	}))
	defer srv.Close()
	msg := fetchStatus(srv.URL)()
	se, ok := msg.(statusError)
	if !ok || !errors.Is(se.error, errResponseTooLarge) {
		t.Fatalf("got %#v", msg)
	}
	m := NewDashboardModel("")
	m.connected = true
	next, _ := m.Update(se)
	got := next.(DashboardModel)
	if !got.connected || got.connectionErr != nil || !errors.Is(got.err, errResponseTooLarge) {
		t.Fatalf("oversize must be a visible error, not an offline hub: connected=%v err=%v", got.connected, got.err)
	}
}

func TestPollQueryReachesHubWithDelta(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		_, _ = w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	m := NewDashboardModel(srv.URL)
	m.mergeStatusLists(statusResponseMsg{ChatHistory: msgs("a"), ChatTotal: 1})
	m.pollStatus()()
	if got.Get("chat_tail") != "a" {
		t.Fatalf("hub saw %v", got)
	}
}
