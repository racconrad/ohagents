package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func testClient(url string) (*streamClient, chan tea.Msg) {
	out := make(chan tea.Msg, 64)
	c := newStreamClient(url, out)
	c.minWait, c.maxWait = time.Millisecond, 5*time.Millisecond
	return c, out
}

func nextMsg(t *testing.T, out <-chan tea.Msg) tea.Msg {
	t.Helper()
	select {
	case m := <-out:
		return m
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for a stream message")
		return nil
	}
}

func TestStreamResumesWithLastEventID(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Get("Last-Event-ID"))
		n := len(seen)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
		if n == 1 {
			fmt.Fprint(w, "id: 5\n\nid: 6\nevent: token\ndata: {\"task_id\":\"t\",\"text\":\"one\"}\n\n")
			return // drop the connection
		}
		fmt.Fprint(w, "id: 7\nevent: token\ndata: {\"task_id\":\"t\",\"text\":\"two\"}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer closeServer(srv)
	c, out := testClient(srv.URL)
	go c.run()

	want := []string{"connected", "one", "down", "connected", "two"}
	for _, w := range want {
		var got string
		switch m := nextMsg(t, out).(type) {
		case streamConnectedMsg:
			got = "connected"
		case streamDownMsg:
			got = "down"
		case streamEventMsg:
			got = m.Text
		}
		if got != w {
			t.Fatalf("got %q, want %q", got, w)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if seen[0] != "" || seen[1] != "6" {
		t.Fatalf("Last-Event-ID headers %q", seen)
	}
}

func TestStreamResyncEventIsForwarded(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, "id: 9\nevent: resync\ndata: {}\n\n")
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer closeServer(srv)
	c, out := testClient(srv.URL)
	go c.run()
	nextMsg(t, out)
	if _, ok := nextMsg(t, out).(streamResyncMsg); !ok {
		t.Fatal("resync not forwarded")
	}
}

func TestStreamWatchdogDropsSilentConnection(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done() // half-open: headers, then silence
	}))
	defer closeServer(srv)
	c, out := testClient(srv.URL)
	c.idle = 50 * time.Millisecond
	done := make(chan struct{})
	go func() { c.readOnce(); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("silent connection was not dropped")
	}
	if _, ok := nextMsg(t, out).(streamConnectedMsg); !ok {
		t.Fatal("expected connected before the stall")
	}
}

func TestStreamDeliversLineLargerThanOneMiB(t *testing.T) {
	big := strings.Repeat("x", 3<<20)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "id: 1\nevent: token\ndata: {\"text\":%q}\n\n", big)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	}))
	defer closeServer(srv)
	c, out := testClient(srv.URL)
	go c.run()
	nextMsg(t, out)
	ev, ok := nextMsg(t, out).(streamEventMsg)
	if !ok || len(ev.Text) != len(big) {
		t.Fatalf("large line lost: ok=%v len=%d", ok, len(ev.Text))
	}
}

func TestStreamBackoffGrowsWithJitterAndCap(t *testing.T) {
	c := &streamClient{minWait: 500 * time.Millisecond, maxWait: 15 * time.Second}
	for attempt := range 30 {
		d := c.backoff(attempt)
		ceil := min(c.minWait<<min(attempt, 10), c.maxWait)
		if d < ceil/2 || d > ceil {
			t.Fatalf("attempt %d: %v outside [%v, %v]", attempt, d, ceil/2, ceil)
		}
	}
	if c.backoff(29) < 7*time.Second {
		t.Fatal("backoff did not reach the cap")
	}
}

func TestReconnectAndResyncRefetchStatus(t *testing.T) {
	for _, msg := range []tea.Msg{streamConnectedMsg{}, streamResyncMsg{}} {
		m := NewDashboardModel("http://127.0.0.1:1")
		m.streamEvents = make(chan tea.Msg)
		m.streamDown = true
		next, cmd := m.Update(msg)
		if next.(DashboardModel).streamDown || cmd == nil {
			t.Fatalf("%T: stream state not cleared or no refetch queued", msg)
		}
	}
	m := NewDashboardModel("")
	m.streamEvents = make(chan tea.Msg)
	next, _ := m.Update(streamDownMsg{})
	if !next.(DashboardModel).streamDown {
		t.Fatal("down not recorded")
	}
}

// The client under test reconnects forever, so open connections must be cut before Close can return.
func closeServer(srv *httptest.Server) {
	srv.CloseClientConnections()
	srv.Close()
}
