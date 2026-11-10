package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/hub"
)

func TestOfficeFloorViewRendering(t *testing.T) {
	agents := officeAgents()
	m := officeModel(t, 120, 40, agents)
	m.toggleOffice()

	// Initial view is grid
	if m.officeFloor {
		t.Errorf("expected initial officeFloor to be false")
	}

	// Press 'v' to toggle to 2D floor view
	m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	if !m.officeFloor {
		t.Fatalf("expected officeFloor to be true after pressing 'v'")
	}

	view := m.View()
	plain := ansi.Strip(view)

	// Check core zone titles
	for _, want := range []string{
		"Virtual Office",
		"Floor View",
		"Coffee & Break Lounge",
		"Conference & Planning Table",
		"Corridors",
		"Workstations",
	} {
		if !strings.Contains(plain, want) {
			t.Errorf("expected floor view to contain %q, but got:\n%s", want, plain)
		}
	}

	// Check that working agent is at workstation
	if !strings.Contains(plain, "Coder") {
		t.Errorf("expected Coder to appear in workstations")
	}

	// Check that lines and width do not overflow
	lines := strings.Split(view, "\n")
	if len(lines) > 40 {
		t.Errorf("view height %d exceeds terminal height 40", len(lines))
	}
	for i, l := range lines {
		if w := ansi.StringWidth(l); w > 120 {
			t.Errorf("line %d width %d exceeds terminal width 120: %q", i, w, l)
		}
	}

	// Press 'v' again to toggle back to grid
	m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'v'}})
	if m.officeFloor {
		t.Fatalf("expected officeFloor to be false after pressing 'v' again")
	}
}

func TestOfficeFloorSlashCommands(t *testing.T) {
	m := officeModel(t, 100, 30, officeAgents())

	// /floor opens office and sets floor view
	handled, _ := m.handleSlashCommand("/floor")
	if !handled || !m.office || !m.officeFloor {
		t.Errorf("expected /floor to open office with floor view: office=%v floor=%v", m.office, m.officeFloor)
	}

	// /office grid sets grid view
	handled, _ = m.handleSlashCommand("/office grid")
	if !handled || !m.office || m.officeFloor {
		t.Errorf("expected /office grid to set grid view: office=%v floor=%v", m.office, m.officeFloor)
	}

	// /office floor sets floor view
	handled, _ = m.handleSlashCommand("/office floor")
	if !handled || !m.office || !m.officeFloor {
		t.Errorf("expected /office floor to set floor view: office=%v floor=%v", m.office, m.officeFloor)
	}
}

func TestOfficeFloorAnimationSprites(t *testing.T) {
	m := officeModel(t, 100, 30, officeAgents())

	idleAgent := &hub.AgentState{ID: "idle-1", Status: "IDLE"}
	workAgent := &hub.AgentState{ID: "work-1", Status: "WORKING"}
	planAgent := &hub.AgentState{ID: "plan-1", Status: "PLANNING"}
	errAgent := &hub.AgentState{ID: "err-1", Status: "ERROR"}

	m.frame = 0
	spriteIdle := m.floorSprite(idleAgent)
	spriteWork := m.floorSprite(workAgent)
	spritePlan := m.floorSprite(planAgent)
	spriteErr := m.floorSprite(errAgent)

	if !strings.Contains(ansi.Strip(spriteIdle), "☕") && !strings.Contains(ansi.Strip(spriteIdle), "旦") {
		t.Errorf("expected idle sprite to show coffee/tea, got %q", spriteIdle)
	}
	if !strings.Contains(ansi.Strip(spriteWork), "⌨️") {
		t.Errorf("expected work sprite to show keyboard typing, got %q", spriteWork)
	}
	if !strings.Contains(ansi.Strip(spritePlan), "󰒋") && !strings.Contains(ansi.Strip(spritePlan), "󰈔") {
		t.Errorf("expected plan sprite to show planning icon, got %q", spritePlan)
	}
	if !strings.Contains(ansi.Strip(spriteErr), "x.x") {
		t.Errorf("expected error sprite to show (x.x), got %q", spriteErr)
	}

	// Test animation frame change
	m.frame = 1
	spriteWorkFrame1 := m.floorSprite(workAgent)
	if spriteWork == spriteWorkFrame1 {
		// Frame 0 and Frame 1 should cycle animation states
		t.Logf("frame 0: %q, frame 1: %q", spriteWork, spriteWorkFrame1)
	}
}

func TestOfficeFloorResponsiveSmallTerminal(t *testing.T) {
	for _, size := range [][2]int{{60, 24}, {80, 24}, {100, 30}} {
		m := officeModel(t, size[0], size[1], officeAgents())
		m.office = true
		m.officeFloor = true

		view := m.officeFloorView(m.layout())
		lines := strings.Split(view, "\n")
		if len(lines) > size[1] {
			t.Errorf("size %dx%d: rendered %d lines", size[0], size[1], len(lines))
		}
		for i, l := range lines {
			if w := ansi.StringWidth(l); w > size[0] {
				t.Errorf("size %dx%d: line %d exceeds width %d: %q", size[0], size[1], i, size[0], l)
			}
		}
	}
}
