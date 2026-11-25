package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAttachReturnsCommandAndRejectsUnknown(t *testing.T) {
	s := executionServer(t, nil)
	post := func(body string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.handleAgentAttach(w, httptest.NewRequest(http.MethodPost, "/agents/attach", strings.NewReader(body)))
		return w
	}
	w := post(`{"agent_id":"leader","resume":true}`)
	if w.Code != http.StatusOK {
		t.Fatalf("attach failed: %d %s", w.Code, w.Body)
	}
	var resp map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp["command"], "ohagents attach leader") || !strings.Contains(resp["command"], "--continue") || resp["cwd"] == "" {
		t.Fatalf("unexpected attach response: %+v", resp)
	}
	if w := post(`{"agent_id":"nope"}`); w.Code != http.StatusNotFound {
		t.Fatalf("unknown agent returned %d", w.Code)
	}
}
