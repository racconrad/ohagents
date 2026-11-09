package provider

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
)

func TestProfileAndInstructionsMapToEachCLI(t *testing.T) {
	agent := config.AgentConfig{ID: "r", Profile: "reviewer", Instructions: "Be strict."}
	cases := []struct {
		app  string
		want []string
	}{
		{"claude", []string{"--agent", "reviewer", "--append-system-prompt", "Be strict."}},
		{"codex", []string{"--profile", "reviewer"}},
		{"agy", []string{"--agent", "reviewer"}},
	}
	for _, c := range cases {
		drv, _ := GetDriver(c.app)
		_, args, err := drv.Invocation(agent, "do it", "", false)
		if err != nil || !containsRun(args, c.want) {
			t.Fatalf("%s: missing %v in %v (err=%v)", c.app, c.want, args, err)
		}
	}
	for _, app := range []string{"codex", "agy"} {
		drv, _ := GetDriver(app)
		_, args, _ := drv.Invocation(agent, "do it", "", false)
		if !strings.Contains(strings.Join(args, " "), "Role instructions:\nBe strict.") {
			t.Fatalf("%s: instructions not prefixed to the prompt: %v", app, args)
		}
	}
}

func TestPlannerIgnoresProfileAndBadProfileFails(t *testing.T) {
	drv, _ := GetDriver("claude")
	_, args, err := drv.Invocation(config.AgentConfig{Profile: "reviewer"}, "plan", "", true)
	if err != nil || slices.Contains(args, "--agent") {
		t.Fatalf("planner must not load a profile: %v %v", args, err)
	}
	if _, _, err := drv.Invocation(config.AgentConfig{Profile: "--dangerously-skip-permissions"}, "x", "", false); err == nil {
		t.Fatal("flag-like profile accepted")
	}
}

func containsRun(args, run []string) bool {
	for i := 0; i+len(run) <= len(args); i++ {
		if slices.Equal(args[i:i+len(run)], run) {
			return true
		}
	}
	return false
}

func TestAttachInvocationPerCLI(t *testing.T) {
	agent := config.AgentConfig{ID: "r", Profile: "reviewer", Instructions: "Be strict."}
	cases := map[string][]string{
		"claude": {"--continue", "--model", "opus", "--agent", "reviewer", "--append-system-prompt", "Be strict."},
		"codex":  {"resume", "--last", "--model", "opus", "--profile", "reviewer"},
		"agy":    {"--continue", "--model", "opus", "--agent", "reviewer"},
	}
	for app, want := range cases {
		agent.App = app
		_, args, err := AttachInvocation(agent, "opus", true)
		if err != nil || !slices.Equal(args, want) {
			t.Fatalf("%s: got %v (err=%v), want %v", app, args, err, want)
		}
	}
	if _, _, err := AttachInvocation(config.AgentConfig{App: "custom"}, "", false); err == nil {
		t.Fatal("custom provider must report no interactive mode")
	}
}

func TestEffortComesFromTheChosenModel(t *testing.T) {
	models := []config.ModelConfig{{ID: "deep", Tier: "high", Effort: "high"}, {ID: "plain", Tier: "low"}}
	cases := []struct {
		app, model string
		want       []string
	}{
		{"claude", "deep", []string{"--effort", "high"}},
		{"agy", "deep", nil},
		{"codex", "deep", []string{"-c", `model_reasoning_effort="high"`}},
		{"claude", "plain", nil},
	}
	for _, c := range cases {
		drv, _ := GetDriver(c.app)
		_, args, err := drv.Invocation(config.AgentConfig{ID: "x", Models: models}, "go", c.model, false)
		if err != nil {
			t.Fatal(err)
		}
		if c.want == nil && (slices.Contains(args, "--effort") || slices.Contains(args, "-c")) {
			t.Fatalf("%s/%s must not set effort: %v", c.app, c.model, args)
		}
		if c.want != nil && !containsRun(args, c.want) {
			t.Fatalf("%s: missing %v in %v", c.app, c.want, args)
		}
	}
	if config.ValidEffort("--dangerously-skip-permissions") || !config.ValidEffort("xhigh") {
		t.Fatal("effort validation is wrong")
	}
}

func TestClaudeRunsLeanUnlessFullOrProfile(t *testing.T) {
	drv, _ := GetDriver("claude")
	cases := []struct {
		agent config.AgentConfig
		lean  bool
	}{
		{config.AgentConfig{}, true},
		{config.AgentConfig{Capabilities: "full"}, false},
		{config.AgentConfig{Profile: "reviewer"}, false},
		{config.AgentConfig{Profile: "reviewer", Capabilities: "lean"}, true},
	}
	for _, c := range cases {
		_, args, err := drv.Invocation(c.agent, "go", "", false)
		if err != nil || slices.Contains(args, "--disable-slash-commands") != c.lean || slices.Contains(args, "--strict-mcp-config") != c.lean {
			t.Fatalf("%+v: lean=%v but args=%v (err=%v)", c.agent, c.lean, args, err)
		}
		if !containsRun(args, []string{"--output-format", "stream-json", "--verbose"}) {
			t.Fatalf("stream-json missing: %v", args)
		}
	}
}

func TestLineWriterDropsToolResultsAndFlushesLastLine(t *testing.T) {
	drv, _ := GetDriver("claude")
	var kept bytes.Buffer
	w := &lineWriter{filter: drv.(StreamFilter), buffer: &kept}
	_, _ = w.Write([]byte(`{"type":"user","message":{"content":"HUGE TOOL OUTPUT"}}` + "\n" + `{"type":"result","result":"ok"}`))
	w.Flush()
	if strings.Contains(kept.String(), "HUGE") || !strings.Contains(kept.String(), `"type":"result"`) {
		t.Fatalf("filter kept the wrong events: %q", kept.String())
	}
}
