package hub

import (
	"bufio"
	"context"
	"encoding/json"
	"github.com/racconrad/ohagents/internal/provider"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStreamPublishesStdoutTokensOnly(t *testing.T) {
	release := make(chan struct{})
	s := executionServer(t, func(ctx context.Context, r provider.Request) (provider.Result, error) {
		r.OnProgress(provider.Progress{PID: 1, State: "running", At: time.Now()})
		<-release
		r.OnProgress(provider.Progress{PID: 1, State: "output", Stream: "stderr", Text: "noise", At: time.Now()})
		r.OnProgress(provider.Progress{PID: 1, State: "output", Stream: "stdout", Text: "hel", At: time.Now()})
		r.OnProgress(provider.Progress{PID: 1, State: "output", Stream: "stdout", Text: "lo", At: time.Now()})
		return provider.Result{Output: "hello"}, nil
	})
	srv := httptest.NewServer(s.handler())
	defer srv.Close()
	resp, err := http.Get(srv.URL + "/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	task, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "inspect task"})
	if err != nil {
		t.Fatal(err)
	}
	close(release)

	var got strings.Builder
	done := false
	lines := bufio.NewScanner(resp.Body)
	timeout := time.AfterFunc(3*time.Second, func() { resp.Body.Close() })
	defer timeout.Stop()
	for !done && lines.Scan() {
		data, ok := strings.CutPrefix(lines.Text(), "data: ")
		if !ok {
			continue
		}
		var ev StreamEvent
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			t.Fatal(err)
		}
		if ev.TaskID != task.ID || ev.AgentID != "codex" {
			t.Fatalf("wrong event %+v", ev)
		}
		got.WriteString(ev.Text)
		done = ev.Done
	}
	if !done || got.String() != "hello" {
		t.Fatalf("done=%v text=%q", done, got.String())
	}
}
