package main

import (
	"bytes"
	"fmt"
	"github.com/charmbracelet/x/ansi"
	"io"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/hub"
)

func TestLiveDeltaAlignsSlidingTails(t *testing.T) {
	for _, tc := range []struct {
		name, previous, current, want string
		before, after                 int64
		gap                           bool
	}{
		{name: "append without counters", previous: "abc", current: "abcdef", want: "def"},
		{name: "sliding overlap", previous: "abcd", current: "cdef", want: "ef"},
		{name: "missing overlap", previous: "abc", current: "xyz", want: "xyz", gap: true},
		{name: "repeated bytes still new output", previous: "aaaa", current: "aaaa", before: 4, after: 6, want: "aa"},
		{name: "unchanged", previous: "same", current: "same", before: 4, after: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, gap := liveDelta(tc.previous, tc.current, tc.before, tc.after)
			if got != tc.want || gap != tc.gap {
				t.Fatalf("delta=%q gap=%t", got, gap)
			}
		})
	}
}

func TestWatchKeepsBoundedObservedHistory(t *testing.T) {
	state := watchState{agentID: "codex"}
	snapshot := statusSnapshot{Agents: []*hub.AgentState{{ID: "codex"}}}
	for i := 0; i < watchTaskLimit+10; i++ {
		snapshot.Tasks = append(snapshot.Tasks, hub.TaskRecord{ID: fmt.Sprintf("task-%d", i), To: "codex", Status: "running", LiveOutput: strings.Repeat("x", watchTailLimit+50)})
	}
	if err := state.render(io.Discard, snapshot); err != nil {
		t.Fatal(err)
	}
	if len(state.tasks) != watchTaskLimit {
		t.Fatalf("retained %d tasks", len(state.tasks))
	}
	for _, task := range state.tasks {
		if len(task.tail) > watchTailLimit {
			t.Fatalf("retained %d tail bytes", len(task.tail))
		}
	}
	snapshot.Tasks = snapshot.Tasks[len(snapshot.Tasks)-1:]
	if err := state.render(io.Discard, snapshot); err != nil {
		t.Fatal(err)
	}
	if len(state.tasks) != 1 {
		t.Fatalf("stale tasks retained: %d", len(state.tasks))
	}
}

func TestWatchShowsSkillsAndMCPUsedByATask(t *testing.T) {
	var out bytes.Buffer
	task := hub.TaskRecord{ID: "task-1", To: "claude", Status: "completed", Skills: []string{"obsidian-manage"}, MCP: []string{"engram×2"}, Mode: "full"}
	renderObservedTask(&out, task, observedTask{}, false)
	if !strings.Contains(out.String(), "Used: skills obsidian-manage | mcp engram×2 | full mode") {
		t.Fatalf("activity missing:\n%s", out.String())
	}
}

func TestStyleLineUsesEachCLIsOwnWording(t *testing.T) {
	plain := func(s string) string { return ansi.Strip(s) }
	for _, tc := range []struct{ app, in, want string }{
		{"claude", "skill caveman", "● Skill(caveman)"},
		{"claude", "mcp engram.mem_save", "● engram.mem_save (MCP)"},
		{"claude", "loaded: 114 skills, 6 MCP servers", "✻ loaded: 114 skills, 6 MCP servers"},
		{"codex", "$ ls internal", "• Ran ls internal"},
		{"codex", "mcp engram.mem_save", "• Called engram.mem_save"},
		{"agy", "tool run_command ls internal", "✦ run_command ls internal"},
		{"custom", "$ ls", "$ ls"},
		{"claude", "plain assistant text", "plain assistant text"},
	} {
		if got := plain(styleLine(tc.app, tc.in)); got != tc.want {
			t.Errorf("%s %q: got %q want %q", tc.app, tc.in, got, tc.want)
		}
	}
	var out bytes.Buffer
	w := &styleWriter{w: &out, app: "codex"}
	_, _ = w.Write([]byte("$ ls\npart"))
	w.Flush()
	if plain(out.String()) != "• Ran ls\npart" {
		t.Fatalf("writer output: %q", out.String())
	}
}

func TestRichPanelDrawsProviderBarAndBoxedTask(t *testing.T) {
	var out bytes.Buffer
	w := &styleWriter{w: &out, app: "codex", rich: true, width: 40}
	state := watchState{agentID: "c"}
	snap := statusSnapshot{Agents: []*hub.AgentState{{ID: "c", Name: "Forge", App: "codex", Status: "IDLE", Model: "gpt-6.1-sol"}},
		Tasks: []hub.TaskRecord{{ID: "task-1", To: "c", Status: "running", Model: "gpt-6.1-sol", Task: "fix it"}}}
	if err := state.render(w, snap); err != nil {
		t.Fatal(err)
	}
	snap.Tasks[0].Status, snap.Tasks[0].Output = "completed", "all good"
	if err := state.render(w, snap); err != nil {
		t.Fatal(err)
	}
	text := ansi.Strip(out.String())
	for _, want := range []string{"▌ CODEX · Forge (c)", "press o to open the original CLI", "╭─ task-1 · running", "│ fix it", "↳ task-1 completed", "╰─ Result", "  all good"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in:\n%s", want, text)
		}
	}
	if strings.Count(text, "╭─ task-1") != 1 {
		t.Fatalf("task box repeated on completion:\n%s", text)
	}
}
