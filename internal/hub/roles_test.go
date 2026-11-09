package hub

import (
	"context"
	"net/http"
	"testing"

	"github.com/racconrad/ohagents/internal/provider"
)

func TestPlanStepRoleSelectsSameProviderAgentByKind(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{Output: "ok", UsageKnown: true}, nil
	})
	for _, body := range []string{
		`{"id":"a-coder","app":"codex","kind":"coder","profile":"fast"}`,
		`{"id":"z-reviewer","app":"codex","kind":"reviewer","instructions":"Be strict."}`,
	} {
		if w := addAgent(s, body); w.Code != http.StatusCreated {
			t.Fatalf("add failed: %d %s", w.Code, w.Body)
		}
	}
	for role, want := range map[string]string{"reviewer": "z-reviewer", "Coder": "a-coder", "unknown": "a-coder"} {
		rec, err := s.Dispatch(context.Background(), DelegateRequest{From: "leader", Task: "check this", internal: true, role: role})
		if err != nil {
			t.Fatalf("%s: %v", role, err)
		}
		if got := waitTask(t, s, rec.ID).To; got != want {
			t.Fatalf("role %q routed to %s, want %s", role, got, want)
		}
	}
}
