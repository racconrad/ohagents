package hub

import (
	"context"
	"encoding/json"
	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestTaskWaitReturnsResultAndReportsRunning(t *testing.T) {
	release := make(chan struct{})
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		if strings.Contains(req.Prompt, "slow") {
			<-release
		}
		return provider.Result{Output: "the answer is 42", UsageKnown: true}, nil
	})
	defer close(release)
	fast, err := s.Dispatch(context.Background(), DelegateRequest{From: "leader", To: "codex", Task: "fast"})
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.handleTaskWait(w, httptest.NewRequest(http.MethodGet, "/tasks/wait?id="+fast.ID+"&timeout=5", nil))
	var rec TaskRecord
	_ = json.Unmarshal(w.Body.Bytes(), &rec)
	if w.Code != http.StatusOK || rec.Output != "the answer is 42" || rec.Status != "completed" {
		t.Fatalf("wait did not return the result: %d %+v", w.Code, rec)
	}
	slow, err := s.Dispatch(context.Background(), DelegateRequest{From: "leader", To: "agy", Task: "slow"})
	if err != nil {
		t.Fatal(err)
	}
	w = httptest.NewRecorder()
	s.handleTaskWait(w, httptest.NewRequest(http.MethodGet, "/tasks/wait?id="+slow.ID+"&timeout=1", nil))
	if w.Code != http.StatusAccepted {
		t.Fatalf("a running task must answer 202 after the wait, got %d", w.Code)
	}
	w = httptest.NewRecorder()
	s.handleTaskWait(w, httptest.NewRequest(http.MethodGet, "/tasks/wait?id=nope", nil))
	if w.Code != http.StatusNotFound {
		t.Fatalf("unknown task must answer 404, got %d", w.Code)
	}
}

func TestLeaderContextFiltersBeforeCuttingAndClips(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) { return provider.Result{}, nil })
	leader := s.activeLeaderID
	s.mu.Lock()
	s.conversation("user", "", "first request", "user")
	s.conversation("orchestrator", "forge", "WORKER-RESULT "+strings.Repeat("x", 10000)+" END-OF-RESULT", "final")
	s.conversationWithChannel("worker", "scout", "asks the orchestrator: which db?", "final", "team")
	for i := 0; i < 60; i++ {
		s.message("worker", "forge", "telemetry noise")
		s.chatHistory[len(s.chatHistory)-1].Kind = "route"
	}
	s.conversation("orchestrator", leader, "leader reply", "final")
	got := s.leaderContext()
	s.mu.Unlock()

	for _, want := range []string{"user: first request", "@forge (result): WORKER-RESULT", "END-OF-RESULT", "bytes omitted", "@scout (team): asks the orchestrator: which db?"} {
		if !strings.Contains(got, want) {
			t.Fatalf("leader context lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "telemetry noise") {
		t.Fatal("route entries must not reach the leader context")
	}
	if len(got) > leaderContextBudget {
		t.Fatalf("context over budget: %d", len(got))
	}
	if strings.Index(got, "first request") > strings.Index(got, "leader reply") {
		t.Fatal("context must keep chronological order")
	}
}

func TestLeaderContextStaysWithinBudget(t *testing.T) {
	s := &Server{activeLeaderID: "leader"}
	for i := 0; i < 100; i++ {
		s.chatHistory = append(s.chatHistory, ChatMessage{Kind: "user", Sender: "user", Text: strings.Repeat("m", 5000)})
	}
	if got := s.leaderContext(); len(got) > leaderContextBudget || len(got) == 0 {
		t.Fatalf("context size %d outside (0, %d]", len(got), leaderContextBudget)
	}
}

func TestWorkerPromptNamesRequesterAndTeammateResults(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) { return provider.Result{}, nil })
	s.mu.Lock()
	s.conversation("user", "", "add retries to the uploader", "user")
	s.conversation("user", "", "/go", "user")
	s.tasks = append(s.tasks,
		TaskRecord{ID: "t1", To: "scout", Kind: "task", Status: "completed", Task: "map uploader", Output: "uploader lives in pkg/up"},
		TaskRecord{ID: "t2", To: "forge", Kind: "task", Status: "completed", Task: "own earlier work", Output: "SELF-RESULT"},
		TaskRecord{ID: "t3", To: "sentinel", Kind: "task", Status: "failed", Task: "run tests", Error: "exit 1"},
		TaskRecord{ID: "t4", To: "scout", Kind: "chat", Status: "completed", Task: "chat turn", Output: "CHAT-TURN"},
		TaskRecord{ID: "t5", To: "scout", Kind: "task", Status: "completed", Task: "huge", Output: strings.Repeat("z", 50000)},
	)
	s.mu.Unlock()
	agent := config.AgentConfig{ID: "forge"}
	p := s.taskPrompt(agent, DelegateRequest{From: "leader", To: "forge", Task: "implement retries"})
	for _, want := range []string{"Task requested by: @" + s.activeLeaderID, "add retries to the uploader", "uploader lives in pkg/up", "FAILED: exit 1", "--wait"} {
		if !strings.Contains(p, want) {
			t.Fatalf("worker prompt lacks %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "SELF-RESULT") || strings.Contains(p, "CHAT-TURN") {
		t.Fatal("own results and chat turns must not be shown as teammate results")
	}
	if len(p) > 30000 {
		t.Fatalf("worker prompt grew without bound: %d bytes", len(p))
	}
}

func TestPlanReportIncludesIntermediateSteps(t *testing.T) {
	plan := taskPlan{Steps: []planStep{
		{ID: "a", Task: "spec"},
		{ID: "b", Task: "build", DependsOn: []string{"a"}},
	}}
	done := map[string]TaskRecord{
		"a": {To: "scout", Output: "SPEC " + strings.Repeat("s", 3000) + " SPEC-END"},
		"b": {To: "forge", Output: "BUILD-DONE"},
	}
	got := planReport(plan, done)
	if !strings.Contains(got, "BUILD-DONE") || !strings.Contains(got, "- a (@scout): SPEC") {
		t.Fatalf("report lacks the final or the intermediate step:\n%s", got)
	}
	if strings.Contains(got, strings.Repeat("s", 1000)) {
		t.Fatal("intermediate output must be summarized")
	}
}

func TestPostStepResultReachesTeamAndLeaderContext(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) { return provider.Result{}, nil })
	s.postStepResult("step-1", TaskRecord{To: "scout", Output: "found three call sites"})
	s.mu.RLock()
	defer s.mu.RUnlock()
	last := s.chatHistory[len(s.chatHistory)-1]
	if last.Channel != "team" || last.Kind != "result" || !strings.Contains(last.Text, "found three call sites") {
		t.Fatalf("step result not posted to the team channel: %+v", last)
	}
	if !strings.Contains(s.leaderContext(), "found three call sites") {
		t.Fatal("leader must see plan step results")
	}
}

func TestSolveRetryCarriesErrorAndPartialOutputTail(t *testing.T) {
	var mu sync.Mutex
	var prompt string
	s := executionServer(t, func(_ context.Context, req provider.Request) (provider.Result, error) {
		mu.Lock()
		prompt = req.Prompt
		mu.Unlock()
		return provider.Result{Output: "ok"}, nil
	})
	s.lastFailedTask = &TaskRecord{ID: "f", To: "codex", Task: "write server", Status: "failed", Error: "port already in use", Output: strings.Repeat("a", 9000) + "LAST-LINES"}
	s.lastFailedAgent = "codex"
	if err := s.SolveFailedTask("use 8081"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(prompt, "port already in use") || !strings.Contains(prompt, "LAST-LINES") || !strings.Contains(prompt, "use 8081") {
		t.Fatalf("retry prompt lacks the previous failure:\n%s", prompt)
	}
	if strings.Contains(prompt, strings.Repeat("a", retryTailMax+100)) {
		t.Fatal("partial output must be bounded")
	}
}

func TestFailedRunIsRemembered(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{Output: "half done"}, context.DeadlineExceeded
	})
	rec, err := s.Dispatch(context.Background(), DelegateRequest{From: "leader", To: "codex", Task: "migrate db"})
	if err != nil {
		t.Fatal(err)
	}
	waitTask(t, s, rec.ID)
	if ctx := s.memory.Context(); !strings.Contains(ctx, "[codex TIMEOUT] migrate db") || !strings.Contains(ctx, "half done") {
		t.Fatalf("failure not remembered:\n%s", ctx)
	}
}

func TestTeamResultsAndAsksSurviveRestart(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Project.Root = t.TempDir()
	s := NewServer(cfg)
	defer s.Shutdown(context.Background())
	s.mu.Lock()
	s.conversationWithChannel("worker", "scout", "asks the orchestrator: which db?", "final", "team")
	s.mu.Unlock()
	s.postStepResult("step-1", TaskRecord{To: "forge", Output: "schema migrated"})
	s.flushState()

	s2 := NewServer(cfg)
	defer s2.Shutdown(context.Background())
	s2.mu.RLock()
	defer s2.mu.RUnlock()
	var ask, result bool
	for _, m := range s2.chatHistory {
		ask = ask || (m.Channel == "team" && strings.Contains(m.Text, "which db?"))
		result = result || (m.Kind == "result" && m.Channel == "team" && strings.Contains(m.Text, "schema migrated"))
	}
	if !ask || !result {
		t.Fatalf("team messages lost after restart (ask=%v result=%v): %+v", ask, result, s2.chatHistory)
	}
}
