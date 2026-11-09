package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
)

func TestWorktreeDiffKeypress(t *testing.T) {
	m := DashboardModel{
		hubURL:         "http://127.0.0.1:9099",
		sidebarFocused: true,
		sidebarView:    viewWorktrees,
		worktrees: []hub.WorktreeInfo{
			{Path: "feature-branch", Branch: "feature", Head: "abc1234"},
		},
		taskCursor: 0,
	}

	// Pressing 'd' should trigger fetchWorktreeDiff
	handled, cmd := m.handleKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'d'}})
	if !handled || cmd == nil {
		t.Fatalf("expected 'd' to trigger worktree diff cmd, got handled=%v cmd=%v", handled, cmd)
	}

	// Pressing Enter on worktrees tab should also trigger fetchWorktreeDiff
	handled, cmd = m.handleKey(tea.KeyMsg{Type: tea.KeyEnter})
	if !handled || cmd == nil {
		t.Fatalf("expected Enter on worktrees tab to trigger worktree diff cmd, got handled=%v cmd=%v", handled, cmd)
	}

	// When worktreeDiffMsg is received, it should update m.worktreeDiffs
	msg := worktreeDiffMsg{Path: "feature-branch", Diff: "+ added line\n- removed line"}
	updated, _ := m.Update(msg)
	updatedModel := updated.(DashboardModel)
	if updatedModel.worktreeDiffs["feature-branch"] != msg.Diff {
		t.Fatalf("expected diff stored in worktreeDiffs, got %q", updatedModel.worktreeDiffs["feature-branch"])
	}
}
