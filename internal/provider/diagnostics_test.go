package provider

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/config"
)

func TestAgyFailuresRetainDiagnostics(t *testing.T) {
	for _, tt := range []struct {
		name, body string
		details    []string
	}{
		{"process failure", "printf 'invalid invocation'; printf 'check flags' >&2; exit 2", []string{"invalid invocation", "check flags", "exit status 2"}},
		{"protocol failure", `printf '%s\n' '{"event":"init"}'; printf 'authentication diagnostic' >&2`, []string{"missing the final result", "authentication diagnostic"}},
		{"result failure", `printf '%s\n' '{"event":"result","result":{"status":"ERROR","response":"quota exhausted"}}'`, []string{"ERROR", "quota exhausted"}},
		{"error event", `printf '%s\n' '{"event":"error","error":{"message":"access denied"}}'`, []string{"access denied"}},
		{"empty response", "exit 0", []string{"empty response"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			command := executable(t, tt.body)
			_, err := (Runner{}).Run(context.Background(), Request{Agent: config.AgentConfig{App: "agy", Command: command}, Prompt: "task"})
			if err == nil {
				t.Fatal("expected failure")
			}
			for _, detail := range tt.details {
				if !strings.Contains(err.Error(), detail) {
					t.Errorf("missing %q in %v", detail, err)
				}
			}
		})
	}
}

func TestAgyPlainTextReachesResultAndProgress(t *testing.T) {
	var output strings.Builder
	command := executable(t, "printf 'legacy answer'")
	result, err := (Runner{}).Run(context.Background(), Request{Agent: config.AgentConfig{App: "agy", Command: command}, Prompt: "task", OnProgress: func(p Progress) {
		if p.Stream == "stdout" {
			output.WriteString(p.Text)
		}
	}})
	if err != nil || result.Output != "legacy answer\n" || !strings.Contains(output.String(), "legacy answer") {
		t.Fatalf("result=%+v progress=%q err=%v", result, output.String(), err)
	}
}

func TestRunCapturesBoundedRawStreams(t *testing.T) {
	command := executable(t, "printf 'answer'; head -c 70000 /dev/zero; printf '\nlast line'; printf 'warning' >&2")
	result, err := (Runner{}).Run(context.Background(), Request{Agent: config.AgentConfig{App: "custom", Command: command, Args: []string{"{prompt}"}}, Prompt: "task"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Stdout, "\nlast line") || !strings.HasSuffix(result.Stdout, "[diagnostic capture truncated]") || len(result.Stdout) > (64<<10)+100 || result.Stderr != "warning" {
		t.Fatalf("stdout bytes=%d stderr=%q", len(result.Stdout), result.Stderr)
	}
	if len(result.Output) != 70016 {
		t.Fatalf("diagnostic limit changed answer: %d", len(result.Output))
	}
}

func TestAgyFilterDropsCompletedToolPayloads(t *testing.T) {
	data := []byte(`{"event":"step_update","step_update":{"state":"COMPLETED","step_type":"tool","tool_name":"read_file","output":"` + strings.Repeat("x", 5<<20) + `"}}`)
	keep, _ := (agyDriver{}).Filter(data)
	if len(keep) > 256 {
		t.Fatalf("retained tool payload: %d bytes", len(keep))
	}
}

func TestAgyErrorAfterDiagnosticLimitRetainsCause(t *testing.T) {
	command := executable(t, `printf '{"event":"step_update","step_update":{"state":"COMPLETED","step_type":"tool","output":"'
head -c 70000 /dev/zero | tr '\000' x
printf '"}}\n'
printf '%s\n' '{"event":"error","error":{"message":"access denied after tool output"}}'`)
	_, err := (Runner{}).Run(context.Background(), Request{Agent: config.AgentConfig{App: "agy", Command: command}, Prompt: "task"})
	if err == nil || !strings.Contains(err.Error(), "access denied after tool output") {
		t.Fatalf("missing final cause: %v", err)
	}
}

func TestRunCancellationRetainsDiagnosticTail(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a local provider process")
	}
	for _, tt := range []struct {
		name    string
		timeout bool
		want    error
	}{
		{"canceled", false, context.Canceled},
		{"timeout", true, context.DeadlineExceeded},
	} {
		t.Run(tt.name, func(t *testing.T) {
			command := executable(t, "head -c 70000 /dev/zero; printf '\nfinal stdout\n'; printf 'final stderr' >&2; exec sleep 10")
			ctx, cancel := context.WithCancel(context.Background())
			if tt.timeout {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), 1500*time.Millisecond)
			}
			defer cancel()
			result, err := (Runner{}).Run(ctx, Request{Agent: config.AgentConfig{App: "custom", Command: command, Args: []string{"{prompt}"}}, Prompt: "task", OnProgress: func(p Progress) {
				if !tt.timeout && p.Stream == "stderr" && strings.Contains(p.Text, "final stderr") {
					cancel()
				}
			}})
			if !errors.Is(err, tt.want) {
				t.Fatalf("want %v, got %v", tt.want, err)
			}
			if !strings.Contains(result.Stdout, "final stdout") || result.Stderr != "final stderr" {
				t.Fatalf("lost diagnostics: stdout bytes=%d stderr=%q", len(result.Stdout), result.Stderr)
			}
			if !strings.Contains(err.Error(), "final stdout") || !strings.Contains(err.Error(), "final stderr") {
				t.Fatalf("lost error details: %v", err)
			}
		})
	}
}

func TestRunRetainsExecutedCommand(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a local provider process")
	}
	for _, tt := range []struct {
		name, body string
		wantErr    bool
	}{
		{"success", "printf done", false},
		{"failure", "exit 2", true},
		{"start failure", "", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			command := executable(t, tt.body)
			if tt.name == "start failure" {
				command += "-missing"
			}
			result, err := (Runner{}).Run(context.Background(), Request{Agent: config.AgentConfig{App: "custom", Command: command, Args: []string{"--request", "{prompt}"}}, Prompt: "two words"})
			if (err != nil) != tt.wantErr {
				t.Fatalf("err=%v", err)
			}
			if result.Command != "'"+command+"' '--request' 'two words'" {
				t.Fatalf("missing executed command: %q", result.Command)
			}
		})
	}
}

func TestExecutedCommandPreservesArgumentBoundaries(t *testing.T) {
	for _, tt := range []struct {
		name, command string
		args          []string
		want          string
	}{
		{"spaces", "/path with spaces/agy", []string{"--print=two words"}, "'/path with spaces/agy' '--print=two words'"},
		{"shell characters", "agy", []string{"a'b", "$HOME\n$(false)", ""}, "'agy' 'a'\"'\"'b' '$HOME\n$(false)' ''"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := executedCommand(tt.command, tt.args); got != tt.want {
				t.Fatalf("command=%q, want %q", got, tt.want)
			}
		})
	}
}
