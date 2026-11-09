package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/hub"
)

func TestChatInputWrapHeight(t *testing.T) {
	for _, tt := range []struct {
		name, text string
		height     int
	}{
		{"empty", "", 1},
		{"short", "hello", 1},
		{"wrapped", strings.Repeat("x", 70), 3},
		{"wide characters", strings.Repeat("界", 35), 3},
		{"explicit lines", "first\nsecond\nthird", 3},
		{"wrapped earlier line", strings.Repeat("x", 70) + "\nend", 4},
		{"capped", strings.Repeat("long text ", 60), 5},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := NewDashboardModel("")
			m.sidebarHidden, m.connected = true, true
			m.width, m.height = 40, 24
			m.textInput.SetValue(tt.text)
			m.refreshViews()
			if got := m.textInput.Height(); got != tt.height {
				t.Fatalf("input height = %d, want %d", got, tt.height)
			}
			if m.textInput.Value() != tt.text {
				t.Fatal("resizing changed draft")
			}
			m.textInput.Reset()
			m.refreshViews()
			if m.textInput.Height() != 1 {
				t.Fatal("empty input did not shrink")
			}
		})
	}
}

func TestChatLayoutKeepsPromptAndDropdownVisible(t *testing.T) {
	for _, tt := range []struct {
		name          string
		width, height int
		flow, state   bool
	}{
		{"normal", 100, 28, false, false},
		{"compact", 60, 20, false, false},
		{"flow and status", 100, 28, true, true},
		{"short", 40, 16, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := NewDashboardModel("")
			m.width, m.height, m.isLoaded, m.connected = tt.width, tt.height, true, true
			m.textInput.SetValue("first\nsecond\nPROMPT_END")
			if tt.flow {
				m.flow = []hub.FlowStep{{Agent: "worker", Status: "running"}}
			}
			m.sending = tt.state
			m.dropdown = &autocompleteDropdown{active: true, items: []pickItem{
				{label: "one"}, {label: "two"}, {label: "three"}, {label: "four"}, {label: "five"},
			}}
			m.refreshViews()
			layout := m.layout()
			panel := ansi.Strip(m.chatPanel(layout))
			if !strings.Contains(panel, "PROMPT_END") {
				t.Fatalf("draft clipped:\n%s", panel)
			}
			if !strings.Contains(panel, "one") {
				t.Fatalf("dropdown clipped:\n%s", panel)
			}
			if strings.Index(panel, "one") > strings.Index(panel, "first") {
				t.Fatal("dropdown is not above input")
			}
			if lipgloss.Width(panel) > layout.chatWidth || lipgloss.Height(panel) != layout.bodyHeight {
				t.Fatal("panel does not fit")
			}
			if tt.state && !strings.Contains(panel, "Sending") {
				t.Fatal("status clipped")
			}
			before := m.viewport.Height
			m.dropdown = nil
			m.refreshViews()
			if m.viewport.Height <= before {
				t.Fatal("viewport did not reclaim dropdown space")
			}
		})
	}
}

func TestChatInputResizesOnSameKeyUpdate(t *testing.T) {
	m := NewDashboardModel("")
	m.sidebarHidden, m.connected = true, true
	next, _ := m.Update(tea.WindowSizeMsg{Width: 40, Height: 24})
	m = next.(DashboardModel)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(strings.Repeat("x", 70))})
	m = next.(DashboardModel)
	if strings.Count(ansi.Strip(m.textInput.View()), "x") != 70 {
		t.Fatal("wrapped input is not fully visible after typing")
	}
	if m.textInput.Height() != 3 {
		t.Fatalf("input height after typing = %d", m.textInput.Height())
	}
	next, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	if next.(DashboardModel).textInput.Height() != 1 {
		t.Fatal("input did not reflow on resize")
	}
}

func TestChatInputPreservesCursorOnReflow(t *testing.T) {
	m := NewDashboardModel("")
	m.sidebarHidden, m.connected = true, true
	m.width, m.height = 40, 24
	m.textInput.SetValue("first\n" + strings.Repeat("x", 70) + "\nlast")
	m.textInput.CursorUp()
	m.textInput.SetCursor(20)
	m.refreshViews()
	info := m.textInput.LineInfo()
	if m.textInput.Line() != 1 || info.StartColumn+info.ColumnOffset != 20 {
		t.Fatal("resizing moved the cursor")
	}
	m.width = 100
	m.refreshViews()
	info = m.textInput.LineInfo()
	if m.textInput.Line() != 1 || info.StartColumn+info.ColumnOffset != 20 {
		t.Fatal("reflow moved the cursor")
	}
}

func TestChatInputScrollsBeyondFiveLines(t *testing.T) {
	m := NewDashboardModel("")
	m.sidebarHidden, m.connected = true, true
	next, _ := m.Update(tea.WindowSizeMsg{Width: 40, Height: 24})
	m = next.(DashboardModel)
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(strings.Repeat("x", 200) + "END")})
	m = next.(DashboardModel)
	if m.textInput.Height() != 5 || !strings.Contains(ansi.Strip(m.textInput.View()), "END") {
		t.Fatalf("cursor end is not visible in capped input: height=%d, view=%q", m.textInput.Height(), ansi.Strip(m.textInput.View()))
	}
	next, _ = m.Update(tea.WindowSizeMsg{Width: 100, Height: 24})
	m = next.(DashboardModel)
	if strings.Count(ansi.Strip(m.textInput.View()), "x") != 200 {
		t.Fatal("reflow left input scrolled past its beginning")
	}
}

func TestChatDropdownResizesOnSameKeyUpdate(t *testing.T) {
	m := NewDashboardModel("")
	m.sidebarHidden, m.connected = true, true
	m.agents = []*hub.AgentState{{ID: "one"}, {ID: "two"}}
	next, _ := m.Update(tea.WindowSizeMsg{Width: 60, Height: 20})
	m = next.(DashboardModel)
	height := m.viewport.Height
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("@")})
	m = next.(DashboardModel)
	if m.dropdown == nil || m.viewport.Height != height-5 {
		t.Fatalf("dropdown space was not reserved immediately: dropdown=%+v, height=%d, before=%d", m.dropdown, m.viewport.Height, height)
	}
	next, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(DashboardModel)
	if m.dropdown != nil || m.viewport.Height != height {
		t.Fatal("dismissed dropdown still occupies space")
	}
}
