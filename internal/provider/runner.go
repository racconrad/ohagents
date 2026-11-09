package provider

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/racconrad/ohagents/internal/config"
)

type Request struct {
	Agent      config.AgentConfig
	PlanOnly   bool
	OnProgress func(Progress)
	Prompt     string
	Model      string
	Root       string
	SessionID  string // provider session to continue; ignored by drivers that cannot resume
	// IdleTimeout kills the run when the CLI prints nothing for this long; zero disables it.
	IdleTimeout time.Duration
}

type Result struct {
	Command      string
	Output       string
	Stdout       string
	Stderr       string
	InputTokens  int64
	OutputTokens int64
	UsageKnown   bool
	Skills       []string // skills the run called
	MCP          []string // MCP servers the run called
	SessionID    string   // provider session the run used, empty when the stream carried none
}

type Runner struct{}

func Check(agent config.AgentConfig) error {
	driver, err := GetDriver(agent.App)
	if err != nil {
		return err
	}
	if _, ok := driver.(DirectRunner); ok {
		return nil
	}
	command, _, err := invocation(agent, "task", agent.Model)
	if err != nil {
		return err
	}
	if _, err := exec.LookPath(command); err != nil {
		return fmt.Errorf("provider executable %q unavailable: %w", command, err)
	}
	return nil
}

func invocation(agent config.AgentConfig, prompt, model string) (string, []string, error) {
	if agent.CommandTemplate != "" {
		return "", nil, errors.New("shell command_template is unsupported; use command and args placeholders")
	}
	driver, err := GetDriver(agent.App)
	if err != nil {
		return "", nil, err
	}
	return driver.Invocation(agent, prompt, model, false)
}

func (Runner) Run(ctx context.Context, req Request) (Result, error) {
	if strings.TrimSpace(req.Prompt) == "" {
		return Result{}, errors.New("provider prompt cannot be empty")
	}
	if req.Agent.CommandTemplate != "" {
		return Result{}, errors.New("shell command_template is unsupported; use command and args placeholders")
	}
	driver, err := GetDriver(req.Agent.App)
	if err != nil {
		return Result{}, err
	}
	if direct, ok := driver.(DirectRunner); ok {
		return direct.RunDirect(ctx, req)
	}
	command, args, err := driver.Invocation(req.Agent, req.Prompt, req.Model, req.PlanOnly)
	if err != nil {
		return Result{}, err
	}
	if resumer, ok := driver.(Resumer); ok && req.SessionID != "" {
		args = resumer.Resume(args, req.SessionID)
	}
	runCtx, stopRun := context.WithCancelCause(ctx)
	defer stopRun(nil)
	cmd := exec.CommandContext(runCtx, command, args...)
	root := req.Root
	if root == "" {
		root = "."
	}
	dir := req.Agent.Cwd
	if req.Agent.Worktree != "" {
		dir = req.Agent.Worktree
	}
	if dir == "" {
		dir = root
	} else if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}
	cmd.Dir = dir
	cmd.Env = os.Environ()
	for key, value := range req.Agent.Env {
		cmd.Env = append(cmd.Env, key+"="+value)
	}
	// Avoid non-interactive sub-processes stalling on stdin
	cmd.Stdin = strings.NewReader("")
	cmd.SysProcAttr = procAttr()
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = time.Second
	stdout := &limitedBuffer{limit: 4 << 20}
	rawStdout := &limitedBuffer{limit: 64 << 10, tail: true}
	stderr := &limitedBuffer{limit: 16 << 10}
	progress := newProgressReporter(req.OnProgress)
	var stream *lineWriter
	if filter, ok := driver.(StreamFilter); ok {
		stream = &lineWriter{filter: filter, buffer: stdout, reporter: progress}
		cmd.Stdout = stream
	} else {
		cmd.Stdout = progress.writer(stdout, "stdout")
	}
	cmd.Stderr = progress.writer(stderr, "stderr")
	cmd.Stdout = io.MultiWriter(rawStdout, cmd.Stdout)
	clock := &idleClock{}
	clock.touch()
	cmd.Stdout, cmd.Stderr = clock.writer(cmd.Stdout), clock.writer(cmd.Stderr)
	// Pdeathsig follows the OS thread that forked the child, not the process:
	// pin this goroutine so the runtime cannot retire that thread mid-run.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	runErr := cmd.Start()
	if runErr == nil {
		progress.started(cmd.Process.Pid)
		if req.IdleTimeout > 0 {
			go clock.watch(runCtx, req.IdleTimeout, stopRun)
		}
		runErr = cmd.Wait()
	}
	if stream != nil {
		stream.Flush()
	}
	if cmd.Process != nil {
		progress.emit("exited", "", "")
	}
	result, parseErr := driver.Decode(stdout.data)
	result.Command = executedCommand(cmd.Path, cmd.Args[1:])
	result.Stdout = diagnosticText(rawStdout)
	result.Stderr = diagnosticText(stderr)
	if stdout.overflow || (stream != nil && stream.dropped) {
		return result, executionError(req.Agent.App, errors.New("provider output limit exceeded (4 MiB)"), result.Stdout, result.Stderr)
	}
	if idle := context.Cause(runCtx); runErr != nil && errors.Is(idle, ErrIdle) {
		return result, executionError(req.Agent.App, idle, result.Stdout, result.Stderr)
	}
	if ctx.Err() != nil {
		return result, executionError(req.Agent.App, fmt.Errorf("provider canceled: %w", ctx.Err()), result.Stdout, result.Stderr)
	}
	if runErr != nil {
		return result, executionError(req.Agent.App, errors.Join(runErr, parseErr), result.Stdout, result.Stderr)
	}
	if parseErr != nil {
		return result, executionError(req.Agent.App, parseErr, result.Stdout, result.Stderr)
	}
	return result, nil
}

type limitedBuffer struct {
	data     []byte
	limit    int
	overflow bool
	tail     bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	n := len(p)
	remaining := b.limit - len(b.data)
	if len(p) > remaining {
		b.overflow = true
		if b.tail {
			if n >= b.limit {
				b.data = append(b.data[:0], p[n-b.limit:]...)
			} else {
				drop := n - remaining
				copy(b.data, b.data[drop:])
				b.data = append(b.data[:len(b.data)-drop], p...)
			}
			return n, nil
		}
		p = p[:remaining]
	}
	b.data = append(b.data, p...)
	return n, nil
}
