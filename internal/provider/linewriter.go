package provider

import (
	"bytes"
	"io"
)

// StreamFilter is implemented by drivers whose CLI prints one JSON event per line.
type StreamFilter interface {
	Filter(line []byte) (keep []byte, progress string)
}

// lineWriter passes whole lines through a driver's filter: kept events go to the buffer, progress text to the reporter.
type lineWriter struct {
	filter   StreamFilter
	buffer   io.Writer
	reporter *progressReporter
	pending  []byte
	skipping bool // inside a line that exceeded maxLine; its bytes are dropped up to the next newline
	dropped  bool // a line was dropped, so the stream is incomplete
}

// maxLine equals the stdout buffer limit: a longer line could not be kept anyway. Dropping it whole,
// instead of splitting it, keeps every later line intact for JSON decoding.
const maxLine = 4 << 20

func (w *lineWriter) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		if i < 0 {
			if !w.skipping {
				w.pending = append(w.pending, p...)
				if len(w.pending) > maxLine {
					w.pending, w.skipping, w.dropped = nil, true, true
				}
			}
			return n, nil
		}
		if w.skipping {
			w.skipping = false
		} else if w.pending = append(w.pending, p[:i]...); len(w.pending) > maxLine {
			w.dropped = true
		} else {
			w.line(w.pending)
		}
		w.pending, p = nil, p[i+1:]
	}
	return n, nil
}

// Flush handles a final line that has no newline.
func (w *lineWriter) Flush() {
	if !w.skipping && len(bytes.TrimSpace(w.pending)) > 0 {
		w.line(w.pending)
	}
	w.pending = nil
}

func (w *lineWriter) line(line []byte) {
	line = bytes.TrimSpace(line)
	if af, ok := w.filter.(ActionFilter); ok {
		if action, ok := af.Action(line); ok {
			w.reporter.action(action)
		}
	}
	keep, text := w.filter.Filter(line)
	if keep != nil {
		_, _ = w.buffer.Write(append(append([]byte(nil), keep...), '\n'))
	}
	if text != "" {
		w.reporter.emit("output", "stdout", text+"\n")
	}
}
