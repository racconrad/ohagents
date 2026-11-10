package ui

import tea "github.com/charmbracelet/bubbletea"

// pickerMouse scrolls the open picker with the wheel and accepts the row that is clicked.
func (m *DashboardModel) pickerMouse(msg tea.MouseMsg) tea.Cmd {
	p := m.picker
	switch {
	case msg.Button == tea.MouseButtonWheelUp:
		p.cursor = max(0, p.cursor-1)
	case msg.Button == tea.MouseButtonWheelDown:
		p.cursor++ // clamped when the frame is drawn
	case msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress:
		layout := m.layout()
		f := p.frame(m.width, layout.bodyHeight)
		row, col := msg.Y-layout.top-f.y-f.rowsTop, msg.X-f.x
		if row < 0 || row >= len(f.lines) || col < 0 || col >= f.w || f.lines[row].match < 0 {
			return nil
		}
		p.cursor = f.lines[row].match
		return m.pickerDone(p.key(tea.KeyMsg{Type: tea.KeyEnter}))
	}
	return nil
}
