package hub

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
)

func TestMissingPanesDoNotInterruptHub(t *testing.T) {
	for _, tt := range []struct{ name, socket string }{
		{"standalone", ""},
		{"missing socket", filepath.Join(t.TempDir(), "missing.sock")},
	} {
		t.Run(tt.name, func(t *testing.T) { testHubWithoutPanes(t, tt.socket) })
	}
}

func testHubWithoutPanes(t *testing.T, socket string) {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Project.Root = t.TempDir()
	cfg.Kitty.Socket = socket
	s := NewServer(cfg)
	t.Cleanup(func() { s.Shutdown(context.Background()) })
	s.check = func(config.AgentConfig) error { return nil }
	s.runner = testRunner{func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{Output: "still running", UsageKnown: true}, nil
	}}
	for _, tt := range []struct{ path, command string }{
		{"/agents/focus", "kagents watch"},
		{"/agents/attach", "kagents attach"},
	} {
		t.Run(tt.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			s.handler().ServeHTTP(w, httptest.NewRequest(http.MethodPost, tt.path, strings.NewReader(`{"agent_id":"codex"}`)))
			if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), tt.command) {
				t.Fatalf("missing fallback: %d %s", w.Code, w.Body)
			}
		})
	}
	w := httptest.NewRecorder()
	s.handleStatus(w, httptest.NewRequest(http.MethodGet, "/status", nil))
	var status struct {
		KittyConnected bool   `json:"kitty_connected"`
		TerminalMode   string `json:"terminal_mode"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || status.KittyConnected || status.TerminalMode != "standalone" {
		t.Fatalf("status: %d %s", w.Code, w.Body)
	}
	task, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "inspect task"})
	if err != nil {
		t.Fatal(err)
	}
	if got := waitTask(t, s, task.ID); got.Status != "completed" || got.Output != "still running" {
		t.Fatalf("task interrupted: %+v", got)
	}
}
