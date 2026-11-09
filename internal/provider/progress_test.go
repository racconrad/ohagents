package provider

import (
	"context"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/config"
)

func TestProgressReportsLiveOutputBeforeCancellation(t *testing.T) {
	command := executable(t, "printf 'live output'\nexec sleep 10")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	events := make(chan Progress, 16)
	done := make(chan error, 1)
	go func() {
		_, err := (Runner{}).Run(ctx, Request{Agent: config.AgentConfig{App: "custom", Command: command, Args: []string{"{prompt}"}}, Prompt: "task", OnProgress: func(p Progress) { events <- p }})
		done <- err
	}()
	var running, output, exited bool
	var pid int
	for !output {
		select {
		case p := <-events:
			if p.At.IsZero() || p.PID <= 0 {
				t.Fatalf("invalid progress: %+v", p)
			}
			switch p.State {
			case "running":
				running = true
				pid = p.PID
				if err := syscall.Kill(pid, 0); err != nil {
					t.Fatalf("process is not live: %v", err)
				}
			case "output":
				if !running || p.PID != pid || p.Stream != "stdout" || p.Text != "live output" {
					t.Fatalf("unexpected output: %+v", p)
				}
				output = true
			}
		case err := <-done:
			t.Fatalf("runner completed before reporting live output: %v", err)
		case <-ctx.Done():
			t.Fatal("no live progress before timeout")
		}
	}
	cancel()
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("canceled provider succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("provider failed to cancel")
	}
	close(events)
	for p := range events {
		if p.State == "exited" && p.PID == pid {
			exited = true
		}
	}
	if !exited {
		t.Fatal("missing process exit notification")
	}
}

func TestProgressSerializesBothStreamsAndPreservesResult(t *testing.T) {
	command := executable(t, "(i=0; while [ \"$i\" -lt 64 ]; do printf 'output'; i=$((i+1)); done) &\n(i=0; while [ \"$i\" -lt 64 ]; do printf 'error' >&2; i=$((i+1)); done) &\nwait")
	var events []Progress
	result, err := (Runner{}).Run(context.Background(), Request{Agent: config.AgentConfig{App: "custom", Command: command, Args: []string{"{prompt}"}}, Prompt: "task", OnProgress: func(p Progress) { events = append(events, p) }})
	if err != nil {
		t.Fatal(err)
	}
	if result.Output != strings.Repeat("output", 64) {
		t.Fatalf("lost output: %q", result.Output)
	}
	if len(events) < 4 || events[0].State != "running" || events[len(events)-1].State != "exited" {
		t.Fatalf("unexpected lifecycle: %+v", events)
	}
	streams := map[string]string{}
	for _, p := range events {
		if p.State == "output" {
			streams[p.Stream] += p.Text
		}
	}
	if streams["stdout"] != result.Output || streams["stderr"] != strings.Repeat("error", 64) {
		t.Fatalf("lost stream events: %+v", streams)
	}
}

func TestProgressChunksAreBounded(t *testing.T) {
	command := executable(t, "head -c 16000 /dev/zero")
	count := 0
	result, err := (Runner{}).Run(context.Background(), Request{Agent: config.AgentConfig{App: "custom", Command: command, Args: []string{"{prompt}"}}, Prompt: "task", OnProgress: func(p Progress) {
		if p.State == "output" {
			if len(p.Text) > 2048 {
				t.Errorf("unbounded progress chunk: %d", len(p.Text))
			}
			count += len(p.Text)
		}
	}})
	if err != nil || count != 16000 || len(result.Output) != 16000 {
		t.Fatalf("bytes=%d result=%d err=%v", count, len(result.Output), err)
	}
}

func TestProgressStopsAtCaptureLimits(t *testing.T) {
	command := executable(t, "head -c 5000000 /dev/zero\nhead -c 50000 /dev/zero >&2")
	counts := map[string]int{}
	_, err := (Runner{}).Run(context.Background(), Request{Agent: config.AgentConfig{App: "custom", Command: command, Args: []string{"{prompt}"}}, Prompt: "task", OnProgress: func(p Progress) {
		if p.State == "output" {
			counts[p.Stream] += len(p.Text)
		}
	}})
	if err == nil {
		t.Fatal("expected stdout output limit failure")
	}
	if counts["stdout"] != 4<<20 || counts["stderr"] != 16<<10 {
		t.Fatalf("unbounded progress: %v", counts)
	}
}

func TestProgressReportsExitOnProcessFailure(t *testing.T) {
	command := executable(t, "printf 'failure' >&2\nexit 9")
	var states []string
	_, err := (Runner{}).Run(context.Background(), Request{Agent: config.AgentConfig{App: "custom", Command: command, Args: []string{"{prompt}"}}, Prompt: "task", OnProgress: func(p Progress) { states = append(states, p.State) }})
	if err == nil || len(states) < 3 || states[0] != "running" || states[len(states)-1] != "exited" {
		t.Fatalf("states=%v err=%v", states, err)
	}
}
