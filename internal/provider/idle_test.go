package provider

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/config"
)

func customRequest(command string, idle time.Duration) Request {
	return Request{Prompt: "task", IdleTimeout: idle, Agent: config.AgentConfig{App: "custom", Command: command, Args: []string{"{prompt}"}}}
}

func TestIdleTimeoutKillsSilentChild(t *testing.T) {
	command := executable(t, "exec sleep 10")
	started := time.Now()
	_, err := (Runner{}).Run(context.Background(), customRequest(command, 150*time.Millisecond))
	if !errors.Is(err, ErrIdle) || !strings.Contains(err.Error(), "no output for 150ms") {
		t.Fatalf("err=%v", err)
	}
	if time.Since(started) > 3*time.Second {
		t.Fatal("silent child was not killed promptly")
	}
}

func TestIdleTimeoutSparesChattyChild(t *testing.T) {
	command := executable(t, "for i in 1 2 3 4 5 6; do echo tick; sleep 0.1; done")
	got, err := (Runner{}).Run(context.Background(), customRequest(command, 400*time.Millisecond))
	if err != nil || !strings.Contains(got.Output, "tick") {
		t.Fatalf("output=%q err=%v", got.Output, err)
	}
}

func TestIdleErrorNamesMinutes(t *testing.T) {
	if got := (idleError{5 * time.Minute}).Error(); got != "no output for 5 minutes" {
		t.Fatal(got)
	}
}

func TestLineWriterDropsOversizedLineAndKeepsTheRest(t *testing.T) {
	drv, _ := GetDriver("claude")
	var kept bytes.Buffer
	w := &lineWriter{filter: drv.(StreamFilter), buffer: &kept}
	good := `{"type":"result","result":"ok"}` + "\n"
	huge := bytes.Repeat([]byte("x"), maxLine/2)
	_, _ = w.Write([]byte(good))
	for i := 0; i < 3; i++ { // no newline: the pending bytes must stay capped
		_, _ = w.Write(huge)
		if len(w.pending) > maxLine {
			t.Fatalf("pending grew to %d", len(w.pending))
		}
	}
	_, _ = w.Write([]byte("tail\n" + good))
	w.Flush()
	if !w.dropped || strings.Count(kept.String(), `"result":"ok"`) != 2 || strings.Contains(kept.String(), "xxx") {
		t.Fatalf("dropped=%v kept=%q", w.dropped, kept.String())
	}
}
