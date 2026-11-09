package terminal

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/racconrad/ohagents/internal/kitty"
)

var ErrUnavailable = errors.New("terminal panes unavailable")

// Backend keeps pane control optional; task execution does not depend on it.
type Backend interface {
	Connected(context.Context) bool
	FocusAgent(context.Context, string) error
	Launch(context.Context, string, string, []string) error
}

func New(socket string) Backend {
	if socket == "" {
		return standalone{}
	}
	return &kittyBackend{client: kitty.NewRemoteClient(socket), socket: strings.TrimPrefix(socket, "unix:")}
}

type kittyBackend struct {
	client *kitty.RemoteClient
	socket string
}

func (b *kittyBackend) available() bool {
	if b.socket == "" {
		return false
	}
	info, err := os.Stat(b.socket)
	return err == nil && info.Mode()&os.ModeSocket != 0
}

func (b *kittyBackend) Connected(ctx context.Context) bool {
	if !b.available() {
		return false
	}
	_, err := b.client.ListWindows(ctx)
	return err == nil
}

func (b *kittyBackend) FocusAgent(ctx context.Context, agentID string) error {
	if !b.available() {
		return ErrUnavailable
	}
	if err := b.client.FocusWindow(ctx, "env:AGENT_ID=^"+agentID+"$"); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return nil
}

func (b *kittyBackend) Launch(ctx context.Context, title, cwd string, argv []string) error {
	if !b.available() {
		return ErrUnavailable
	}
	if err := b.client.Launch(ctx, title, cwd, argv); err != nil {
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	return nil
}

type standalone struct{}

func (standalone) Connected(context.Context) bool                         { return false }
func (standalone) FocusAgent(context.Context, string) error               { return ErrUnavailable }
func (standalone) Launch(context.Context, string, string, []string) error { return ErrUnavailable }
