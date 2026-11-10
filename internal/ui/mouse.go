package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

func (m *DashboardModel) handleMouse(msg tea.MouseMsg) {
	if m.picker != nil || m.form != nil || m.office {
		return
	}
	layout := m.layout()
	if msg.Y < layout.top || msg.Y >= layout.top+layout.bodyHeight {
		return
	}
	sidebar := layout.twoColumns && msg.X <= layout.agentWidth
	if !layout.twoColumns {
		sidebar = m.sidebarFocused
	}
	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		delta := 3
		if msg.Button == tea.MouseButtonWheelUp {
			delta = -3
		}
		target := &m.viewport
		if sidebar {
			target = &m.details
		}
		if delta < 0 {
			target.LineUp(-delta)
		} else {
			target.LineDown(delta)
		}
		return
	}
	if msg.Button != tea.MouseButtonLeft || msg.Action != tea.MouseActionPress {
		return
	}
	m.sidebarFocused = sidebar
	if !sidebar {
		m.textInput.Focus()
		return
	}
	m.textInput.Blur()
	if top, bottom := m.sidebarHeights(layout); bottom > 0 {
		if msg.Y >= layout.top+top {
			row := msg.Y - layout.top - top - 2
			if !m.projectView() {
				row--
				m.setView(viewTasks)
			}
			if row >= 0 && row < m.visibleRows()*2 {
				m.selectRow(m.listStart + row/2)
			}
			return
		}
		if m.projectView() {
			m.setView(viewAgents)
			m.resize()
		}
	}
	row := msg.Y - layout.top - 1 - strings.Count(m.tabs(), "\n") - 1
	if m.cancelTaskID != "" && m.indicatorMode() {
		row--
	}
	rowHeight := 2
	if layout.compact {
		row = msg.Y - layout.top - 2
		rowHeight = 1
	}
	if row >= 0 && row < m.visibleRows()*rowHeight {
		if index := m.listStart + row/rowHeight; index < m.rowCount() {
			m.selectRow(index)
		}
	}
}
