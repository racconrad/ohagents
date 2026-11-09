package hub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/provider"
)

func sessionCall(s *Server, agent, action string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	body := `{"agent_id":"` + agent + `","action":"` + action + `"}`
	s.handleAgentSession(w, httptest.NewRequest(http.MethodPost, "/agents/session", strings.NewReader(body)))
	return w
}

func TestOpenCLIMarksAgentBusyQueuesWorkAndReleasesIt(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{Output: "done", UsageKnown: true}, nil
	})
	if w := addAgent(s, `{"id":"w","app":"codex","kind":"coder"}`); w.Code != http.StatusCreated {
		t.Fatalf("add failed: %d", w.Code)
	}
	if w := sessionCall(s, "w", "start"); w.Code != http.StatusOK {
		t.Fatalf("start failed: %d %s", w.Code, w.Body)
	}
	rec := httptest.NewRecorder()
	s.handleStatus(rec, httptest.NewRequest(http.MethodGet, "/status", nil))
	var status struct {
		Agents []AgentState `json:"agents"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &status)
	attached := false
	for _, a := range status.Agents {
		attached = attached || (a.ID == "w" && a.Attached)
	}
	if !attached {
		t.Fatal("status does not show the agent as attached")
	}
	if err := s.startChat("@w implement the login retry logic for flaky networks"); err != nil {
		t.Fatalf("busy agents must queue, not fail: %v", err)
	}
	s.mu.RLock()
	queued, tasks := len(s.queue), len(s.tasks)
	s.mu.RUnlock()
	if queued != 1 || tasks != 0 {
		t.Fatalf("task should wait: queue=%d tasks=%d", queued, tasks)
	}
	if w := sessionCall(s, "w", "end"); w.Code != http.StatusOK {
		t.Fatalf("end failed: %d", w.Code)
	}
	s.mu.RLock()
	queued = len(s.queue)
	var id string
	if len(s.tasks) > 0 {
		id = s.tasks[len(s.tasks)-1].ID
	}
	s.mu.RUnlock()
	if queued != 0 || id == "" {
		t.Fatalf("queued task did not start once the folder was free (any worker may take it): queue=%d", queued)
	}
	if rec := waitTask(t, s, id); rec.Status != "completed" {
		t.Fatalf("queued task ended as %q", rec.Status)
	}
}

func TestSessionLeaseExpiresWithoutHeartbeat(t *testing.T) {
	s := executionServer(t, nil)
	sessionCall(s, "leader", "start")
	s.mu.Lock()
	s.attached["leader"] = time.Now().Add(-time.Second)
	active := s.attachedActive("leader")
	s.mu.Unlock()
	if active {
		t.Fatal("a killed terminal must not keep the agent busy forever")
	}
	if w := sessionCall(s, "ghost", "start"); w.Code != http.StatusNotFound {
		t.Fatalf("unknown agent returned %d", w.Code)
	}
}

func TestEditsWaitForAnyAgentInTheSameFolder(t *testing.T) {
	s := executionServer(t, nil)
	addAgent(s, `{"id":"w1","app":"codex","kind":"coder"}`)
	addAgent(s, `{"id":"w2","app":"codex","kind":"coder"}`)
	sessionCall(s, "w1", "start")
	s.mu.RLock()
	w2, _ := s.agent("w2")
	editing, reading := s.busyReason(w2, false), s.busyReason(w2, true)
	s.mu.RUnlock()
	if editing == "" || reading != "" {
		t.Fatalf("edits must wait while a person edits the folder, reads must not: edit=%q read=%q", editing, reading)
	}
}
