package hub

import (
	"context"
	"encoding/json"
	"github.com/racconrad/ohagents/internal/provider"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func addAgent(s *Server, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.handleAgentAdd(w, httptest.NewRequest(http.MethodPost, "/agents/add", strings.NewReader(body)))
	return w
}

func TestAddAgentStoresDefinitionAndSortsByPriority(t *testing.T) {
	s := executionServer(t, nil)
	w := addAgent(s, `{"id":"rev","app":"codex","kind":"reviewer","priority":1,"icon":"R","summary":"reads diffs","tasks":["review","tests"]}`)
	if w.Code != http.StatusCreated {
		t.Fatalf("add failed: %d %s", w.Code, w.Body)
	}
	rec := httptest.NewRecorder()
	s.handleStatus(rec, httptest.NewRequest(http.MethodGet, "/status", nil))
	var status struct {
		Agents      []AgentState `json:"agents"`
		ProjectRoot string       `json:"project_root"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	first := status.Agents[0]
	if first.ID != "rev" || first.Kind != "reviewer" || first.Icon != "R" || len(first.Tasks) != 2 || first.Workspace == "" {
		t.Fatalf("definition lost or unsorted: %+v", first)
	}
	if !filepath.IsAbs(status.ProjectRoot) {
		t.Fatalf("project root must be absolute: %q", status.ProjectRoot)
	}
}

func TestAddAgentRejectsInvalidInput(t *testing.T) {
	s := executionServer(t, nil)
	for _, body := range []string{`{"id":"bad id","app":"codex"}`, `{"id":"x","app":"custom"}`, `{"id":"y","app":"codex","role":"leader"}`, `{"id":"z","app":"codex","priority":-1}`} {
		if w := addAgent(s, body); w.Code != http.StatusBadRequest {
			t.Errorf("%s accepted: %d", body, w.Code)
		}
	}
}

func TestSkillMessageEmbedsSkillAndTargetsMention(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".claude", "skills", "tidy")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: tidy\ndescription: Clean up code\n---\nAlways run gofmt. Goal: $ARGUMENTS\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	prompts := make(chan string, 1)
	s := executionServer(t, func(_ context.Context, r provider.Request) (provider.Result, error) {
		prompts <- r.Agent.ID + "|" + r.Prompt
		return provider.Result{Output: "ok", UsageKnown: true}, nil
	})
	projectSkillDir := filepath.Join(s.cfg.Project.Root, ".skills", "ohagents")
	if err := os.MkdirAll(projectSkillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	projectSkill := "---\nname: ohagents\ndescription: Coordinate ohagents work\n---\nCheck quota before dispatch.\n"
	if err := os.WriteFile(filepath.Join(projectSkillDir, "SKILL.md"), []byte(projectSkill), 0o644); err != nil {
		t.Fatal(err)
	}
	skills := s.discoverSkills()
	if len(skills) != 2 || skills[0].Name != "ohagents" || skills[0].Description != "Coordinate ohagents work" || skills[1].Name != "tidy" || skills[1].Description != "Clean up code" {
		t.Fatalf("skill not discovered: %+v", skills)
	}
	if err := s.startChat("/tidy @codex the parser"); err != nil {
		t.Fatal(err)
	}
	got := <-prompts
	if !strings.HasPrefix(got, "codex|") || !strings.Contains(got, "Always run gofmt. Goal: @codex the parser") {
		t.Fatalf("skill not sent to mentioned agent: %q", got)
	}
}

func TestAddAgentIsWrittenToConfigFile(t *testing.T) {
	s := executionServer(t, nil)
	s.cfg.Source = filepath.Join(t.TempDir(), "agents.yaml")
	if err := os.WriteFile(s.cfg.Source, []byte("agents: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if w := addAgent(s, `{"id":"rev","app":"codex","kind":"reviewer","priority":3}`); w.Code != http.StatusCreated {
		t.Fatalf("add failed: %d %s", w.Code, w.Body)
	}
	data, _ := os.ReadFile(s.cfg.Source)
	if !strings.Contains(string(data), "id: rev") || !strings.Contains(string(data), "kind: reviewer") {
		t.Fatalf("agent not saved:\n%s", data)
	}
}
