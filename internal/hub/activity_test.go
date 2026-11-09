package hub

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/provider"
)

func action(kind, label string) provider.Progress {
	return provider.Progress{State: "action", Kind: kind, Label: label}
}

func TestActivityLifecycle(t *testing.T) {
	var a Activity
	now := time.Now()
	a.begin(now)
	if a.Kind != "waiting" {
		t.Fatalf("begin: %+v", a)
	}
	a.track(action("thinking", ""), now)
	a.track(action("thinking", ""), now.Add(time.Second))
	a.track(action("command", "go test ./..."), now.Add(2*time.Second))
	a.track(action("edit", "ui/office.go"), now.Add(3*time.Second))
	if a.Kind != "edit" || a.Label != "ui/office.go" || len(a.Recent) != 2 || a.Recent[0].Kind != "thinking" || a.Recent[1].Label != "go test ./..." {
		t.Fatalf("tool tracking: %+v", a)
	}
	a.track(provider.Progress{State: "exited"}, now.Add(4*time.Second))
	if a.Kind != "waiting" || a.Recent[len(a.Recent)-1].Kind != "edit" {
		t.Fatalf("exit: %+v", a)
	}
	done, failed := a.snapshot("IDLE"), a.snapshot("ERROR")
	if done.Kind != "idle" || failed.Kind != "error" || len(done.Recent) != 3 {
		t.Fatalf("end states: %+v %+v", done, failed)
	}
	if a.Kind != "waiting" {
		t.Fatal("snapshot changed the live record")
	}
}

func TestActivityRingAndLabelsAreBounded(t *testing.T) {
	var a Activity
	a.begin(time.Now())
	for i := range 20 {
		a.track(action("tool", string(rune('a'+i))+strings.Repeat("x", 300)), time.Now())
	}
	if len(a.Recent) != activityRecent || len([]rune(a.Label)) > activityLabelMax {
		t.Fatalf("unbounded: %d recent, %d label", len(a.Recent), len([]rune(a.Label)))
	}
}

func TestActivityDegradesToLastOutputLine(t *testing.T) {
	var a Activity
	a.begin(time.Now())
	a.track(provider.Progress{State: "output", Stream: "stdout", Text: "compiling\nlinking the binary\n"}, time.Now())
	a.track(provider.Progress{State: "output", Stream: "stderr", Text: "warning noise"}, time.Now())
	if a.Kind != "working" || a.Label != "linking the binary" {
		t.Fatalf("fallback: %+v", a)
	}
	a.track(action("tool", "Read a.txt"), time.Now())
	a.track(provider.Progress{State: "output", Stream: "stdout", Text: "more text\n"}, time.Now())
	if a.Kind != "tool" {
		t.Fatalf("output must not override structured actions: %+v", a)
	}
}

func TestStatusCarriesActivityDuringRunAndAfterError(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	s := executionServer(t, func(_ context.Context, r provider.Request) (provider.Result, error) {
		r.OnProgress(provider.Progress{PID: 7, State: "running", At: time.Now()})
		r.OnProgress(action("command", "ls -la"))
		close(started)
		<-release
		return provider.Result{}, errors.New("boom")
	})
	if _, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "inspect"}); err != nil {
		t.Fatal(err)
	}
	<-started
	if got := statusActivity(t, s, "codex"); got.Kind != "command" || got.Label != "ls -la" {
		t.Fatalf("live activity: %+v", got)
	}
	close(release)
	deadline := time.After(2 * time.Second)
	for {
		if got := statusActivity(t, s, "codex"); got.Kind == "error" {
			if len(got.Recent) == 0 {
				t.Fatalf("history lost: %+v", got)
			}
			return
		}
		select {
		case <-deadline:
			t.Fatal("error never reported")
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func statusActivity(t *testing.T, s *Server, id string) Activity {
	t.Helper()
	w := httptest.NewRecorder()
	s.handleStatus(w, httptest.NewRequest(http.MethodGet, "/status", nil))
	var payload struct {
		Agents []AgentState `json:"agents"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	for _, a := range payload.Agents {
		if a.ID == id {
			return a.Activity
		}
	}
	t.Fatalf("agent %s missing", id)
	return Activity{}
}
