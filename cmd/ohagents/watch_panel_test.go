package main

import (
	"strings"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/hub"
)

func TestRenderPanelShowsNowAndRecent(t *testing.T) {
	now := time.Now()
	snap := statusSnapshot{
		Agents: []*hub.AgentState{{ID: "w1", App: "claude", Model: "opus", Status: "WORKING", ActiveTask: "fix parser", TaskStartTime: now.Add(-5 * time.Second), PID: 42, ProcessState: "running"}},
		Tasks: []hub.TaskRecord{
			{ID: "t1", To: "w1", Status: "completed", Task: "old job", Duration: "3s"},
			{ID: "t2", To: "other", Status: "completed", Task: "not mine"},
			{ID: "t3", To: "w1", Status: "running", Task: "fix parser", LiveOutput: "a\n\nb\n"},
		},
	}
	out := renderPanel(snap, "w1", 80, now)
	for _, want := range []string{"WORKING", "fix parser", "pid 42", "old job", "Last output"} {
		if !strings.Contains(out, want) {
			t.Errorf("panel missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "not mine") {
		t.Error("panel leaked another agent's task")
	}
	if !strings.Contains(renderPanel(snap, "ghost", 80, now), "not found") {
		t.Error("unknown agent must be reported")
	}
}
