package ui

import (
	"fmt"
	"io"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/hub"
)

type copiedMsg struct{ what string }

// writeClipboard uses OSC 52, which kitty and most modern terminals accept, even over SSH.
var writeClipboard = func(text string) error {
	out := io.Writer(os.Stdout)
	if tty, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0); err == nil {
		defer tty.Close()
		out = tty
	}
	_, err := io.WriteString(out, ansi.SetSystemClipboard(text))
	return err
}

func copyText(text, what string) tea.Cmd {
	return func() tea.Msg {
		if err := writeClipboard(text); err != nil {
			return fmt.Errorf("copy failed: %w", err)
		}
		return copiedMsg{what}
	}
}

// selectedMessage is the highlighted message, or the latest non-user reply.
func (m DashboardModel) selectedMessage() (hub.ChatMessage, bool) {
	visible := m.visible()
	if m.msgCursor >= 0 && m.msgCursor < len(visible) {
		return visible[m.msgCursor], true
	}
	for i := len(visible) - 1; i >= 0; i-- {
		if !isUserMessage(visible[i]) {
			return visible[i], true
		}
	}
	return hub.ChatMessage{}, false
}

// transcript renders the conversation as Markdown for sharing.
func (m DashboardModel) transcript() string {
	var b strings.Builder
	for _, message := range m.visible() {
		who := "Assistant"
		if message.AgentID != "" {
			who = message.AgentID
		}
		if isUserMessage(message) {
			who = "You"
		}
		fmt.Fprintf(&b, "**%s**\n\n%s\n\n", who, safeText(message.Text))
	}
	return strings.TrimSpace(b.String())
}

func (m *DashboardModel) moveMessage(delta int) {
	n := len(m.visible())
	if n == 0 {
		return
	}
	cursor := m.msgCursor
	if cursor < 0 {
		cursor = n
	}
	cursor = min(n, max(0, cursor+delta))
	if cursor == n {
		cursor = -1
	}
	m.msgCursor, m.reveal = cursor, true
}

// revealSelected scrolls the conversation so the highlighted message is on screen.
func (m *DashboardModel) revealSelected(content string) {
	m.reveal = false
	if m.msgCursor < 0 {
		return
	}
	for index, line := range strings.Split(content, "\n") {
		if strings.Contains(line, "▌") {
			if index < m.viewport.YOffset || index >= m.viewport.YOffset+m.viewport.Height {
				m.viewport.SetYOffset(max(0, index-m.viewport.Height/3))
			}
			return
		}
	}
}
