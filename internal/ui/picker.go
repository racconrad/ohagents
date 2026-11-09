package ui

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
)

type pickItem struct {
	label, detail, value string
	disabled             bool
}

// picker is a modal, filterable list used for models, orchestrators and skills.
type picker struct {
	kind, title, target string
	items               []pickItem
	filter              string
	cursor              int
}

func (p *picker) visible() []pickItem {
	if p.filter == "" {
		return p.items
	}
	var out []pickItem
	words := strings.Fields(strings.ToLower(p.filter))
	for _, item := range p.items {
		haystack := strings.ToLower(item.label + " " + item.detail + " " + item.value)
		matches := true
		for _, w := range words {
			if !strings.Contains(haystack, w) {
				matches = false
				break
			}
		}
		if matches {
			out = append(out, item)
		}
	}
	return out
}

// key returns true when the picker should close; chosen is nil for cancel.
func (p *picker) key(msg tea.KeyMsg) (closed bool, chosen *pickItem) {
	items := p.visible()
	switch msg.Type {
	case tea.KeyEsc, tea.KeyCtrlC:
		return true, nil
	case tea.KeyUp:
		p.cursor = max(0, p.cursor-1)
	case tea.KeyDown:
		p.cursor = min(max(0, len(items)-1), p.cursor+1)
	case tea.KeyEnter:
		if p.cursor < len(items) && !items[p.cursor].disabled {
			return true, &items[p.cursor]
		}
	case tea.KeyBackspace:
		if r := []rune(p.filter); len(r) > 0 {
			p.filter = string(r[:len(r)-1])
		}
		p.cursor = 0
	case tea.KeyRunes, tea.KeySpace:
		p.filter += string(msg.Runes)
		p.cursor = 0
	}
	return false, nil
}

func (p *picker) view(width, height int) string {
	items := p.visible()
	height = min(height, len(p.items)+6)
	rows := max(1, height-6)
	start := max(0, min(p.cursor-rows+1, len(items)-rows))
	if p.cursor < start {
		start = p.cursor
	}
	inner := max(1, width-4)
	lines := []string{muted.Render("filter: ") + p.filter + muted.Render("▏")}
	if len(items) == 0 {
		lines = append(lines, muted.Render("  nothing matches"))
	}
	for i := start; i < min(len(items), start+rows); i++ {
		item := items[i]
		text := padLine("  "+safeText(item.label)+"  "+muted.Render(safeText(item.detail)), inner)
		switch {
		case i == p.cursor:
			text = selected.Render(padLine("> "+safeText(item.label)+"  "+safeText(item.detail), inner))
		case item.disabled:
			text = muted.Render(padLine("  "+safeText(item.label)+"  "+safeText(item.detail), inner))
		}
		lines = append(lines, text)
	}
	lines = append(lines, "", muted.Render("Up/Down move │ Enter select │ Esc cancel │ type to filter"))
	return renderPanel(p.title, strings.Join(lines, "\n"), width, height, true)
}
