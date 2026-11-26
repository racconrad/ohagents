package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCmdQuotaStatus(t *testing.T) {
	dir := t.TempDir()
	confPath := filepath.Join(dir, "agents.yaml")
	content := `agents:
  - id: leader
    role: leader
    app: claude
    command: claude
weekly_quota:
  enabled: true
  min_remaining_pct: 15.0
  providers: [claude, codex]
`
	if err := os.WriteFile(confPath, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}

	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	cmdQuota([]string{"status", "--config", confPath})

	w.Close()
	os.Stdout = oldStdout
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	out := buf.String()

	if !strings.Contains(out, "Weekly Quota Reserve Configuration:") {
		t.Fatalf("unexpected output: %s", out)
	}
	if !strings.Contains(out, "Enabled:               true") {
		t.Fatalf("expected Enabled: true, got %s", out)
	}
	if !strings.Contains(out, "Min Remaining Reserve: 15.0%") {
		t.Fatalf("expected Min Remaining Reserve 15.0%%, got %s", out)
	}
}
