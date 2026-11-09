package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"time"
)

// ErrIdle marks a run that was killed because the CLI printed nothing for Request.IdleTimeout.
var ErrIdle = errors.New("provider idle")

type idleError struct{ after time.Duration }

func (e idleError) Error() string {
	if e.after >= time.Minute && e.after%time.Minute == 0 {
		n := int(e.after / time.Minute)
		if n == 1 {
			return "no output for 1 minute"
		}
		return fmt.Sprintf("no output for %d minutes", n)
	}
	return "no output for " + e.after.String()
}

func (e idleError) Is(target error) bool { return target == ErrIdle }

// idleClock remembers when the child last wrote to stdout or stderr.
type idleClock struct{ last atomic.Int64 }

func (c *idleClock) touch() { c.last.Store(time.Now().UnixNano()) }

func (c *idleClock) writer(w io.Writer) io.Writer { return idleWriter{w, c} }

type idleWriter struct {
	w io.Writer
	c *idleClock
}

func (w idleWriter) Write(p []byte) (int, error) {
	w.c.touch()
	return w.w.Write(p)
}

// watch cancels the run once the clock has been quiet for limit. It returns when ctx ends.
func (c *idleClock) watch(ctx context.Context, limit time.Duration, cancel context.CancelCauseFunc) {
	ticker := time.NewTicker(max(limit/10, 5*time.Millisecond))
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if time.Since(time.Unix(0, c.last.Load())) >= limit {
				cancel(idleError{limit})
				return
			}
		}
	}
}
