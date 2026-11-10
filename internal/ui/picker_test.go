package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func groupedPicker() *picker {
	return &picker{title: "T", items: []pickItem{
		{label: "alpha", group: "One"}, {label: "beta", group: "One"},
		{label: "gamma", group: "Two"}, {label: "delta", group: "Two"}, {label: "epsilon", group: "Two"},
		{label: "zeta", group: "Three"},
	}}
}

func keyOf(typ tea.KeyType) tea.KeyMsg { return tea.KeyMsg{Type: typ} }

func TestPickerNavigationKeys(t *testing.T) {
	p := groupedPicker()
	p.page = 3
	steps := []struct {
		key  tea.KeyMsg
		want int
	}{
		{keyOf(tea.KeyDown), 1}, {keyOf(tea.KeyCtrlN), 2}, {keyOf(tea.KeyUp), 1}, {keyOf(tea.KeyCtrlP), 0},
		{keyOf(tea.KeyUp), 0}, {keyOf(tea.KeyPgDown), 3}, {keyOf(tea.KeyPgDown), 5}, {keyOf(tea.KeyDown), 5},
		{keyOf(tea.KeyPgUp), 2}, {keyOf(tea.KeyHome), 0}, {keyOf(tea.KeyEnd), 5},
	}
	for i, step := range steps {
		if closed, _ := p.key(step.key); closed || p.cursor != step.want {
			t.Fatalf("step %d: cursor %d, want %d (closed=%v)", i, p.cursor, step.want, closed)
		}
	}
}

func TestPickerTabJumpsBetweenGroups(t *testing.T) {
	p := groupedPicker()
	for i, want := range []int{2, 5, 0, 2} {
		p.key(keyOf(tea.KeyTab))
		if p.cursor != want {
			t.Fatalf("tab %d: cursor %d, want %d", i, p.cursor, want)
		}
	}
	p.cursor = 3
	p.key(keyOf(tea.KeyShiftTab))
	if p.cursor != 2 {
		t.Fatalf("shift+tab inside a group must go to its start, got %d", p.cursor)
	}
	p.key(keyOf(tea.KeyShiftTab))
	if p.cursor != 0 {
		t.Fatalf("shift+tab must go to the previous group, got %d", p.cursor)
	}
	flat := &picker{items: []pickItem{{label: "a"}, {label: "b"}}}
	flat.key(keyOf(tea.KeyTab))
	if flat.cursor != 0 {
		t.Fatal("tab without groups must do nothing")
	}
}

func TestPickerFirstEscClearsQuerySecondCloses(t *testing.T) {
	p := groupedPicker()
	for _, r := range "alp" {
		p.key(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	if got := p.visible(); len(got) != 1 || got[0].label != "alpha" {
		t.Fatalf("filter result: %+v", got)
	}
	if closed, _ := p.key(keyOf(tea.KeyEsc)); closed || p.filter != "" || p.cursor != 0 {
		t.Fatalf("first Esc must clear the query: closed=%v filter=%q", closed, p.filter)
	}
	if closed, chosen := p.key(keyOf(tea.KeyEsc)); !closed || chosen != nil {
		t.Fatal("second Esc must close without choosing")
	}
}

func TestPickerEnterChoosesAndSkipsDisabled(t *testing.T) {
	p := &picker{items: []pickItem{{label: "off", disabled: true}, {label: "on", value: "v"}}}
	if closed, _ := p.key(keyOf(tea.KeyEnter)); closed {
		t.Fatal("a disabled row must not be chosen")
	}
	p.key(keyOf(tea.KeyDown))
	if closed, chosen := p.key(keyOf(tea.KeyEnter)); !closed || chosen == nil || chosen.value != "v" {
		t.Fatalf("enter did not choose: %v %v", closed, chosen)
	}
}

func TestPickerKeepsGroupsTogetherAndRanksByBestGroup(t *testing.T) {
	p := groupedPicker()
	p.filter = "zeta"
	got := p.visible()
	if len(got) != 1 || got[0].group != "Three" {
		t.Fatalf("unexpected result: %+v", got)
	}
	p.filter = "a"
	last := ""
	seen := map[string]bool{}
	for _, item := range p.visible() {
		if item.group != last && seen[item.group] {
			t.Fatalf("group %q split apart", item.group)
		}
		seen[item.group], last = true, item.group
	}
}
