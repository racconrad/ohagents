package ui

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/hub"
)

func paletteModel(t *testing.T, width, height int) DashboardModel {
	t.Helper()
	agents := officeAgents()
	agents[0].App, agents[0].AvailableModels, agents[0].Model = "claude", []string{"haiku", "sonnet", "opus"}, "sonnet"
	agents[0].Catalog = []config.ModelConfig{{ID: "opus", Tier: "high", Effort: "high", InputCostPerMillion: 15, OutputCostPerMillion: 75}}
	agents[1].App, agents[1].AvailableModels = "codex", []string{"gpt-5", "gpt-5-mini"}
	m := officeModel(t, width, height, agents)
	m.cachedSkills = []hub.Skill{{Name: "brainstorming", Kind: "skill", Description: "Explore ideas before building"}, {Name: "caveman", Kind: "plugin", Description: "Terse answers"}}
	return m
}

func stripped(s string) string { return ansi.Strip(s) }

func TestPaletteRendersEveryGroupAndFitsEverySize(t *testing.T) {
	for _, size := range [][2]int{{60, 15}, {80, 24}, {120, 40}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			m := paletteModel(t, size[0], size[1])
			m.palettePicker()
			for _, query := range []string{"", "mod", "zzzz", strings.Repeat("long query ", 12)} {
				m.picker.filter = query
				view := m.View()
				lines := strings.Split(view, "\n")
				if len(lines) > size[1] {
					t.Fatalf("%d lines in a %d row terminal", len(lines), size[1])
				}
				for _, line := range lines {
					if w := lipgloss.Width(line); w > size[0] {
						t.Fatalf("query %q: line is %d wide, limit %d: %q", query, w, size[0], stripped(line))
					}
				}
				f := m.picker.frame(size[0], m.layout().bodyHeight)
				for _, line := range strings.Split(f.panel, "\n") {
					if w := lipgloss.Width(line); w != f.w {
						t.Fatalf("query %q: panel line is %d wide, panel is %d: %q", query, w, f.w, stripped(line))
					}
				}
			}
		})
	}
}

func TestPaletteLongLabelsAreTruncatedNotWrapped(t *testing.T) {
	for _, width := range []int{60, 80, 120} {
		p := &picker{title: "T", items: []pickItem{
			{label: strings.Repeat("very-long-label-", 12), detail: strings.Repeat("long description ", 20), meta: strings.Repeat("meta", 20), current: true},
			{label: "short", detail: "d", group: "G"},
		}}
		f := p.frame(width, 24)
		if !strings.Contains(stripped(f.panel), "…") {
			t.Fatalf("width %d: no ellipsis in\n%s", width, stripped(f.panel))
		}
		for _, line := range strings.Split(f.panel, "\n") {
			if lipgloss.Width(line) != f.w {
				t.Fatalf("width %d: line %d wide, panel %d: %q", width, lipgloss.Width(line), f.w, stripped(line))
			}
		}
	}
}

func TestPaletteEmptyState(t *testing.T) {
	p := &picker{title: "T", items: []pickItem{{label: "alpha"}}, filter: "zzz"}
	out := stripped(p.frame(80, 24).panel)
	if !strings.Contains(out, `No matches for "zzz"`) || !strings.Contains(out, "0 of 1") {
		t.Fatalf("empty state missing:\n%s", out)
	}
}

func TestPaletteShowsMarkerCountScrollAndFooter(t *testing.T) {
	p := &picker{title: "T"}
	for i := range 30 {
		p.items = append(p.items, pickItem{label: fmt.Sprintf("item-%02d", i), detail: "desc", current: i == 2})
	}
	p.cursor = 20
	out := stripped(p.frame(80, 24).panel)
	for _, want := range []string{"item-20", "↑ ", "↓ ", "Enter select", "Esc close", "● current", "Type to filter"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in\n%s", want, out)
		}
	}
	if !strings.Contains(out, "▸   item-20") {
		t.Fatalf("selected row not marked:\n%s", out)
	}
	p.filter = "item-2"
	if out = stripped(p.frame(80, 24).panel); !strings.Contains(out, "12 of 30") || !strings.Contains(out, "Esc clear") {
		t.Fatalf("filtered header/footer wrong:\n%s", out)
	}
}

func TestPaletteSelectsAndRunsSlashCommandCode(t *testing.T) {
	m := paletteModel(t, 120, 40)
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyCtrlK})
	if m.picker == nil || m.picker.kind != "palette" {
		t.Fatal("Ctrl+K did not open the palette")
	}
	m = typeText(m, "office")
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.picker != nil || !m.office {
		t.Fatalf("office not opened: picker=%v office=%v", m.picker, m.office)
	}
}

func TestPaletteCommandMatchesTypedSlashCommand(t *testing.T) {
	var typed, picked []string
	installActionTransport(t, func(r *http.Request) { picked = append(picked, r.Method+" "+r.URL.Path) })
	m := paletteModel(t, 120, 40)
	_, cmd := m.handleSlashCommand("/tokens")
	cmd()
	typed, picked = picked, nil

	m.palettePicker()
	m.picker.filter = "/tokens"
	m, cmd = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	cmd()
	if len(typed) == 0 || fmt.Sprint(typed) != fmt.Sprint(picked) {
		t.Fatalf("palette sent %v, slash command sent %v", picked, typed)
	}
}

func TestPaletteAgentModelAndSkillItems(t *testing.T) {
	m := paletteModel(t, 120, 40)
	m.palettePicker()
	byValue := map[string]pickItem{}
	for _, item := range m.picker.items {
		byValue[item.value] = item
	}
	if item, ok := byValue["/chat codex"]; !ok || !strings.Contains(item.meta, "working") {
		t.Fatalf("agent item missing role/status: %+v", item)
	}
	if item := byValue["/model sonnet"]; !item.current || item.meta != "claude" {
		t.Fatalf("leader model not marked current: %+v", item)
	}
	if _, ok := byValue["/agent-model codex gpt-5"]; !ok {
		t.Fatal("worker model item missing")
	}
	m.picker.filter = "brain"
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.textInput.Value() != "/brainstorming " {
		t.Fatalf("skill not inserted: %q", m.textInput.Value())
	}
	m.palettePicker()
	m.picker.filter = "codex"
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.focusedChatAgentID != "codex" {
		t.Fatalf("agent not focused: %q", m.focusedChatAgentID)
	}
}

func TestPaletteListedInHelp(t *testing.T) {
	var found bool
	for _, item := range helpPicker().items {
		found = found || item.label == "Ctrl+K" || item.label == "/palette"
	}
	if !found {
		t.Fatal("palette missing from help")
	}
}

func TestPaletteMouseClickAcceptsRowAndWheelMovesCursor(t *testing.T) {
	m := paletteModel(t, 120, 40)
	m.palettePicker()
	wheel := tea.MouseMsg{X: 60, Y: 10, Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress}
	next, _ := m.Update(wheel)
	m = next.(DashboardModel)
	if m.picker.cursor != 1 {
		t.Fatalf("wheel did not move the cursor: %d", m.picker.cursor)
	}
	f := m.picker.frame(m.width, m.layout().bodyHeight)
	row := -1
	for i, l := range f.lines {
		if l.match == 1 {
			row = i
		}
	}
	click := tea.MouseMsg{X: f.x + 6, Y: m.layout().top + f.y + f.rowsTop + row, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}
	next, _ = m.Update(click)
	m = next.(DashboardModel)
	if m.picker != nil || m.focusedChatAgentID != "codex" {
		t.Fatalf("click did not accept the agent row: picker=%v focus=%q", m.picker, m.focusedChatAgentID)
	}
}

func TestAutocompleteUsesFuzzyMatchAndFitsTheBox(t *testing.T) {
	m := paletteModel(t, 80, 30)
	m.textInput.SetValue("/pnc")
	m.maybeShowDropdown()
	if m.dropdown == nil || m.dropdown.items[0].label != "/panic" {
		t.Fatalf("fuzzy autocomplete did not rank /panic first: %+v", m.dropdown)
	}
	view := m.View()
	if !strings.Contains(stripped(view), "▸ /panic") {
		t.Fatalf("selected autocomplete row not marked:\n%s", stripped(view))
	}
	for _, line := range strings.Split(view, "\n") {
		if lipgloss.Width(line) > 80 {
			t.Fatalf("autocomplete overflows: %q", stripped(line))
		}
	}
}
