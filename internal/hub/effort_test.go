package hub

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/provider"
)

func configureCall(s *Server, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.handleAgentConfigure(w, httptest.NewRequest(http.MethodPost, "/agents/configure", strings.NewReader(body)))
	return w
}

func TestFixedEffortWinsOverComplexityAndIsRecordedPerTask(t *testing.T) {
	var ranWith string
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		ranWith = req.Agent.EffortOf(req.Model)
		return provider.Result{Output: "ok", UsageKnown: true}, nil
	})
	s.cfg.Agents[0].EffortByComplexity = map[string]string{"low": "low", "medium": "medium", "high": "medium"}
	for i := range s.cfg.Agents[0].Models {
		s.cfg.Agents[0].Models[i].Effort = "medium"
	}
	if w := configureCall(s, `{"agent_id":"leader","effort":"extreme"}`); w.Code != http.StatusBadRequest {
		t.Fatalf("invalid effort accepted: %d", w.Code)
	}
	if w := configureCall(s, `{"agent_id":"leader","effort":"xhigh"}`); w.Code != http.StatusOK {
		t.Fatalf("configure failed: %d %s", w.Code, w.Body)
	}
	rec, err := s.Dispatch(context.Background(), DelegateRequest{From: "leader", To: "leader", Task: "rename a variable", Model: "haiku", planOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	done := waitTask(t, s, rec.ID)
	if ranWith != "xhigh" || done.Effort != "xhigh" {
		t.Fatalf("fixed effort lost: ran with %q, recorded %q", ranWith, done.Effort)
	}
	configureCall(s, `{"agent_id":"leader","effort":"auto"}`)
	rec, _ = s.Dispatch(context.Background(), DelegateRequest{From: "leader", To: "leader", Task: "rename a variable", Model: "haiku", planOnly: true})
	if got := waitTask(t, s, rec.ID).Effort; got != "low" {
		t.Fatalf("auto must map the task complexity again, got %q", got)
	}
	s.mu.RLock()
	var route ChatMessage
	for _, m := range s.chatHistory {
		if m.Kind == "route" {
			route = m
		}
	}
	s.mu.RUnlock()
	if !strings.Contains(route.Text, "effort low") {
		t.Fatalf("routing line missing the effort: %+v", route)
	}
}
