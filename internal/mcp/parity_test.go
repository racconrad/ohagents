package mcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/racconrad/ohagents/internal/hub"
)

func callTool(t *testing.T, s *Server, name, args string) (string, bool) {
	t.Helper()
	res := s.callTool(context.Background(), callToolParams{Name: name, Arguments: json.RawMessage(args)})
	return res.Content[0].Text, res.IsError
}

func TestToolsListHasParityToolsAndParams(t *testing.T) {
	raw, _ := json.Marshal(toolDefinitions())
	for _, want := range []string{"wait_tasks", "peek_task", "cleanup_tasks", "list_models", "doctor", `"task_file"`, `"session_id"`, `"effort"`, `"isolation"`, `"verbose"`, `"max_output_chars"`, `"window_seconds"`, `"task_ids"`} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("tools/list missing %s", want)
		}
	}
}

func TestTruncateCountsDroppedChars(t *testing.T) {
	if out, n := truncate("short", 10); out != "short" || n != 0 {
		t.Fatalf("short text changed: %q %d", out, n)
	}
	out, n := truncate(strings.Repeat("é", 30), 10)
	if n != 20 || !strings.Contains(out, "[... 20 chars dropped ...]") || !strings.HasPrefix(out, "ééééé\n") || !strings.HasSuffix(out, "\néééé"+"é") {
		t.Fatalf("got %q dropped %d", out, n)
	}
}

func TestCompactAndVerboseViews(t *testing.T) {
	rec := hub.TaskRecord{ID: "t", To: "codex", Status: "completed", Output: strings.Repeat("x", 9000), Stdout: "raw", SessionID: "s1", FilesChanged: []string{"a.go"}}
	compact, _ := json.Marshal(outputOpts{}.view(rec))
	if strings.Contains(string(compact), "raw") || !strings.Contains(string(compact), `"output_chars_dropped":1000`) || !strings.Contains(string(compact), `"session_id":"s1"`) {
		t.Fatalf("compact view: %s", compact)
	}
	verbose, _ := json.Marshal(outputOpts{Verbose: true, MaxOutputChars: 100}.view(rec))
	if !strings.Contains(string(verbose), `"stdout":"raw"`) || !strings.Contains(string(verbose), `"output_chars_dropped":8900`) {
		t.Fatalf("verbose view: %s", verbose)
	}
}

func TestTaskTextValidation(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "p.md"), []byte("do it"), 0o644); err != nil {
		t.Fatal(err)
	}
	big := filepath.Join(dir, "big.md")
	if err := os.WriteFile(big, make([]byte, maxTaskFile+1), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := (runTaskArgs{TaskFile: "p.md", Cwd: dir}).taskText(); err != nil || got != "do it" {
		t.Fatalf("relative task_file: %q %v", got, err)
	}
	for want, args := range map[string]runTaskArgs{
		"not both":     {Task: "x", TaskFile: "p.md", Cwd: dir},
		"is required":  {},
		"regular file": {TaskFile: dir},
		"1 MiB":        {TaskFile: big},
		"no such file": {TaskFile: filepath.Join(dir, "missing")},
		"one of auto":  {Task: "x", Effort: "xhigh"},
		"needs agent":  {Task: "x", SessionID: "abc"},
	} {
		if _, err := NewServer("http://127.0.0.1:1", "t").dispatchAndOptionallyWait(context.Background(), args); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("want error containing %q, got %v", want, err)
		}
	}
}

func TestRunParallelNoWaitReturnsIDsAndForwardsOptions(t *testing.T) {
	var mu sync.Mutex
	var payloads []map[string]any
	n := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/delegate" {
			t.Errorf("unexpected call %s: wait=false must not wait", r.URL.Path)
			return
		}
		var p map[string]any
		_ = json.NewDecoder(r.Body).Decode(&p)
		mu.Lock()
		payloads = append(payloads, p)
		n++
		id := "task-" + strings.Repeat("x", n)
		mu.Unlock()
		w.WriteHeader(http.StatusAccepted)
		_ = json.NewEncoder(w).Encode(hub.TaskRecord{ID: id, Status: "queued"})
	}))
	defer ts.Close()
	text, isErr := callTool(t, NewServer(ts.URL, "t"), "run_parallel", `{"wait":false,"tasks":[{"task":"a","effort":"high","agent":"codex","session_id":"s1"},{"task":"b","isolation":"worktree"}]}`)
	var out struct {
		TaskIDs []string `json:"task_ids"`
	}
	if err := json.Unmarshal([]byte(text), &out); isErr || err != nil || len(out.TaskIDs) != 2 {
		t.Fatalf("want 2 task ids, got %s", text)
	}
	joined, _ := json.Marshal(payloads)
	for _, want := range []string{`"effort":"high"`, `"session_id":"s1"`, `"isolation":"worktree"`, `"queue":true`} {
		if !strings.Contains(string(joined), want) {
			t.Errorf("payload missing %s: %s", want, joined)
		}
	}
}

func TestWaitTasksReportsPending(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		status := map[string]string{"done": "completed", "slow": "running"}[id]
		if status == "" {
			http.Error(w, "unknown task", http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(hub.TaskRecord{ID: id, Status: status})
	}))
	defer ts.Close()
	text, _ := callTool(t, NewServer(ts.URL, "t"), "wait_tasks", `{"task_ids":["done","slow","gone"],"timeout_seconds":1}`)
	var out struct {
		Pending  []string `json:"pending"`
		TimedOut bool     `json:"timed_out"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil || strings.Join(out.Pending, ",") != "slow" || !out.TimedOut || !strings.Contains(text, "unknown task") {
		t.Fatalf("unexpected wait_tasks result: %s", text)
	}
	if _, isErr := callTool(t, NewServer(ts.URL, "t"), "wait_tasks", `{"task_ids":[]}`); !isErr {
		t.Fatal("empty task_ids must fail")
	}
}

func TestPeekClampsWindowAndHooksReportMissing(t *testing.T) {
	var window string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		window = r.URL.Query().Get("window")
		_ = json.NewEncoder(w).Encode(hub.TaskPeek{TaskID: "t", Status: "running"})
	}))
	defer ts.Close()
	s := NewServer(ts.URL, "t")
	if _, isErr := callTool(t, s, "peek_task", `{"task_id":"t","window_seconds":600}`); isErr || window != "60" {
		t.Fatalf("window not clamped to 60: %q", window)
	}
	if text, isErr := callTool(t, s, "doctor", `{}`); !isErr || !strings.Contains(text, "not available") {
		t.Fatalf("nil hook must report unavailable: %s", text)
	}
	s.Models = func(context.Context) (any, error) { return map[string]int{"providers": 1}, nil }
	if text, isErr := callTool(t, s, "list_models", `{}`); isErr || !strings.Contains(text, "providers") {
		t.Fatalf("hook result: %s", text)
	}
}
