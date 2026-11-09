package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
)

func isTerminal(out io.Writer) bool {
	f, ok := out.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func terminalWidth() int {
	if w, _, err := term.GetSize(os.Stdout.Fd()); err == nil && w > 0 {
		return w
	}
	return 80
}

// startAttachKey listens for "o" on a terminal. The returned channel fires once and the listener then stops reading,
// so the original CLI that follows gets every key. restore puts the terminal back as it was.
func startAttachKey(ctx context.Context) (<-chan struct{}, func()) {
	info, err := os.Stdin.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return nil, func() {}
	}
	saved, err := stty("-g")
	if err != nil {
		return nil, func() {}
	}
	if _, err := stty("-icanon", "-echo"); err != nil {
		return nil, func() {}
	}
	keys := make(chan struct{})
	go func() {
		buf := make([]byte, 1)
		for ctx.Err() == nil {
			if n, err := os.Stdin.Read(buf); err != nil || n == 0 {
				return
			}
			if buf[0] == 'o' || buf[0] == 'O' {
				close(keys)
				return
			}
		}
	}()
	return keys, func() { _, _ = stty(strings.TrimSpace(saved)) }
}

func stty(args ...string) (string, error) {
	cmd := exec.Command("stty", args...)
	cmd.Stdin = os.Stdin
	out, err := cmd.Output()
	return string(out), err
}

// openOriginalCLI runs the agent's own interactive CLI in this panel and returns when it exits.
// It resumes the agent's last session; if that fails at once (no session yet) it starts a fresh one.
func openOriginalCLI(agent, confPath, hubURL string) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	fmt.Print("\x1b[2J\x1b[H")
	run := func(extra ...string) (time.Duration, error) {
		args := []string{"attach", agent, "--hub", hubURL}
		if confPath != "" {
			args = append(args, "--config", confPath)
		}
		cmd := exec.Command(exe, append(args, extra...)...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		start := time.Now()
		err := cmd.Run()
		return time.Since(start), err
	}
	if took, err := run("--continue"); err != nil && took < 3*time.Second {
		_, _ = run()
	}
	fmt.Print("\x1b[2J\x1b[H")
}
