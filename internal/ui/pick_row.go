package ui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// rowStyle carries the three looks a row needs. The selected row also differs in text
// (marker, underlined matches), so the selection never relies on color alone.
type rowStyle struct{ base, dim, hl lipgloss.Style }

var (
	rowNormal   = rowStyle{base: lipgloss.NewStyle(), dim: muted, hl: active.Bold(true).Underline(true)}
	rowSelected = rowStyle{base: selected, dim: selected.Bold(false), hl: selected.Underline(true)}
	rowDisabled = rowStyle{base: muted, dim: muted, hl: muted.Bold(true)}
)

// spans renders text with the runes at pos emphasized.
func spans(text string, pos []int, base, hl lipgloss.Style) string {
	if len(pos) == 0 {
		return base.Render(text)
	}
	marked := make(map[int]bool, len(pos))
	for _, p := range pos {
		marked[p] = true
	}
	var out, run strings.Builder
	runMarked := false
	flush := func() {
		if run.Len() == 0 {
			return
		}
		if runMarked {
			out.WriteString(hl.Render(run.String()))
		} else {
			out.WriteString(base.Render(run.String()))
		}
		run.Reset()
	}
	for i, r := range []rune(text) {
		if marked[i] != runMarked {
			flush()
			runMarked = marked[i]
		}
		run.WriteRune(r)
	}
	flush()
	return out.String()
}

// pickRow draws one result: marker, label, a description column shared by all rows, and
// right-aligned meta. Exactly iw cells wide.
func pickRow(m pickMatch, sel, showCurrent bool, iw, labelCol int) string {
	st := rowNormal
	switch {
	case sel:
		st = rowSelected
	case m.item.disabled:
		st = rowDisabled
	}
	prefix := "  "
	if sel {
		prefix = "▸ "
	}
	if showCurrent && m.item.current {
		prefix += "● "
	} else if showCurrent {
		prefix += "  "
	}
	label, detail, meta := oneLine(m.item.label), oneLine(m.item.detail), oneLine(m.item.meta)
	avail := iw - ansi.StringWidth(prefix)
	metaW := 0
	if meta != "" {
		metaW = min(ansi.StringWidth(meta), avail/3)
		avail -= metaW + 2
	}
	avail = max(1, avail)
	labelW := min(ansi.StringWidth(label), labelCol, avail)
	if ansi.StringWidth(label) > labelW {
		label = ansi.Truncate(label, labelW, "…")
	}
	left := st.base.Render(prefix) + spans(label, m.label, st.base, st.hl)
	if detailW := avail - labelCol - 2; detail != "" && detailW >= 4 {
		left += st.base.Render(strings.Repeat(" ", max(2, labelCol-labelW+2)))
		left += spans(ansi.Truncate(detail, detailW, "…"), m.detail, st.dim, st.hl)
	}
	left = ansi.Truncate(left, iw, "")
	right := ""
	if metaW > 0 {
		meta = ansi.Truncate(meta, metaW, "…")
		right = st.base.Render("  ") + st.dim.Render(strings.Repeat(" ", metaW-ansi.StringWidth(meta))+meta)
	}
	fill := max(0, iw-ansi.StringWidth(left)-ansi.StringWidth(right))
	return left + st.base.Render(strings.Repeat(" ", fill)) + right
}

// labelColumn is the width shared by all labels so descriptions line up, capped so a long
// label cannot push the description out of its row.
func labelColumn(matches []pickMatch, iw int, showCurrent bool) int {
	widest, anyDetail := 0, false
	for _, m := range matches {
		widest = max(widest, ansi.StringWidth(oneLine(m.item.label)))
		anyDetail = anyDetail || m.item.detail != ""
	}
	room := iw - 2
	if showCurrent {
		room -= 2
	}
	if anyDetail {
		room = room * 3 / 5
	}
	return max(1, min(widest, room))
}
