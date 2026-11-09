package hub

import (
	"os"
	"testing"
)

// Keep project memory written by tests out of the user's real state directory.
func TestMain(m *testing.M) {
	dir, _ := os.MkdirTemp("", "kagents-state")
	os.Setenv("XDG_STATE_HOME", dir)
	os.Setenv("HOME", dir)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
