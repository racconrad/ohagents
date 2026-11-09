package main

import (
	"fmt"
	"io"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// providerStyle gives a panel the look of the CLI it mirrors: its bullet, wording and accent colour.
type providerStyle struct {
	accent lipgloss.Style
	bullet string
}

var providerStyles = map[string]providerStyle{
	"claude": {lipgloss.NewStyle().Foreground(lipgloss.Color("#D97757")), "●"},
	"codex":  {lipgloss.NewStyle().Foreground(lipgloss.Color("#9CA3AF")), "•"},
	"agy":    {lipgloss.NewStyle().Foreground(lipgloss.Color("#8AB4F8")), "✦"},
}

// styleLine rewrites one progress line (skill, mcp, tool, shell command) in the provider's own wording.
func styleLine(app, line string) string {
	st, ok := providerStyles[strings.ToLower(app)]
	if !ok {
		return line
	}
	dim := lipgloss.NewStyle().Faint(true)
	kind, rest, _ := strings.Cut(line, " ")
	switch {
	case strings.HasPrefix(line, "loaded: "):
		return dim.Render("✻ " + line)
	case kind == "skill" && app == "claude":
		return st.accent.Render(st.bullet) + " " + lipgloss.NewStyle().Bold(true).Render("Skill") + dim.Render("("+rest+")")
	case kind == "mcp" && app == "codex":
		return st.accent.Render(st.bullet) + " " + lipgloss.NewStyle().Bold(true).Render("Called") + " " + rest
	case kind == "mcp":
		return st.accent.Render(st.bullet) + " " + rest + dim.Render(" (MCP)")
	case kind == "skill":
		return st.accent.Render(st.bullet) + " skill " + rest
	case kind == "tool":
		return st.accent.Render(st.bullet) + " " + lipgloss.NewStyle().Bold(true).Render(strings.Fields(rest + " ")[0]) + " " + dim.Render(strings.TrimSpace(strings.TrimPrefix(rest, strings.Fields(rest + " ")[0])))
	case kind == "$":
		return st.accent.Render(st.bullet) + " " + lipgloss.NewStyle().Bold(true).Render("Ran") + " " + rest
	}
	return line
}

// styleWriter styles whole lines on their way to the panel. App is set once the hub reports the agent's provider.
type styleWriter struct {
	w       io.Writer
	app     string
	pending string
	rich    bool // draw the provider-styled panel; false keeps the plain log
	width   int
}

func (s *styleWriter) Write(p []byte) (int, error) {
	s.pending += string(p)
	for {
		i := strings.IndexByte(s.pending, '\n')
		if i < 0 {
			return len(p), nil
		}
		line := s.pending[:i]
		s.pending = s.pending[i+1:]
		if _, err := io.WriteString(s.w, styleLine(s.app, line)+"\n"); err != nil {
			return len(p), err
		}
	}
}

// Flush writes a trailing line that has no newline yet.
func (s *styleWriter) Flush() {
	if s.pending != "" {
		_, _ = io.WriteString(s.w, styleLine(s.app, s.pending))
		s.pending = ""
	}
}

var providerTitles = map[string]string{"claude": "CLAUDE CODE", "codex": "CODEX", "agy": "ANTIGRAVITY"}

// richOf returns the writer when the panel should be drawn with the provider's look.
func richOf(out io.Writer) *styleWriter {
	if s, ok := out.(*styleWriter); ok && s.rich {
		return s
	}
	return nil
}

func (s *styleWriter) accent() lipgloss.Style {
	if st, ok := providerStyles[strings.ToLower(s.app)]; ok {
		return st.accent
	}
	return lipgloss.NewStyle()
}

func (s *styleWriter) wrap(text string, indent int) []string {
	width := max(20, s.width-indent)
	return strings.Split(ansi.Wrap(strings.TrimRight(text, "\n"), width, ""), "\n")
}

func (s *styleWriter) printf(format string, args ...any) {
	s.Flush()
	_, _ = fmt.Fprintf(s.w, format, args...)
}

// agentBar is the panel title: provider, agent name and state, plus how to reach the original CLI.
func (s *styleWriter) agentBar(name, signature string) {
	title := providerTitles[strings.ToLower(s.app)]
	if title == "" {
		title = strings.ToUpper(s.app)
	}
	dim := lipgloss.NewStyle().Faint(true)
	rule := dim.Render(strings.Repeat("─", max(10, s.width)))
	s.printf("\n%s\n%s\n%s\n%s\n", s.accent().Bold(true).Render("▌ "+title+" · "+name), dim.Render("  "+signature), dim.Render("  press o to open the original CLI here; exit it to come back"), rule)
}

func (s *styleWriter) taskHeader(id, status, model, task string) {
	a := s.accent()
	s.printf("\n%s\n", a.Bold(true).Render("╭─ "+id+" · "+status+" · "+model))
	for _, line := range s.wrap(task, 2) {
		s.printf("%s %s\n", a.Render("│"), lipgloss.NewStyle().Bold(true).Render(line))
	}
}

func (s *styleWriter) result(text string) {
	a := s.accent()
	s.printf("%s\n", a.Bold(true).Render("╰─ Result"))
	for _, line := range s.wrap(text, 2) {
		s.printf("  %s\n", line)
	}
}

func (s *styleWriter) failure(text string) {
	s.printf("%s\n", lipgloss.NewStyle().Foreground(lipgloss.Color("#F87171")).Bold(true).Render("✗ Error: "+text))
}

func (s *styleWriter) note(symbol, text string) {
	s.printf("%s\n", lipgloss.NewStyle().Faint(true).Render(symbol+" "+text))
}
