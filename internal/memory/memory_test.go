package memory

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestContextIsBoundedAndNewestFirst(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	s := Open(t.TempDir())
	if s.Context() != "" {
		t.Fatal("empty store must inject nothing")
	}
	_ = s.Remember("use tabs")
	for i := 0; i < 50; i++ {
		s.Record("a", strings.Repeat("task ", 50), strings.Repeat("ñ", 400), nil, nil)
	}
	s.Record("b", "latest", "done", nil, nil)
	ctx := s.Context()
	if len(ctx) > maxContext+1 || !strings.Contains(ctx, "- use tabs") {
		t.Fatalf("unbounded or missing note (%d bytes)", len(ctx))
	}
	if strings.Index(ctx, "latest") > strings.Index(ctx, "task task") {
		t.Fatalf("newest entry must come first:\n%s", ctx)
	}
	if !utf8.ValidString(ctx) {
		t.Fatal("clipping split a rune")
	}
}

func TestPersistsAcrossOpenAndForgets(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	first := Open(root)
	first.Record("a", "fix bug", "patched", nil, nil)
	if !strings.Contains(Open(root).Context(), "fix bug") {
		t.Fatal("digest not persisted")
	}
	if err := first.Forget(); err != nil || Open(root).Context() != "" {
		t.Fatalf("forget failed: %v", err)
	}
	if Open(t.TempDir()).Context() != "" {
		t.Fatal("projects must not share memory")
	}
}

func TestSkillAndMCPUseIsRemembered(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	s := Open(t.TempDir())
	s.Record("claude", "update the vault", "done", []string{"obsidian-manage×2"}, []string{"engram"})
	s.Record("claude", "tidy notes", "done", []string{"obsidian-manage"}, nil)
	ctx := s.Context()
	if !strings.Contains(ctx, "Skills that worked in this project: obsidian-manage×2") || !strings.Contains(ctx, "(used skill obsidian-manage×2, mcp engram)") {
		t.Fatalf("skill memory missing:\n%s", ctx)
	}
}

func TestFailuresAreMarked(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	s := Open(t.TempDir())
	s.RecordOutcome("failed", "forge", "build it", "exit 2 | last output: boom", nil, nil)
	s.RecordOutcome("timeout", "scout", "scan repo", "no output for 5m", nil, nil)
	ctx := s.Context()
	if !strings.Contains(ctx, "[forge FAILED] build it -> exit 2") || !strings.Contains(ctx, "[scout TIMEOUT] scan repo") {
		t.Fatalf("failures not marked:\n%s", ctx)
	}
}
