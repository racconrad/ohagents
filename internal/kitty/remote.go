package kitty

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// RemoteClient interacts with Kitty via its Unix socket remote control protocol.
type RemoteClient struct {
	SocketPath string
}

// NewRemoteClient creates a new client targeting a specific socket.
func NewRemoteClient(socketPath string) *RemoteClient {
	return &RemoteClient{SocketPath: socketPath}
}

// getTarget returns the --to argument for kitty @.
func (c *RemoteClient) getTarget() string {
	if strings.HasPrefix(c.SocketPath, "unix:") {
		return c.SocketPath
	}
	return fmt.Sprintf("unix:%s", c.SocketPath)
}

// SendText sends text (e.g. a command) to a matched Kitty window.
func (c *RemoteClient) SendText(ctx context.Context, matchExpr, text string) error {
	// Add newline if not present so the command executes in the target shell
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}

	cmd := exec.CommandContext(ctx, "kitty", "@", "--to", c.getTarget(), "send-text", "--match", matchExpr, text)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("send text to kitty (match=%s): %w: %s", matchExpr, err, string(output))
	}
	return nil
}

// FocusWindow focuses a window matching the expression.
func (c *RemoteClient) FocusWindow(ctx context.Context, matchExpr string) error {
	cmd := exec.CommandContext(ctx, "kitty", "@", "--to", c.getTarget(), "focus-window", "--match", matchExpr)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("focus kitty window (match=%s): %w: %s", matchExpr, err, string(output))
	}
	return nil
}

// CloseAll closes every tab of this Kitty instance, which ends the whole panel session.
func (c *RemoteClient) CloseAll(ctx context.Context) error {
	output, err := exec.CommandContext(ctx, "kitty", "@", "--to", c.getTarget(), "close-tab", "--match", "all").CombinedOutput()
	if err != nil {
		return fmt.Errorf("close kitty tabs: %w: %s", err, string(output))
	}
	return nil
}

// Launch opens a new Kitty tab running argv in cwd; --hold keeps the tab open so a failing CLI stays readable.
func (c *RemoteClient) Launch(ctx context.Context, title, cwd string, argv []string) error {
	args := append([]string{"@", "--to", c.getTarget(), "launch", "--type=tab", "--hold", "--title", title, "--cwd", cwd, "--"}, argv...)
	output, err := exec.CommandContext(ctx, "kitty", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launch kitty tab: %w: %s", err, string(output))
	}
	return nil
}

// ListWindows returns raw JSON output of active Kitty windows.
func (c *RemoteClient) ListWindows(ctx context.Context) (string, error) {
	cmd := exec.CommandContext(ctx, "kitty", "@", "--to", c.getTarget(), "ls")
	output, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("list kitty windows: %w: %s", err, string(output))
	}
	return string(output), nil
}

// IsAlive checks if the kitty remote control socket is reachable.
func (c *RemoteClient) IsAlive() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, err := c.ListWindows(ctx)
	return err == nil
}
