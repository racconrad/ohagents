package ui

import (
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
)

// inputRows counts the wrapped rows the draft needs at this width, capped at 5. Measuring needs a scratch
// textarea, so the result is remembered until the draft or width changes.
func (m *DashboardModel) inputRows(width int) int {
	key := inputRowsKey{m.textInput.Value(), width, m.textInput.Prompt}
	if c := m.cache; c != nil && c.rowsOK && c.rowsKey == key {
		return c.rows
	}
	input := textarea.New()
	input.Prompt, input.ShowLineNumbers = m.textInput.Prompt, false
	input.CharLimit = m.textInput.CharLimit
	input.SetWidth(width)
	rows := 0
	for _, line := range strings.Split(key.value, "\n") {
		input.SetValue(line)
		rows += input.LineInfo().Height
		if rows >= 5 {
			break
		}
	}
	if m.cache != nil {
		m.cache.rows, m.cache.rowsKey, m.cache.rowsOK = rows, key, true
	}
	return rows
}
