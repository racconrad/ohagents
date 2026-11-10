package ui

import (
	"sort"

	tea "github.com/charmbracelet/bubbletea"
)

type pickItem struct {
	label, detail, meta, value, group string
	disabled, current                 bool
}

// pickMatch is a visible item with the rune positions to emphasize in its label and description.
type pickMatch struct {
	item          pickItem
	label, detail []int
}

// picker is a modal palette: a filterable, optionally grouped list of choices.
type picker struct {
	kind, title, target, placeholder string
	items                            []pickItem
	filter                           string
	cursor                           int // index into the visible items
	top                              int // first visible display line; owned by the renderer
	page                             int // rows per page, as last rendered
}

// matches filters and ranks the items. Groups stay together: the group with the best match
// comes first, and inside a group the better matches come first.
func (p *picker) matches() []pickMatch {
	out := make([]pickMatch, 0, len(p.items))
	if p.filter == "" {
		for _, item := range p.items {
			out = append(out, pickMatch{item: item})
		}
		return out
	}
	type scored struct {
		match pickMatch
		score int
	}
	var all []scored
	best := map[string]int{} // a group is ranked by its best match
	for _, item := range p.items {
		if score, label, detail, ok := matchItem(p.filter, item, p.kind != "palette"); ok {
			all = append(all, scored{pickMatch{item, label, detail}, score})
			if b, seen := best[item.group]; !seen || score > b {
				best[item.group] = score
			}
		}
	}
	first := map[string]int{}
	for i, item := range p.items {
		if _, seen := first[item.group]; !seen {
			first[item.group] = i
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		gi, gj := all[i].match.item.group, all[j].match.item.group
		if gi != gj {
			if best[gi] != best[gj] {
				return best[gi] > best[gj]
			}
			return first[gi] < first[gj]
		}
		return all[i].score > all[j].score
	})
	for _, s := range all {
		out = append(out, s.match)
	}
	return out
}

func (p *picker) visible() []pickItem {
	matches := p.matches()
	items := make([]pickItem, len(matches))
	for i, match := range matches {
		items[i] = match.item
	}
	return items
}

// groupStarts lists the index of the first match of each group, in display order.
func groupStarts(matches []pickMatch) []int {
	var starts []int
	for i, match := range matches {
		if i == 0 || match.item.group != matches[i-1].item.group {
			starts = append(starts, i)
		}
	}
	return starts
}

// jumpGroup moves the cursor to the start of the next group, or back to the start of the
// current one and then the previous one.
func (p *picker) jumpGroup(matches []pickMatch, dir int) {
	starts := groupStarts(matches)
	if len(starts) < 2 {
		return
	}
	current := 0
	for i, s := range starts {
		if s <= p.cursor {
			current = i
		}
	}
	if dir < 0 && p.cursor > starts[current] {
		p.cursor = starts[current]
		return
	}
	p.cursor = starts[(current+dir+len(starts))%len(starts)]
}

// key returns true when the picker should close; chosen is nil for cancel.
func (p *picker) key(msg tea.KeyMsg) (closed bool, chosen *pickItem) {
	matches := p.matches()
	last := max(0, len(matches)-1)
	page := max(1, p.page)
	switch msg.Type {
	case tea.KeyEsc:
		if p.filter != "" {
			p.filter, p.cursor, p.top = "", 0, 0
			return false, nil
		}
		return true, nil
	case tea.KeyCtrlC:
		return true, nil
	case tea.KeyUp, tea.KeyCtrlP:
		p.cursor = max(0, p.cursor-1)
	case tea.KeyDown, tea.KeyCtrlN:
		p.cursor = min(last, p.cursor+1)
	case tea.KeyPgUp:
		p.cursor = max(0, p.cursor-page)
	case tea.KeyPgDown:
		p.cursor = min(last, p.cursor+page)
	case tea.KeyHome:
		p.cursor = 0
	case tea.KeyEnd:
		p.cursor = last
	case tea.KeyTab:
		p.jumpGroup(matches, 1)
	case tea.KeyShiftTab:
		p.jumpGroup(matches, -1)
	case tea.KeyEnter:
		if p.cursor < len(matches) && !matches[p.cursor].item.disabled {
			return true, &matches[p.cursor].item
		}
	case tea.KeyBackspace:
		if r := []rune(p.filter); len(r) > 0 {
			p.filter = string(r[:len(r)-1])
		}
		p.cursor, p.top = 0, 0
	case tea.KeyCtrlU:
		p.filter, p.cursor, p.top = "", 0, 0
	case tea.KeyRunes, tea.KeySpace:
		p.filter += string(msg.Runes)
		p.cursor, p.top = 0, 0
	}
	return false, nil
}
