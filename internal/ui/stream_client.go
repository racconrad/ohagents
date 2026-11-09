package ui

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net/http"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
)

const (
	streamMinWait     = 500 * time.Millisecond
	streamMaxWait     = 15 * time.Second
	streamStableAfter = 5 * time.Second
	// Three missed pings in a row mean the connection is dead even if the OS has not noticed.
	streamIdleTimeout = 3 * hub.StreamPingInterval
)

type streamConnectedMsg struct{}
type streamResyncMsg struct{}
type streamDownMsg struct{}

// streamClient holds one logical SSE subscription across reconnects and resumes it from lastID.
type streamClient struct {
	url     string
	http    *http.Client
	out     chan<- tea.Msg
	idle    time.Duration
	minWait time.Duration
	maxWait time.Duration
	lastID  string
	down    bool
}

func newStreamClient(hubURL string, out chan<- tea.Msg) *streamClient {
	// No Client.Timeout: it would cut a healthy long-lived stream. Only the wait for headers is bounded.
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.ResponseHeaderTimeout = 10 * time.Second
	return &streamClient{url: hubURL + "/stream", http: &http.Client{Transport: tr}, out: out,
		idle: streamIdleTimeout, minWait: streamMinWait, maxWait: streamMaxWait}
}

func (c *streamClient) run() {
	attempt := 0
	for {
		began := time.Now()
		c.readOnce()
		if !c.down {
			c.down = true
			c.out <- streamDownMsg{}
		}
		if time.Since(began) >= streamStableAfter {
			attempt = 0
		}
		time.Sleep(c.backoff(attempt))
		attempt++
	}
}

// backoff doubles per attempt up to maxWait; jitter keeps several clients from retrying in lockstep.
func (c *streamClient) backoff(attempt int) time.Duration {
	d := min(c.minWait<<min(attempt, 10), c.maxWait)
	return d/2 + rand.N(d/2+1)
}

func (c *streamClient) readOnce() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return
	}
	if c.lastID != "" {
		req.Header.Set("Last-Event-ID", c.lastID)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return
	}
	c.down = false
	c.out <- streamConnectedMsg{}
	c.consume(&idleReader{r: resp.Body, idle: c.idle, cancel: cancel})
}

// consume parses SSE frames until the connection ends. An incomplete frame is dropped without
// advancing lastID, so the hub replays it on the next connection.
func (c *streamClient) consume(r io.Reader) {
	br := bufio.NewReader(r)
	var id, event, data string
	for {
		line, err := br.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			c.dispatch(id, event, data)
			id, event, data = "", "", ""
			continue
		}
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "id":
			id = value
		case "event":
			event = value
		case "data":
			data += value
		}
	}
}

func (c *streamClient) dispatch(id, event, data string) {
	switch {
	case event == "resync":
		c.out <- streamResyncMsg{}
	case data != "" && (event == "token" || event == ""):
		var ev hub.StreamEvent
		if json.Unmarshal([]byte(data), &ev) == nil {
			ev.ID, _ = strconv.ParseUint(id, 10, 64)
			c.out <- streamEventMsg(ev)
		}
	}
	if id != "" {
		c.lastID = id
	}
}

// idleReader cancels the request when a single Read stays blocked longer than idle.
// The timer only runs while blocked in Read, so a slow consumer is never mistaken for a dead hub.
type idleReader struct {
	r      io.Reader
	idle   time.Duration
	cancel context.CancelFunc
}

func (i *idleReader) Read(p []byte) (int, error) {
	t := time.AfterFunc(i.idle, i.cancel)
	defer t.Stop()
	return i.r.Read(p)
}
