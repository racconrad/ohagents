package terminal

import (
	"context"
	"path/filepath"
	"testing"
)

func TestUnavailablePanes(t *testing.T) {
	for _, tt := range []struct{ name, socket string }{
		{"standalone", ""},
		{"not a socket", t.TempDir()},
		{"missing socket", filepath.Join(t.TempDir(), "missing.sock")},
		{"prefixed missing socket", "unix:" + filepath.Join(t.TempDir(), "missing.sock")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			backend := New(tt.socket)
			ctx := context.Background()
			if backend.Connected(ctx) {
				t.Fatal("unavailable backend reported connected")
			}
			if err := backend.FocusAgent(ctx, "codex"); err != ErrUnavailable {
				t.Fatalf("focus: %v", err)
			}
			if err := backend.Launch(ctx, "agent", t.TempDir(), []string{"kagents", "watch"}); err != ErrUnavailable {
				t.Fatalf("launch: %v", err)
			}
		})
	}
}
