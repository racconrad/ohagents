package provider

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/config"
)

func executable(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "provider")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunDoesNotInterpretPromptAsShell(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "injected")
	prompt := "hello $(touch " + marker + ") `false` ' \" ; &\n--model surprise"
	command := executable(t, "printf '%s' \"$1\"")
	got, err := (Runner{}).Run(context.Background(), Request{Agent: config.AgentConfig{App: "custom", Command: command, Args: []string{"{prompt}"}}, Prompt: prompt})
	if err != nil || got.Output != prompt {
		t.Fatalf("output=%q err=%v", got.Output, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("prompt executed: %v", err)
	}
	if got.UsageKnown {
		t.Fatal("custom output must not invent usage")
	}
}

func TestClaudeResultExcludesCacheReads(t *testing.T) {
	command := executable(t, `printf '%s' '{"type":"result","subtype":"success","result":"done","is_error":false,"usage":{"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":20,"cache_creation_input_tokens":3}}'`)
	got, err := (Runner{}).Run(context.Background(), Request{Agent: config.AgentConfig{App: "claude", Command: command}, Prompt: "task", Model: "sonnet"})
	if err != nil || got.Output != "done" || got.InputTokens != 13 || got.OutputTokens != 5 || !got.UsageKnown {
		t.Fatalf("result=%+v err=%v", got, err)
	}
}

func TestCodexRequiresCompletedTurn(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		wantErr    bool
	}{
		{"complete", `{"type":"item.completed","item":{"type":"agent_message","text":"finished"}}
{"type":"turn.completed","usage":{"input_tokens":15,"output_tokens":8}}`, false},
		{"incomplete", `{"type":"item.completed","item":{"type":"agent_message","text":"finished"}}`, true},
		{"failed", `{"type":"turn.failed","error":{"message":"rate limited"}}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			command := executable(t, "cat <<'END'\n"+tc.body+"\nEND\n")
			got, err := (Runner{}).Run(context.Background(), Request{Agent: config.AgentConfig{App: "codex", Command: command}, Prompt: "task"})
			if (err != nil) != tc.wantErr {
				t.Fatalf("result=%+v err=%v", got, err)
			}
			if !tc.wantErr && (got.Output != "finished" || got.InputTokens != 15 || got.OutputTokens != 8 || !got.UsageKnown) {
				t.Fatalf("result=%+v", got)
			}
		})
	}
}

func TestRunRetainsUsageOnClaudeFailure(t *testing.T) {
	command := executable(t, `printf '%s' '{"type":"result","is_error":true,"result":"budget exceeded","usage":{"input_tokens":10,"output_tokens":2}}'; exit 1`)
	got, err := (Runner{}).Run(context.Background(), Request{Agent: config.AgentConfig{App: "claude", Command: command}, Prompt: "task"})
	if err == nil || !got.UsageKnown || got.InputTokens != 10 {
		t.Fatalf("result=%+v err=%v", got, err)
	}
}

func TestCustomRequiresPromptArgument(t *testing.T) {
	command := executable(t, "exit 0")
	if err := Check(config.AgentConfig{App: "custom", Command: command}); err == nil {
		t.Fatal("expected unsafe unconfigured adapter rejection")
	}
}

func TestRunUsesWorktreeAndEnvironment(t *testing.T) {
	root := t.TempDir()
	worktree := filepath.Join(root, "worktree")
	if err := os.Mkdir(worktree, 0700); err != nil {
		t.Fatal(err)
	}
	command := executable(t, "printf '%s:%s' \"$PWD\" \"$PROVIDER_TEST\"")
	got, err := (Runner{}).Run(context.Background(), Request{Root: root, Prompt: "task", Agent: config.AgentConfig{App: "custom", Command: command, Args: []string{"{prompt}"}, Worktree: "worktree", Env: map[string]string{"PROVIDER_TEST": "present"}}})
	if err != nil || got.Output != worktree+":present" {
		t.Fatalf("result=%+v err=%v", got, err)
	}
}

func TestRunCancelsProcess(t *testing.T) {
	command := executable(t, "exec sleep 10")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	started := time.Now()
	_, err := (Runner{}).Run(ctx, Request{Prompt: "task", Agent: config.AgentConfig{App: "custom", Command: command, Args: []string{"{prompt}"}}})
	if err == nil || time.Since(started) > time.Second {
		t.Fatalf("cancellation err=%v duration=%v", err, time.Since(started))
	}
}

func TestClaudeMissingUsageStaysUnknown(t *testing.T) {
	command := executable(t, `printf '%s' '{"type":"result","result":"done"}'`)
	got, err := (Runner{}).Run(context.Background(), Request{Prompt: "task", Agent: config.AgentConfig{App: "claude", Command: command}})
	if err != nil || got.UsageKnown {
		t.Fatalf("result=%+v err=%v", got, err)
	}
}

func TestRunBoundsOutput(t *testing.T) {
	command := executable(t, "head -c 5000000 /dev/zero")
	got, err := (Runner{}).Run(context.Background(), Request{Prompt: "task", Agent: config.AgentConfig{App: "custom", Command: command, Args: []string{"{prompt}"}}})
	if err == nil || len(got.Output) > 4<<20 || !strings.Contains(err.Error(), "output limit") {
		t.Fatalf("bytes=%d err=%v", len(got.Output), err)
	}
}

func TestPlanOnlyRestrictsProviderTools(t *testing.T) {
	for _, tc := range []struct {
		app, output string
		required    []string
	}{
		{"claude", `{"type":"result","result":"plan"}`, []string{"--permission-mode\nplan\n", "--tools\n\n"}},
		{"codex", `{"type":"turn.completed"}`, []string{"--sandbox\nread-only\n"}},
		{"agy", `{"event":"result","result":{"status":"SUCCESS","response":"plan"}}`, []string{"--mode\nplan\n", "--dangerously-skip-permissions\n"}},
	} {
		t.Run(tc.app, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "arguments")
			command := executable(t, "printf '%s\\n' \"$@\" > \"$CAPTURE\"\ncat <<'END'\n"+tc.output+"\nEND\n")
			_, err := (Runner{}).Run(context.Background(), Request{PlanOnly: true, Prompt: "plan only", Agent: config.AgentConfig{App: tc.app, Command: command, Env: map[string]string{"CAPTURE": path}}})
			if err != nil {
				t.Fatal(err)
			}
			args, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range tc.required {
				if !strings.Contains(string(args), want) {
					t.Errorf("missing restriction %q in %q", want, args)
				}
			}
		})
	}
}

func TestCustomPlannerFailsClosed(t *testing.T) {
	command := executable(t, "echo unsafe")
	_, err := (Runner{}).Run(context.Background(), Request{PlanOnly: true, Prompt: "plan only", Agent: config.AgentConfig{App: "custom", Command: command, Args: []string{"{prompt}"}}})
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("custom planner must reject unverified tool restrictions: %v", err)
	}
}

func TestPlannerRejectsArgumentsOverridingRestrictions(t *testing.T) {
	command := executable(t, "echo unsafe")
	_, err := (Runner{}).Run(context.Background(), Request{PlanOnly: true, Prompt: "plan only", Agent: config.AgentConfig{App: "codex", Command: command, Args: []string{"--sandbox", "danger-full-access"}}})
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("planner override accepted: %v", err)
	}
}
