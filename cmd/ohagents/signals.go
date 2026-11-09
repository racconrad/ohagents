package main

import (
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

var endSignals = []os.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP}

// once makes stop safe to call from both the signal handler and the normal exit path.
func once(stop func()) func() {
	var o sync.Once
	return func() { o.Do(stop) }
}

// stopOnSignal runs stop when the process is told to end, then exits. The dashboard quits by itself on
// SIGINT and SIGTERM, so the short grace only matters for SIGHUP or a dashboard that does not react.
func stopOnSignal(stop func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, endSignals...)
	go func() {
		sig := <-ch
		stop()
		time.Sleep(time.Second)
		code := 1
		if n, ok := sig.(syscall.Signal); ok {
			code = 128 + int(n)
		}
		os.Exit(code)
	}()
}
