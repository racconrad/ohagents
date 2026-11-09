package hub

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/provider"
)

func TestTaskRetainsProviderStreams(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{Command: "agy --mode plan --print=task", Stdout: "provider stdout", Stderr: "provider stderr"}, errors.New("provider invocation failed")
	})
	record, err := s.Dispatch(context.Background(), DelegateRequest{To: "agy", Task: "inspect invocation"})
	if err != nil {
		t.Fatal(err)
	}
	got := waitTask(t, s, record.ID)
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"command":"agy --mode plan --print=task"`, `"stdout":"provider stdout"`, `"stderr":"provider stderr"`, `"status":"failed"`, `provider invocation failed`} {
		if !strings.Contains(string(data), want) {
			t.Errorf("task missing %s: %s", want, data)
		}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	found := false
	for _, message := range s.chatHistory {
		if strings.Contains(message.Text, "provider invocation failed") {
			found = true
		}
	}
	if !found {
		t.Fatal("provider failure did not reach UI chat history")
	}
}
