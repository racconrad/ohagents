package hub

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// StreamEvent is one chunk of live task output; Done marks the end of a task.
type StreamEvent struct {
	TaskID  string `json:"task_id"`
	AgentID string `json:"agent_id"`
	Text    string `json:"text,omitempty"`
	Done    bool   `json:"done,omitempty"`
	// ID is assigned by the broker and travels as the SSE id field, not in the payload.
	ID uint64 `json:"-"`
}

// StreamPingInterval is how often an idle stream sends a keepalive comment; clients use it to detect dead connections.
const StreamPingInterval = 15 * time.Second

type subscriber struct {
	ch  chan StreamEvent
	lag chan struct{} // signaled when ch overflowed and events were skipped
}

type streamBroker struct {
	mu   sync.Mutex
	subs map[*subscriber]struct{}
	buf  replayBuffer
}

func (b *streamBroker) subscribe() *subscriber {
	sub := &subscriber{ch: make(chan StreamEvent, 256), lag: make(chan struct{}, 1)}
	b.mu.Lock()
	if b.subs == nil {
		b.subs = map[*subscriber]struct{}{}
	}
	b.subs[sub] = struct{}{}
	b.mu.Unlock()
	return sub
}

func (b *streamBroker) unsubscribe(sub *subscriber) {
	b.mu.Lock()
	delete(b.subs, sub)
	b.mu.Unlock()
}

// publish never blocks. A subscriber whose buffer is full is flagged as lagging and recovers
// from the replay buffer (or a resync) instead of silently losing events.
func (b *streamBroker) publish(ev StreamEvent) {
	b.mu.Lock()
	defer b.mu.Unlock()
	ev = b.buf.add(ev)
	for sub := range b.subs {
		select {
		case sub.ch <- ev:
		default:
			select {
			case sub.lag <- struct{}{}:
			default:
			}
		}
	}
}

func (b *streamBroker) since(id uint64) ([]StreamEvent, uint64, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.since(id)
}

func (b *streamBroker) latest() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.seed()
	return b.buf.last
}

// streamWriter writes one client's events in id order; cursor is the last id it has been sent.
type streamWriter struct {
	w      http.ResponseWriter
	rc     *http.ResponseController
	broker *streamBroker
	cursor uint64
}

func (sw *streamWriter) write(format string, args ...any) error {
	if _, err := fmt.Fprintf(sw.w, format, args...); err != nil {
		return err
	}
	return sw.rc.Flush()
}

// send skips events already delivered and falls back to catchUp when ids are missing.
func (sw *streamWriter) send(ev StreamEvent) error {
	switch {
	case ev.ID <= sw.cursor:
		return nil
	case ev.ID > sw.cursor+1:
		return sw.catchUp()
	}
	data, _ := json.Marshal(ev)
	sw.cursor = ev.ID
	return sw.write("id: %d\nevent: token\ndata: %s\n\n", ev.ID, data)
}

// catchUp replays everything after the cursor, or tells the client to refetch full state when that history is gone.
func (sw *streamWriter) catchUp() error {
	events, latest, ok := sw.broker.since(sw.cursor)
	if !ok {
		sw.cursor = latest
		return sw.write("id: %d\nevent: resync\ndata: {}\n\n", latest)
	}
	for _, ev := range events {
		if err := sw.send(ev); err != nil {
			return err
		}
	}
	return nil
}

func (s *Server) handleStream(w http.ResponseWriter, r *http.Request) {
	rc := http.NewResponseController(w)
	// The server-wide WriteTimeout would cut a long-lived stream.
	_ = rc.SetWriteDeadline(time.Time{})
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	sub := s.stream.subscribe()
	defer s.stream.unsubscribe(sub)
	sw := &streamWriter{w: w, rc: rc, broker: &s.stream}
	var err error
	if last, perr := strconv.ParseUint(r.Header.Get("Last-Event-ID"), 10, 64); perr == nil {
		sw.cursor = last
		err = sw.catchUp()
	} else {
		// A fresh client only gets live events, but learns the current id so it can resume later.
		sw.cursor = s.stream.latest()
		err = sw.write("id: %d\n\n", sw.cursor)
	}
	if err != nil {
		return
	}
	keepAlive := time.NewTicker(StreamPingInterval)
	defer keepAlive.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.ctx.Done():
			return
		case <-keepAlive.C:
			err = sw.write(": ping\n\n")
		case <-sub.lag:
			err = sw.catchUp()
		case ev := <-sub.ch:
			err = sw.send(ev)
		}
		if err != nil {
			return
		}
	}
}
