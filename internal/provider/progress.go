package provider

import (
	"io"
	"sync"
	"time"
)

type Progress struct {
	PID                 int
	At                  time.Time
	Stream, Text, State string
	// Kind and Label describe what the CLI is doing when State is "action".
	Kind, Label string
}

type progressReporter struct {
	callback func(Progress)
	mu       sync.Mutex
	ready    chan struct{}
	pid      int
}

func newProgressReporter(callback func(Progress)) *progressReporter {
	if callback == nil {
		return nil
	}
	return &progressReporter{callback: callback, ready: make(chan struct{})}
}

func (r *progressReporter) started(pid int) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pid = pid
	r.callback(Progress{PID: pid, At: time.Now(), State: "running"})
	close(r.ready)
}

func (r *progressReporter) emit(state, stream, text string) {
	if r == nil {
		return
	}
	<-r.ready
	r.mu.Lock()
	defer r.mu.Unlock()
	r.callback(Progress{PID: r.pid, At: time.Now(), State: state, Stream: stream, Text: text})
}

func (r *progressReporter) writer(buffer *limitedBuffer, stream string) io.Writer {
	if r == nil {
		return buffer
	}
	return progressWriter{buffer: buffer, reporter: r, stream: stream}
}

type progressWriter struct {
	buffer   *limitedBuffer
	reporter *progressReporter
	stream   string
}

// codexStdinNotice is printed by Codex on every run and says nothing about the task.
const codexStdinNotice = "Reading additional input from stdin...\n"

func (w progressWriter) Write(p []byte) (int, error) {
	if w.stream == "stderr" && string(p) == codexStdinNotice {
		return len(p), nil
	}
	previous := len(w.buffer.data)
	n, err := w.buffer.Write(p)
	retained := w.buffer.data[previous:]
	for len(retained) > 0 {
		size := min(len(retained), 2048)
		w.reporter.emit("output", w.stream, string(retained[:size]))
		retained = retained[size:]
	}
	return n, err
}
