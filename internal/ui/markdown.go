package ui

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

var (
	headingRe   = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	bulletRe    = regexp.MustCompile(`^(\s*)[-*+]\s+(.*)$`)
	ruleRe      = regexp.MustCompile(`^\s*(-{3,}|\*{3,})\s*$`)
	cellRuleRe  = regexp.MustCompile(`^:?-{2,}:?$`)
	inlineRe    = regexp.MustCompile(`\[([^\]\n]+)\]\(([^)\n]+)\)|\*\*([^*\n]+)\*\*|` + "`([^`\\n]+)`" + `|((?:\./|\.\./|~/|/)[\w./-]+(?::\d+)?|[\w.-]+(?:/[\w.-]+)*\.(?:go|md|ya?ml|json|toml|tsx?|js|py|rs|sh|txt)(?::\d+)?)`)
	fileBadgeRe = regexp.MustCompile(`\[(imagen|image|archivo|file):\s*([^\]]+)\]`)
	mdLinkRe    = regexp.MustCompile(`\[([^\]\n]+)\]\([^)\n]+\)`)
	pathStyle   = lipgloss.NewStyle().Underline(true).Foreground(lipgloss.AdaptiveColor{Light: "#0369A1", Dark: "#7DD3FC"})
	codeStyle   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#9A3412", Dark: "#FDBA74"})
	imageBadge  = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#7C3AED", Dark: "#C084FC"}).Bold(true)
	fileBadge   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#0284C7", Dark: "#38BDF8"}).Bold(true)
)

func formatFileBadges(line, root string) string {
	if !fileBadgeRe.MatchString(line) {
		return line
	}
	return fileBadgeRe.ReplaceAllStringFunc(line, func(match string) string {
		sub := fileBadgeRe.FindStringSubmatch(match)
		if len(sub) < 3 {
			return match
		}
		kind := strings.ToLower(sub[1])
		target := strings.TrimSpace(sub[2])
		styledTarget := link(target, root)
		if kind == "imagen" || kind == "image" {
			return imageBadge.Render("󰋩 [imagen: ") + styledTarget + imageBadge.Render("]")
		}
		return fileBadge.Render("󰈔 [archivo: ") + styledTarget + fileBadge.Render("]")
	})
}

// renderMarkdown formats already-sanitized text; root resolves relative file links.
func renderMarkdown(text string, width int, root string) string {
	text = formatFileBadges(text, root)
	var out []string
	lines := strings.Split(text, "\n")
	inFence := false
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "```"):
			inFence = !inFence
			if inFence {
				lang := strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
				tag := ""
				if lang != "" {
					tag = " " + accent.Bold(true).Render(lang) + " "
				}
				out = append(out, muted.Render("  ╭──"+tag+strings.Repeat("─", max(2, min(width-8-len(lang), 26)))))
			} else {
				out = append(out, muted.Render("  ╰"+strings.Repeat("─", max(4, min(width-6, 30)))))
			}
		case inFence:
			out = append(out, muted.Render("  │ ")+codeStyle.Render(line))
		case strings.HasPrefix(trimmed, "|") && i+1 < len(lines) && isTableRule(lines[i+1]):
			j := i
			for j < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[j]), "|") {
				j++
			}
			out = append(out, renderTable(lines[i:j], width)...)
			i = j - 1
		case headingRe.MatchString(line):
			out = append(out, heading.Render(inline(headingRe.FindStringSubmatch(line)[2], root)))
		case ruleRe.MatchString(line):
			out = append(out, muted.Render(strings.Repeat("─", max(1, min(width, 40)))))
		case strings.HasPrefix(trimmed, ">"):
			out = append(out, ansi.Wrap(muted.Render("▎ ")+inline(strings.TrimSpace(strings.TrimPrefix(trimmed, ">")), root), width, ""))
		case bulletRe.MatchString(line):
			m := bulletRe.FindStringSubmatch(line)
			out = append(out, ansi.Wrap(m[1]+"• "+inline(m[2], root), width, ""))
		default:
			if trimmed == "" {
				out = append(out, "")
			} else {
				out = append(out, ansi.Wrap(inline(line, root), width, ""))
			}
		}
	}
	return strings.Join(out, "\n")
}

func isTableRule(line string) bool {
	cells := splitRow(line)
	if len(cells) == 0 || !strings.HasPrefix(strings.TrimSpace(line), "|") {
		return false
	}
	for _, c := range cells {
		if !cellRuleRe.MatchString(c) {
			return false
		}
	}
	return true
}

func splitRow(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimSuffix(strings.TrimPrefix(line, "|"), "|")
	cells := strings.Split(line, "|")
	for i := range cells {
		cells[i] = strings.TrimSpace(cells[i])
	}
	return cells
}

func plain(cell string) string {
	cell = mdLinkRe.ReplaceAllString(cell, "$1")
	return strings.NewReplacer("**", "", "`", "").Replace(cell)
}

func renderTable(rows []string, width int) []string {
	var table [][]string
	for _, row := range rows {
		if !isTableRule(row) {
			table = append(table, splitRow(row))
		}
	}
	cols := 0
	for _, r := range table {
		cols = max(cols, len(r))
	}
	widths := make([]int, cols)
	for _, r := range table {
		for c, cell := range r {
			widths[c] = max(widths[c], ansi.StringWidth(plain(cell)))
		}
	}
	overhead := 3*cols + 1
	for sum(widths)+overhead > width {
		widest := 0
		for c := range widths {
			if widths[c] > widths[widest] {
				widest = c
			}
		}
		if widths[widest] <= 4 {
			break
		}
		widths[widest]--
	}
	rule := func(l, m, r string) string {
		parts := make([]string, cols)
		for c, w := range widths {
			parts[c] = strings.Repeat("─", w+2)
		}
		return muted.Render(l + strings.Join(parts, m) + r)
	}
	out := []string{rule("┌", "┬", "┐")}
	for i, r := range table {
		cells := make([]string, cols)
		for c := range cells {
			cell := ""
			if c < len(r) {
				cell = plain(r[c])
			}
			cell = padLine(ansi.Truncate(cell, widths[c], "…"), widths[c])
			if i == 0 {
				cell = heading.Render(cell)
			}
			cells[c] = " " + cell + " "
		}
		sep := muted.Render("│")
		out = append(out, sep+strings.Join(cells, sep)+sep)
		if i == 0 && len(table) > 1 {
			out = append(out, rule("├", "┼", "┤"))
		}
	}
	return append(out, rule("└", "┴", "┘"))
}

func sum(values []int) int {
	total := 0
	for _, v := range values {
		total += v
	}
	return total
}

// inline styles markdown links, bold, code and file paths in one pass so styled output is never re-scanned.
func inline(text, root string) string {
	var b strings.Builder
	last := 0
	for _, loc := range inlineRe.FindAllStringSubmatchIndex(text, -1) {
		start, end := loc[0], loc[1]
		b.WriteString(text[last:start])
		last = end
		switch {
		case loc[2] >= 0 && loc[4] >= 0:
			label := text[loc[2]:loc[3]]
			target := text[loc[4]:loc[5]]
			b.WriteString(renderLink(label, target, root))
		case loc[6] >= 0:
			b.WriteString(lipgloss.NewStyle().Bold(true).Render(text[loc[6]:loc[7]]))
		case loc[8] >= 0:
			code := text[loc[8]:loc[9]]
			if looksLikePath(code) {
				b.WriteString(link(code, root))
			} else {
				b.WriteString(codeStyle.Render(code))
			}
		default:
			if start > 0 && (text[start-1] == ':' || text[start-1] == '/' || isWordByte(text[start-1])) {
				b.WriteString(text[start:end]) // part of a URL or a longer word
			} else {
				b.WriteString(link(text[start:end], root))
			}
		}
	}
	b.WriteString(text[last:])
	return b.String()
}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func looksLikePath(s string) bool {
	loc := inlineRe.FindStringSubmatchIndex(s)
	return loc != nil && loc[0] == 0 && loc[1] == len(s) && loc[10] >= 0
}

func renderLink(label, target, root string) string {
	cleanLabel := strings.Trim(label, "`")
	styled := pathStyle.Render(cleanLabel)
	if lipgloss.ColorProfile() == termenv.Ascii {
		return styled
	}
	href := target
	if strings.HasPrefix(target, "file://") || strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
		return ansi.SetHyperlink(href) + styled + ansi.ResetHyperlink()
	}
	file := target
	anchor := ""
	if i := strings.Index(file, "#"); i >= 0 {
		anchor = file[i:]
		file = file[:i]
	} else if i := strings.LastIndex(file, ":"); i > 0 {
		anchor = file[i:]
		file = file[:i]
	}
	if strings.HasPrefix(file, "~/") || (!filepath.IsAbs(file) && root == "") {
		return styled
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(root, file)
	}
	href = "file://" + file + anchor
	return ansi.SetHyperlink(href) + styled + ansi.ResetHyperlink()
}

func link(target, root string) string {
	return renderLink(target, target, root)
}
