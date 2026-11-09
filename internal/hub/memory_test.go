package hub

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/racconrad/ohagents/internal/memory"
	"github.com/racconrad/ohagents/internal/provider"
)

func TestFinishedTaskIsInjectedIntoTheNextOne(t *testing.T) {
	var mu sync.Mutex
	var prompts []string
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		mu.Lock()
		prompts = append(prompts, req.Prompt)
		mu.Unlock()
		return provider.Result{Output: "Switched the parser to streaming.", UsageKnown: true}, nil
	})
	s.memory = memory.Open(t.TempDir())
	if reply, ok := s.memoryCommand("/remember always run gofmt"); !ok || !strings.Contains(reply, "Remembered") {
		t.Fatalf("remember failed: %q", reply)
	}
	first, err := s.Dispatch(context.Background(), DelegateRequest{From: "leader", Task: "refactor the parser"})
	if err != nil {
		t.Fatal(err)
	}
	waitTask(t, s, first.ID)
	second, err := s.Dispatch(context.Background(), DelegateRequest{From: "leader", Task: "add tests"})
	if err != nil {
		t.Fatal(err)
	}
	waitTask(t, s, second.ID)
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(prompts[0], "always run gofmt") {
		t.Fatalf("notes missing from first prompt: %s", prompts[0])
	}
	if !strings.Contains(prompts[1], "always run gofmt") || !strings.Contains(prompts[1], "refactor the parser -> Switched the parser") {
		t.Fatalf("memory missing from second prompt: %s", prompts[1])
	}
	if reply, _ := s.memoryCommand("/forget"); !strings.Contains(reply, "cleared") || s.memory.Context() != "" {
		t.Fatal("forget did not clear memory")
	}
}
