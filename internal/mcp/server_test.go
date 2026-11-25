package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/hub"
)

func startTestHub(t *testing.T) *httptest.Server {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Project.Root = t.TempDir()
	srv := hub.NewServer(cfg)
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return ts
}

func callRPC(t *testing.T, s *Server, lines ...string) []rpcResponse {
	t.Helper()
	in := strings.NewReader(strings.Join(lines, "\n") + "\n")
	var out bytes.Buffer
	if err := s.Serve(context.Background(), in, &out); err != nil {
		t.Fatalf("Serve failed: %v", err)
	}
	var resps []rpcResponse
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var r rpcResponse
		if err := json.Unmarshal([]byte(line), &r); err != nil {
			t.Fatalf("invalid json-rpc line %q: %v", line, err)
		}
		resps = append(resps, r)
	}
	return resps
}

func TestMCPInitializeListToolsAndManageRules(t *testing.T) {
	ts := startTestHub(t)
	s := NewServer(ts.URL, "test")

	resps := callRPC(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_agents","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"manage_rules","arguments":{"action":"upsert_tool","tool":{"name":"codegraph","command":"codegraph","rule":"Use codegraph first","agents":["agy"]}}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"manage_rules","arguments":{"action":"get"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"list_tasks","arguments":{}}}`,
	)

	if len(resps) != 6 {
		t.Fatalf("expected 6 responses (notification ignored), got %d", len(resps))
	}
	for i, r := range resps {
		if r.Error != nil {
			t.Fatalf("response %d unexpected rpc error: %+v", i+1, r.Error)
		}
	}

	// Verify initialize
	initRaw, _ := json.Marshal(resps[0].Result)
	if !strings.Contains(string(initRaw), `"ohagents"`) {
		t.Fatalf("initialize missing serverInfo: %s", initRaw)
	}

	// Verify tools/list exposes all 8 tools
	toolsRaw, _ := json.Marshal(resps[1].Result)
	for _, name := range []string{"list_agents", "run_task", "run_parallel", "get_task", "list_tasks", "cancel_task", "manage_agent", "manage_rules"} {
		if !strings.Contains(string(toolsRaw), `"`+name+`"`) {
			t.Errorf("tools/list missing %q", name)
		}
	}

	// Verify manage_rules get reflects codegraph assigned to agy
	rulesRaw, _ := json.Marshal(resps[4].Result)
	if !strings.Contains(string(rulesRaw), "codegraph") || !strings.Contains(string(rulesRaw), "Use codegraph first") {
		t.Fatalf("expected codegraph tool rule in response: %s", rulesRaw)
	}
}

func TestMCPUnknownMethodReturnsError(t *testing.T) {
	s := NewServer("http://127.0.0.1:1", "test")
	resps := callRPC(t, s, `{"jsonrpc":"2.0","id":9,"method":"nonexistent/method"}`)
	if len(resps) != 1 || resps[0].Error == nil || resps[0].Error.Code != errCodeMethodNotFound {
		t.Fatalf("expected method not found error, got %+v", resps)
	}
}

func TestMCPRunTaskAndParallel(t *testing.T) {
	var seen atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/delegate":
			seen.Add(1)
			w.WriteHeader(http.StatusAccepted)
			_ = json.NewEncoder(w).Encode(hub.TaskRecord{ID: "task-1", To: "codex", Status: "running"})
		case "/tasks/wait":
			_ = json.NewEncoder(w).Encode(hub.TaskRecord{ID: r.URL.Query().Get("id"), To: "codex", Status: "completed", Output: "done"})
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	s := NewServer(ts.URL, "test")
	resps := callRPC(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"run_task","arguments":{"task":"check build","agent":"codex"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"run_parallel","arguments":{"tasks":[{"task":"a"},{"task":"b"}]}}}`,
	)
	if len(resps) != 2 || seen.Load() != 3 {
		t.Fatalf("expected 2 responses and 3 delegated tasks, got resps=%d seen=%d", len(resps), seen.Load())
	}
	raw, _ := json.Marshal(resps[0].Result)
	if !strings.Contains(string(raw), "completed") || !strings.Contains(string(raw), "done") {
		t.Fatalf("run_task did not wait and return output: %s", raw)
	}
}
