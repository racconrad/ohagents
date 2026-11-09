package hub

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestAttachOpensTabWithAgentWorkspaceAndRejectsUnknown(t *testing.T) {
	s := executionServer(t, nil)
	var title, cwd string
	var argv []string
	s.launch = func(_ context.Context, t, c string, a []string) error { title, cwd, argv = t, c, a; return nil }
	post := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.handleAgentAttach(w, httptest.NewRequest(http.MethodPost, "/agents/attach", strings.NewReader(body)))
		return w
	}
	if w := post(`{"agent_id":"leader","resume":true}`); w.Code != http.StatusOK {
		t.Fatalf("attach failed: %d %s", w.Code, w.Body)
	}
	if title != "attach: leader" || cwd == "" || !slices.Contains(argv, "attach") || !slices.Contains(argv, "--continue") {
		t.Fatalf("unexpected launch: %q %q %v", title, cwd, argv)
	}
	if w := post(`{"agent_id":"nope"}`); w.Code != http.StatusNotFound {
		t.Fatalf("unknown agent returned %d", w.Code)
	}
}
