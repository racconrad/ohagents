package hub

import (
	"bufio"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

func texts(evs []StreamEvent) string {
	var b strings.Builder
	for _, ev := range evs {
		b.WriteString(ev.Text)
	}
	return b.String()
}

func TestReplayBufferReplaysAfterID(t *testing.T) {
	var r replayBuffer
	var ids []uint64
	for _, tx := range []string{"a", "b", "c"} {
		ids = append(ids, r.add(StreamEvent{Text: tx}).ID)
	}
	if ids[1] != ids[0]+1 || ids[2] != ids[1]+1 {
		t.Fatalf("ids not monotonic: %v", ids)
	}
	evs, latest, ok := r.since(ids[0])
	if !ok || texts(evs) != "bc" || latest != ids[2] {
		t.Fatalf("ok=%v events=%q latest=%d", ok, texts(evs), latest)
	}
	if evs, _, ok := r.since(ids[2]); !ok || len(evs) != 0 {
		t.Fatalf("caught-up client got ok=%v events=%d", ok, len(evs))
	}
}

func TestReplayBufferResyncsWhenIDTooOldOrUnknown(t *testing.T) {
	r := replayBuffer{maxEvents: 2}
	first := r.add(StreamEvent{Text: "a"}).ID
	for _, tx := range []string{"b", "c", "d"} {
		r.add(StreamEvent{Text: tx})
	}
	if _, _, ok := r.since(first); ok {
		t.Fatal("evicted id must require resync")
	}
	if evs, _, ok := r.since(first + 2); !ok || texts(evs) != "d" {
		t.Fatalf("ok=%v events=%q", ok, texts(evs))
	}
	if _, _, ok := r.since(r.last + 1); ok {
		t.Fatal("id from the future (previous hub process) must require resync")
	}
	var fresh replayBuffer
	if _, _, ok := fresh.since(5); ok {
		t.Fatal("old id against a fresh hub must require resync")
	}
}

func TestReplayBufferIsBoundedByCountAndBytes(t *testing.T) {
	byCount := replayBuffer{maxEvents: 3}
	for range 10 {
		byCount.add(StreamEvent{Text: "x"})
	}
	if len(byCount.events) != 3 {
		t.Fatalf("count bound: %d", len(byCount.events))
	}
	size := eventSize(StreamEvent{Text: strings.Repeat("x", 100)})
	byBytes := replayBuffer{maxBytes: 2 * size}
	for range 10 {
		byBytes.add(StreamEvent{Text: strings.Repeat("x", 100)})
	}
	if len(byBytes.events) != 2 || byBytes.bytes != 2*size {
		t.Fatalf("byte bound: events=%d bytes=%d", len(byBytes.events), byBytes.bytes)
	}
	byBytes.add(StreamEvent{Text: strings.Repeat("x", 10*size)})
	if len(byBytes.events) != 0 || byBytes.bytes != 0 {
		t.Fatalf("oversized event must not stay buffered: events=%d bytes=%d", len(byBytes.events), byBytes.bytes)
	}
}

var idLine = regexp.MustCompile(`(?m)^id: (\d+)$`)

func writtenIDs(body string) []uint64 {
	var ids []uint64
	for _, m := range idLine.FindAllStringSubmatch(body, -1) {
		id, _ := strconv.ParseUint(m[1], 10, 64)
		ids = append(ids, id)
	}
	return ids
}

func TestSlowSubscriberRecoversThroughReplay(t *testing.T) {
	var b streamBroker
	sub := b.subscribe()
	total := cap(sub.ch) + 20
	for range total {
		b.publish(StreamEvent{Text: "x"})
	}
	if len(sub.lag) != 1 {
		t.Fatal("overflow was not flagged")
	}
	rec := httptest.NewRecorder()
	sw := &streamWriter{w: rec, rc: http.NewResponseController(rec), broker: &b, cursor: b.buf.last - uint64(total)}
	for len(sub.ch) > 0 {
		if err := sw.send(<-sub.ch); err != nil {
			t.Fatal(err)
		}
	}
	<-sub.lag
	if err := sw.catchUp(); err != nil {
		t.Fatal(err)
	}
	ids := writtenIDs(rec.Body.String())
	if len(ids) != total {
		t.Fatalf("delivered %d of %d events", len(ids), total)
	}
	for i := 1; i < len(ids); i++ {
		if ids[i] != ids[i-1]+1 {
			t.Fatalf("gap or duplicate at %d: %v", i, ids[i-1:i+1])
		}
	}
}

func TestSlowSubscriberGetsResyncWhenReplayEvicted(t *testing.T) {
	b := streamBroker{buf: replayBuffer{maxEvents: 5}}
	sub := b.subscribe()
	for range cap(sub.ch) + 20 {
		b.publish(StreamEvent{Text: "x"})
	}
	rec := httptest.NewRecorder()
	sw := &streamWriter{w: rec, rc: http.NewResponseController(rec), broker: &b, cursor: b.buf.last - uint64(cap(sub.ch)+20)}
	for len(sub.ch) > 0 {
		_ = sw.send(<-sub.ch)
	}
	if err := sw.catchUp(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(rec.Body.String(), "event: resync") || sw.cursor != b.buf.last {
		t.Fatalf("no resync, cursor=%d body tail=%q", sw.cursor, rec.Body.String()[max(0, rec.Body.Len()-80):])
	}
}

func openStream(t *testing.T, url, lastID string) (*bufio.Scanner, func()) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url+"/stream", nil)
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	timeout := time.AfterFunc(3*time.Second, func() { resp.Body.Close() })
	return bufio.NewScanner(resp.Body), func() { timeout.Stop(); resp.Body.Close() }
}

func TestStreamReplaysAfterLastEventID(t *testing.T) {
	s := executionServer(t, nil)
	srv := httptest.NewServer(s.handler())
	defer srv.Close()
	s.stream.publish(StreamEvent{TaskID: "t", AgentID: "a", Text: "one"})
	s.stream.publish(StreamEvent{TaskID: "t", AgentID: "a", Text: "two"})
	s.stream.publish(StreamEvent{TaskID: "t", AgentID: "a", Text: "three"})
	_, latest, _ := s.stream.since(0)
	lines, closeStream := openStream(t, srv.URL, strconv.FormatUint(latest-2, 10))
	defer closeStream()
	var got []string
	for len(got) < 2 && lines.Scan() {
		if strings.Contains(lines.Text(), `"text":"`) {
			got = append(got, lines.Text())
		}
	}
	if len(got) != 2 || !strings.Contains(got[0], "two") || !strings.Contains(got[1], "three") {
		t.Fatalf("replayed %v", got)
	}
}

func TestStreamSendsResyncForUnknownLastEventID(t *testing.T) {
	s := executionServer(t, nil)
	srv := httptest.NewServer(s.handler())
	defer srv.Close()
	s.stream.publish(StreamEvent{Text: "x"})
	lines, closeStream := openStream(t, srv.URL, "1")
	defer closeStream()
	for lines.Scan() {
		if lines.Text() == "event: resync" {
			return
		}
	}
	t.Fatal("no resync event")
}

func TestStreamLiveClientReceivesIDs(t *testing.T) {
	s := executionServer(t, nil)
	srv := httptest.NewServer(s.handler())
	defer srv.Close()
	lines, closeStream := openStream(t, srv.URL, "")
	defer closeStream()
	lines.Scan() // initial "id: N" cursor line
	if !strings.HasPrefix(lines.Text(), "id: ") {
		t.Fatalf("no initial id: %q", lines.Text())
	}
	s.stream.publish(StreamEvent{Text: "live"})
	want := "id: " + strconv.FormatUint(s.stream.latest(), 10)
	for lines.Scan() {
		if lines.Text() == want {
			return
		}
	}
	t.Fatalf("event id %q not seen", want)
}
