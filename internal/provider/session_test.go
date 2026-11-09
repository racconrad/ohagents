package provider

import (
	"bytes"
	"os"
	"slices"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
)

// The fixtures are trimmed output captured from claude 2.1.321, codex-cli 0.166.0 and agy 1.5.3.
func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestDecodeReadsProviderSessionID(t *testing.T) {
	cases := []struct {
		app, file, id string
	}{
		{"claude", "claude_stream.jsonl", "1fd8fb45-cf65-45b1-ad08-ce76c279156d"},
		{"codex", "codex_stream.jsonl", "01a1c265-5136-71a3-9be1-5f6cbb02a4e0"},
		{"agy", "agy_stream.jsonl", "cf3ec0ad-c546-4ac7-98a3-9d07541f6095"},
	}
	for _, c := range cases {
		drv, _ := GetDriver(c.app)
		result, err := drv.Decode(fixture(t, c.file))
		if err != nil || result.SessionID != c.id || result.Output == "" {
			t.Fatalf("%s: session %q (want %q), output %q, err %v", c.app, result.SessionID, c.id, result.Output, err)
		}
	}
}

func TestCodexFilterKeepsThreadStarted(t *testing.T) {
	drv, _ := GetDriver("codex")
	var kept bytes.Buffer
	w := &lineWriter{filter: drv.(StreamFilter), buffer: &kept}
	_, _ = w.Write(fixture(t, "codex_stream.jsonl"))
	result, err := decodeCodex(kept.Bytes())
	if err != nil || result.SessionID == "" {
		t.Fatalf("filtered stream lost the thread id: %+v %v", result, err)
	}
}

func TestResumeAddsSessionFlagBeforePrompt(t *testing.T) {
	agent := config.AgentConfig{ID: "a"}
	cases := []struct {
		app  string
		want []string
	}{
		{"claude", []string{"--resume", "sid", "--", "do it"}},
		{"codex", []string{"resume", "sid", "--", "do it"}},
		{"agy", []string{"--conversation", "sid"}},
	}
	for _, c := range cases {
		drv, _ := GetDriver(c.app)
		_, plain, err := drv.Invocation(agent, "do it", "", false)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(plain, "sid") {
			t.Fatalf("%s: session leaked into a fresh run: %v", c.app, plain)
		}
		args := drv.(Resumer).Resume(plain, "sid")
		if !containsRun(args, c.want) {
			t.Fatalf("%s: missing %v in %v", c.app, c.want, args)
		}
	}
	if _, ok := any(customDriver{}).(Resumer); ok {
		t.Fatal("custom driver cannot resume")
	}
}
