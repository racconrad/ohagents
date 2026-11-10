package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const (
	paletteMaxWidth = 90
	paletteMaxRows  = 12
	roomyHeight     = 18 // below this the panel drops its vertical padding and top margin
)

// pickLine is one display line of the result area: a group header, a message or a result.
type pickLine struct {
	text  string
	match int // index into the matches, -1 when the line is not a result
}

// pickFrame is a rendered palette and where it sits in the body, so clicks can be mapped back.
type pickFrame struct {
	panel         string
	x, y, w       int
	rowsTop, rows int
	lines         []pickLine // the visible result lines
}

func (p *picker) displayLines(matches []pickMatch, iw int, roomy bool) []pickLine {
	if len(matches) == 0 {
		msg := "Nothing to show"
		if p.filter != "" {
			msg = fmt.Sprintf("No matches for %q", ansi.Truncate(p.filter, max(1, iw-16), "…"))
		}
		hint := "Check the spelling or try fewer letters"
		if p.filter == "" {
			hint = "Esc closes this window"
		}
		return []pickLine{{heading.Render(msg), -1}, {muted.Render(hint), -1}}
	}
	showCurrent := false
	for _, m := range matches {
		showCurrent = showCurrent || m.item.current
	}
	col := labelColumn(matches, iw, showCurrent)
	var lines []pickLine
	for i, m := range matches {
		if m.item.group != "" && (i == 0 || m.item.group != matches[i-1].item.group) {
			if i > 0 && roomy {
				lines = append(lines, pickLine{"", -1})
			}
			lines = append(lines, pickLine{muted.Bold(true).Render(ansi.Truncate(oneLine(m.item.group), iw, "…")), -1})
		}
		lines = append(lines, pickLine{pickRow(m, i == p.cursor, showCurrent, iw, col), i})
	}
	return lines
}

// rule is a divider; label, when set, rides at its right end ("↓ 4 more").
func rule(iw int, label string) string {
	if label == "" {
		return muted.Render(strings.Repeat("─", iw))
	}
	return muted.Render(strings.Repeat("─", max(0, iw-ansi.StringWidth(label)-1)) + " " + label)
}

func (p *picker) searchLine(iw int) string {
	text := p.filter
	if w := ansi.StringWidth(text); w > iw-4 {
		text = "…" + ansi.TruncateLeft(text, w-(iw-5), "")
	}
	line := active.Render("❯ ") + text + active.Render("▏")
	if p.filter == "" {
		placeholder := p.placeholder
		if placeholder == "" {
			placeholder = "Type to filter"
		}
		line += muted.Render(" " + ansi.Truncate(placeholder, max(1, iw-5), "…"))
	}
	return line
}

func (p *picker) footer(iw int, hasCurrent, groups bool) string {
	esc := "close"
	if p.filter != "" {
		esc = "clear"
	}
	move, enter, tab, escape := [2]string{"↑↓", "move"}, [2]string{"Enter", "select"}, [2]string{"Tab", "group"}, [2]string{"Esc", esc}
	options := [][][2]string{{move, enter, tab, escape}, {move, enter, escape}, {enter, escape}}
	if !groups {
		options = options[1:]
	}
	left := ""
	for _, hints := range options {
		parts := make([]string, len(hints))
		for i, h := range hints {
			parts[i] = heading.Render(h[0]) + " " + muted.Render(h[1])
		}
		if left = strings.Join(parts, "  "); ansi.StringWidth(left) <= iw {
			break
		}
	}
	legend := ""
	if hasCurrent {
		legend = muted.Render("● current")
	}
	if ansi.StringWidth(left)+ansi.StringWidth(legend)+2 > iw {
		legend = ""
	}
	return joinEnds(left, legend, iw)
}

// frame lays the palette out for a body of the given size and draws it.
func (p *picker) frame(bodyW, bodyH int) pickFrame {
	matches := p.matches()
	p.cursor = max(0, min(p.cursor, len(matches)-1))
	w := min(bodyW, min(paletteMaxWidth, max(24, bodyW-4)))
	iw := max(1, w-6)
	roomy := bodyH >= roomyHeight
	lines := p.displayLines(matches, iw, roomy)

	pad := 0
	if roomy {
		pad = 1
	}
	fixed := 2 + 2*pad + 5 // border, padding, title, search, two rules, footer
	capacity := max(1, min(paletteMaxRows, bodyH-fixed-pad))
	rows := min(capacity, len(lines))
	p.page = rows

	cl := 0
	for i, l := range lines {
		if l.match == p.cursor {
			cl = i
		}
	}
	if cl < p.top {
		p.top = cl
	}
	if cl >= p.top+rows {
		p.top = cl - rows + 1
	}
	if cl == p.top && cl > 0 && lines[cl-1].match < 0 && lines[cl-1].text != "" {
		p.top-- // keep the group header with its first row
	}
	p.top = max(0, min(p.top, len(lines)-rows))
	visible := lines[p.top : p.top+rows]
	above, below := 0, 0
	for i, l := range lines {
		if l.match >= 0 && i < p.top {
			above++
		} else if l.match >= 0 && i >= p.top+rows {
			below++
		}
	}
	moreAbove, moreBelow := "", ""
	if above > 0 {
		moreAbove = fmt.Sprintf("↑ %d more", above)
	}
	if below > 0 {
		moreBelow = fmt.Sprintf("↓ %d more", below)
	}

	count := fmt.Sprintf("%d", len(p.items))
	if p.filter != "" {
		count = fmt.Sprintf("%d of %d", len(matches), len(p.items))
	}
	title := joinEnds(heading.Render(oneLine(p.title)), muted.Render(count), iw)

	groups := len(groupStarts(matches)) > 1
	hasCurrent := false
	for _, m := range matches {
		hasCurrent = hasCurrent || m.item.current
	}

	border := active
	wrap := func(s string) string {
		return border.Render("│") + "  " + padLine(s, iw) + "  " + border.Render("│")
	}
	out := []string{border.Render("╭" + strings.Repeat("─", w-2) + "╮")}
	for range pad {
		out = append(out, wrap(""))
	}
	out = append(out, wrap(title), wrap(p.searchLine(iw)), wrap(rule(iw, moreAbove)))
	rowsTop := len(out)
	for _, l := range visible {
		out = append(out, wrap(l.text))
	}
	out = append(out, wrap(rule(iw, moreBelow)), wrap(p.footer(iw, hasCurrent, groups)))
	for range pad {
		out = append(out, wrap(""))
	}
	out = append(out, border.Render("╰"+strings.Repeat("─", w-2)+"╯"))

	y := 0
	if roomy {
		y = 1
	}
	return pickFrame{panel: strings.Join(out, "\n"), x: (bodyW - w) / 2, y: y, w: w, rowsTop: rowsTop, rows: rows, lines: visible}
}

// overlay floats the palette over body. The body is dimmed to plain muted text so the panel
// stands out without needing a second color.
func (p *picker) overlay(body string, width, height int) string {
	f := p.frame(width, height)
	bg := strings.Split(body, "\n")
	panel := strings.Split(f.panel, "\n")
	out := make([]string, height)
	for r := range out {
		line := ""
		if r < len(bg) {
			line = ansi.Strip(bg[r])
		}
		line = padLine(line, width)
		if i := r - f.y; i >= 0 && i < len(panel) {
			out[r] = dim(ansi.Truncate(line, f.x, "")) + panel[i] + dim(ansi.TruncateLeft(line, f.x+f.w, ""))
		} else {
			out[r] = dim(line)
		}
	}
	return strings.Join(out, "\n")
}

func dim(s string) string {
	if s == "" {
		return s
	}
	return muted.Render(s)
}
