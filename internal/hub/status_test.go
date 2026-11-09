package hub

import (
	"context"
	"github.com/racconrad/ohagents/internal/provider"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type blockedStatusWriter struct {
	header         http.Header
	ready, release chan struct{}
	once           sync.Once
}

func (w *blockedStatusWriter) Header() http.Header { return w.header }
func (w *blockedStatusWriter) WriteHeader(int)     {}
func (w *blockedStatusWriter) Write(b []byte) (int, error) {
	w.once.Do(func() { close(w.ready) })
	<-w.release
	return len(b), nil
}
func TestSlowStatusReaderDoesNotBlockExecution(t *testing.T) {
	s := executionServer(t, func(context.Context, provider.Request) (provider.Result, error) {
		return provider.Result{UsageKnown: true}, nil
	})
	w := &blockedStatusWriter{header: http.Header{}, ready: make(chan struct{}), release: make(chan struct{})}
	statusDone := make(chan struct{})
	go func() { s.handleStatus(w, httptest.NewRequest(http.MethodGet, "/status", nil)); close(statusDone) }()
	<-w.ready
	dispatched := make(chan error, 1)
	go func() {
		_, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "inspect"})
		dispatched <- err
	}()
	blocked := false
	select {
	case err := <-dispatched:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(100 * time.Millisecond):
		blocked = true
	}
	close(w.release)
	<-statusDone
	if blocked {
		<-dispatched
		t.Fatal("slow HTTP reader held execution state lock")
	}
}
