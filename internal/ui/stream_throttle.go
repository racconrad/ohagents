package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	cheapRefresh     = 2 * time.Millisecond // below this, every token is rendered as it arrives
	refreshCostRatio = 8                    // after a refresh that took c, wait up to 8c, so rendering uses at most ~1/9 of the time
	maxStreamDelay   = 500 * time.Millisecond
)

type streamFlushMsg struct{}

// recordRefresh remembers how long the last refresh took so a token burst cannot saturate the UI loop.
func (c *viewCache) recordRefresh(start time.Time) {
	if c != nil {
		c.lastAt, c.lastCost = time.Now(), time.Since(start)
	}
}

// deferStreamRefresh reports whether this token's refresh must wait; the returned command renders the
// tokens that piled up in the meantime. Short conversations are never deferred.
func (m *DashboardModel) deferStreamRefresh() (tea.Cmd, bool) {
	c := m.cache
	if c == nil || c.lastCost < cheapRefresh {
		return nil, false
	}
	wait := min(refreshCostRatio*c.lastCost, maxStreamDelay) - time.Since(c.lastAt)
	if wait <= 0 {
		return nil, false
	}
	if m.flushPending {
		return nil, true
	}
	m.flushPending = true
	return tea.Tick(wait, func(time.Time) tea.Msg { return streamFlushMsg{} }), true
}
