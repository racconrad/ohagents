package provider

import (
	"bytes"
	"os"
	"testing"
)

func actionsFrom(t *testing.T, driver, fixture string) []Action {
	t.Helper()
	drv, _ := GetDriver(driver)
	filter := drv.(ActionFilter)
	data, err := os.ReadFile("testdata/" + fixture)
	if err != nil {
		t.Fatal(err)
	}
	var out []Action
	for _, line := range bytes.Split(data, []byte("\n")) {
		if a, ok := filter.Action(bytes.TrimSpace(line)); ok {
			out = append(out, a)
		}
	}
	return out
}

func TestClaudeActionsFromCapturedRun(t *testing.T) {
	got := actionsFrom(t, "claude", "claude_tools.jsonl")
	if len(got) < 5 || got[0].Kind != ActionThinking || got[1] != (Action{ActionTool, "Read work/a.txt"}) || got[2].Kind != ActionThinking || got[3] != (Action{ActionCommand, "ls -la ."}) {
		t.Fatalf("claude actions: %+v", got)
	}
	if last := got[len(got)-1]; last.Kind != ActionWorking || last.Label == "" {
		t.Fatalf("final text not reported: %+v", last)
	}
}

func TestCodexActionsFromCapturedRun(t *testing.T) {
	got := actionsFrom(t, "codex", "codex_tools.jsonl")
	want := []Action{{ActionThinking, ""}, {ActionTool, "engram.mem_current_project"}, {ActionThinking, ""}, {ActionCommand, "cat a.txt && ls -la ."}, {ActionThinking, ""}}
	if len(got) != 6 {
		t.Fatalf("codex actions: %+v", got)
	}
	for i, w := range want {
		if got[i] != w {
			t.Fatalf("action %d = %+v, want %+v", i, got[i], w)
		}
	}
	if got[5].Kind != ActionWorking {
		t.Fatalf("agent message: %+v", got[5])
	}
}

func TestAgyActionsFromCapturedRun(t *testing.T) {
	got := actionsFrom(t, "agy", "agy_tools.jsonl")
	want := []Action{{ActionThinking, ""}, {ActionTool, "read_file work/a.txt"}, {ActionThinking, ""}, {ActionCommand, "ls -la ."}, {ActionThinking, ""}}
	for i, w := range want {
		if got[i] != w {
			t.Fatalf("action %d = %+v, want %+v (all: %+v)", i, got[i], w, got)
		}
	}
	if got[5].Kind != ActionWorking {
		t.Fatalf("answer: %+v", got[5])
	}
}

func TestActionLabelsAreBounded(t *testing.T) {
	drv, _ := GetDriver("claude")
	long := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{"command":"` + string(bytes.Repeat([]byte("x"), 500)) + `"}}]}}`
	a, ok := drv.(ActionFilter).Action([]byte(long))
	if !ok || a.Kind != ActionCommand || len([]rune(a.Label)) > labelLimit {
		t.Fatalf("unbounded label: %+v", a)
	}
	edit, _ := drv.(ActionFilter).Action([]byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Edit","input":{"file_path":"/a/b/c/main.go"}}]}}`))
	if edit != (Action{ActionEdit, "c/main.go"}) {
		t.Fatalf("edit: %+v", edit)
	}
}

func TestLineWriterReportsActionsThroughProgress(t *testing.T) {
	drv, _ := GetDriver("codex")
	var got []Progress
	reporter := newProgressReporter(func(p Progress) { got = append(got, p) })
	reporter.started(1)
	w := &lineWriter{filter: drv.(StreamFilter), buffer: &bytes.Buffer{}, reporter: reporter}
	_, _ = w.Write([]byte(`{"type":"item.started","item":{"type":"command_execution","command":"ls"}}` + "\n"))
	var action *Progress
	for i := range got {
		if got[i].State == "action" {
			action = &got[i]
		}
	}
	if action == nil || action.Kind != ActionCommand || action.Label != "ls" || action.Text != "" {
		t.Fatalf("progress: %+v", got)
	}
}
