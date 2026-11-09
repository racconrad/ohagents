package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"github.com/racconrad/ohagents/internal/hub"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestWatchOnlyPrintsChangedAgentTasks(t *testing.T) {
	var out bytes.Buffer
	state := watchState{agentID: "codex"}
	snapshot := statusSnapshot{Agents: []*hub.AgentState{{ID: "codex", Status: "IDLE", Connection: "cli_ready"}}, Tasks: []hub.TaskRecord{{ID: "task-1", To: "codex", Status: "running"}, {ID: "other", To: "leader", Status: "completed", Output: "do not show"}}}
	if err := state.render(&out, snapshot); err != nil {
		t.Fatal(err)
	}
	first := out.String()
	if !strings.Contains(first, "running") || strings.Contains(first, "do not show") {
		t.Fatal(first)
	}
	if err := state.render(&out, snapshot); err != nil {
		t.Fatal(err)
	}
	if out.String() != first {
		t.Fatal("unchanged task printed twice")
	}
	snapshot.Tasks[0].Status = "completed"
	snapshot.Tasks[0].Output = "done\x1b]52;c;malicious\a"
	if err := state.render(&out, snapshot); err != nil {
		t.Fatal(err)
	}
	if strings.ContainsAny(out.String(), "\x1b\a") || !strings.Contains(out.String(), "completed") {
		t.Fatal(out.String())
	}
}

func TestWatchReconnectsWithoutRepeatingUnchangedTasks(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	client := &http.Client{Transport: transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 1 {
			return nil, errors.New("offline")
		}
		if calls == 4 {
			cancel()
			return nil, context.Canceled
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"agents":[{"id":"codex","status":"IDLE","connection":"cli_ready"}],"tasks":[{"id":"once","to":"codex","status":"completed","output":"unique-result"}]}`))}, nil
	})}
	var out bytes.Buffer
	watchAgent(ctx, &out, client, "http://127.0.0.1:9099", "codex", time.Millisecond)
	text := out.String()
	if !strings.Contains(text, "Disconnected:") || !strings.Contains(text, "Hub connected.") || strings.Count(text, "unique-result") != 1 {
		t.Fatal(text)
	}
}

func TestWatchStreamingPrintsOnlyDeltaAndTransitions(t *testing.T) {
	var out bytes.Buffer
	state := watchState{agentID: "codex"}
	snapshot := statusSnapshot{Agents: []*hub.AgentState{{ID: "codex", Status: "WORKING", Connection: "cli_ready"}}, Tasks: []hub.TaskRecord{{ID: "stream", To: "codex", Task: "unique instruction", Status: "running", PID: 123, ProcessState: "running", LiveOutput: "hello ", OutputBytes: 6}}}
	if err := state.render(&out, snapshot); err != nil {
		t.Fatal(err)
	}
	first := out.String()
	if !strings.Contains(first, "hello ") || !strings.Contains(first, "PID: 123") {
		t.Fatal(first)
	}
	out.Reset()
	snapshot.Tasks[0].LiveOutput = "hello world\n"
	snapshot.Tasks[0].OutputBytes = 12
	if err := state.render(&out, snapshot); err != nil {
		t.Fatal(err)
	}
	if out.String() != "world\n" {
		t.Fatalf("expected stream delta, got %q", out.String())
	}
	out.Reset()
	if err := state.render(&out, snapshot); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("unchanged polling produced %q", out.String())
	}
	snapshot.Tasks[0].Status = "canceled"
	snapshot.Tasks[0].ProcessState = "exited"
	if err := state.render(&out, snapshot); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "canceled") || !strings.Contains(out.String(), "exited") {
		t.Fatal(out.String())
	}
}

func TestWatchStreamingTailGapAndControlFiltering(t *testing.T) {
	var out bytes.Buffer
	state := watchState{agentID: "codex"}
	snapshot := statusSnapshot{Agents: []*hub.AgentState{{ID: "codex"}}, Tasks: []hub.TaskRecord{{ID: "stream", To: "codex", Status: "running", LiveOutput: "abc", OutputBytes: 3}}}
	if err := state.render(&out, snapshot); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	snapshot.Tasks[0].LiveOutput = "new\x1b[31m\a tail"
	snapshot.Tasks[0].OutputBytes = 50000
	if err := state.render(&out, snapshot); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "output tail") || strings.ContainsAny(out.String(), "\x1b\a") {
		t.Fatal(out.String())
	}
}
