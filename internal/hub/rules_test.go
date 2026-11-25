package hub

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
)

func TestHubRulesAPIAndPromptInjection(t *testing.T) {
	cfg := config.DefaultConfig()
	s := NewServer(cfg)

	postRules := func(req RulesRequest) *httptest.ResponseRecorder {
		body, _ := json.Marshal(req)
		w := httptest.NewRecorder()
		s.handleRules(w, httptest.NewRequest(http.MethodPost, "/rules", bytes.NewReader(body)))
		return w
	}

	// 1. Set general rules
	if w := postRules(RulesRequest{Action: "set_general", General: []string{"Always keep changes minimal."}}); w.Code != http.StatusOK {
		t.Fatalf("set_general failed: %d %s", w.Code, w.Body.String())
	}

	// 2. Upsert tool rule (e.g. codegraph assigned to agy, engram assigned to all)
	if w := postRules(RulesRequest{
		Action: "upsert_tool",
		Tool:   &config.ToolRule{Name: "codegraph", Command: "codegraph", Rule: "Query codegraph before grep.", Agents: []string{"agy"}},
	}); w.Code != http.StatusOK {
		t.Fatalf("upsert_tool codegraph failed: %d %s", w.Code, w.Body.String())
	}
	if w := postRules(RulesRequest{
		Action: "upsert_tool",
		Tool:   &config.ToolRule{Name: "engram", Command: "engram", Rule: "Persist discoveries with engram."},
	}); w.Code != http.StatusOK {
		t.Fatalf("upsert_tool engram failed: %d %s", w.Code, w.Body.String())
	}

	// 3. Assign per-agent rules to codex
	rules := []string{"Run go test -race before completing."}
	if w := postRules(RulesRequest{Action: "set_agent", AgentID: "codex", Rules: &rules}); w.Code != http.StatusOK {
		t.Fatalf("set_agent failed: %d %s", w.Code, w.Body.String())
	}

	// 4. Verify taskPrompt injects only matching rules
	agyPrompt := s.taskPrompt(cfg.Agents[2], DelegateRequest{To: "agy", Task: "Inspect router"})
	if !strings.Contains(agyPrompt, "Always keep changes minimal.") || !strings.Contains(agyPrompt, "[codegraph]") || !strings.Contains(agyPrompt, "[engram]") {
		t.Fatalf("agy prompt missing expected rules:\n%s", agyPrompt)
	}
	codexPrompt := s.taskPrompt(cfg.Agents[1], DelegateRequest{To: "codex", Task: "Fix bug"})
	if !strings.Contains(codexPrompt, "Run go test -race") || !strings.Contains(codexPrompt, "[engram]") || strings.Contains(codexPrompt, "[codegraph]") {
		t.Fatalf("codex prompt has wrong rules:\n%s", codexPrompt)
	}

	// 5. Remove tool rule
	if w := postRules(RulesRequest{Action: "remove_tool", ToolName: "codegraph"}); w.Code != http.StatusOK {
		t.Fatalf("remove_tool failed: %d %s", w.Code, w.Body.String())
	}
	w := httptest.NewRecorder()
	s.handleRules(w, httptest.NewRequest(http.MethodGet, "/rules", nil))
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "codegraph") {
		t.Fatalf("expected codegraph removed from GET /rules: %s", w.Body.String())
	}
}
