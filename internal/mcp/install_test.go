package mcp

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallDetectAndUninstallClients(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))

	// Seed existing configs to verify non-destructive merging.
	claudePath := filepath.Join(home, ".claude.json")
	if err := os.WriteFile(claudePath, []byte(`{"mcpServers":{"engram":{"command":"engram"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	codexDir := filepath.Join(home, ".codex")
	_ = os.MkdirAll(codexDir, 0o755)
	codexPath := filepath.Join(codexDir, "config.toml")
	if err := os.WriteFile(codexPath, []byte("# comment\n[mcp_servers.engram]\ncommand = \"engram\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	agyDir := filepath.Join(home, ".gemini", "antigravity-cli")
	_ = os.MkdirAll(agyDir, 0o755)
	agyPath := filepath.Join(agyDir, "mcp_config.json")
	if err := os.WriteFile(agyPath, []byte(`{"mcpServers":{"context7":{"serverUrl":"https://example.com"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	ocDir := filepath.Join(home, ".config", "opencode")
	_ = os.MkdirAll(ocDir, 0o755)
	ocPath := filepath.Join(ocDir, "opencode.json")
	if err := os.WriteFile(ocPath, []byte(`{"theme":"dark"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	noLook := func(string) (string, error) { return "", errors.New("not found") }

	// Before install: detected but not registered.
	before := DetectClients(home, noLook)
	for _, st := range before {
		if st.Registered {
			t.Fatalf("expected unregistered before install: %+v", st)
		}
	}

	// Install into all detected clients.
	res, err := InstallClients(home, "/usr/local/bin/ohagents", "", nil, noLook)
	if err != nil {
		t.Fatalf("InstallClients failed: %v", err)
	}
	if len(res) < 4 {
		t.Fatalf("expected at least 4 detected clients installed, got %d: %+v", len(res), res)
	}

	// Re-install is idempotent and preserves existing entries/comments.
	if _, err := InstallClients(home, "/usr/local/bin/ohagents", "", nil, noLook); err != nil {
		t.Fatalf("idempotent reinstall failed: %v", err)
	}

	codexData, _ := os.ReadFile(codexPath)
	if !strings.Contains(string(codexData), "# comment") || !strings.Contains(string(codexData), "[mcp_servers.engram]") || strings.Count(string(codexData), "[mcp_servers.ohagents]") != 1 {
		t.Fatalf("unexpected codex config:\n%s", codexData)
	}
	claudeData, _ := os.ReadFile(claudePath)
	if !strings.Contains(string(claudeData), `"engram"`) || !strings.Contains(string(claudeData), `"ohagents"`) {
		t.Fatalf("unexpected claude config:\n%s", claudeData)
	}
	ocData, _ := os.ReadFile(ocPath)
	if !strings.Contains(string(ocData), `"theme": "dark"`) || !strings.Contains(string(ocData), `"type": "local"`) {
		t.Fatalf("unexpected opencode config:\n%s", ocData)
	}

	// DetectClients now sees all installed targets as registered.
	after := DetectClients(home, noLook)
	registered := 0
	for _, st := range after {
		if st.Registered {
			registered++
		}
	}
	if registered < 4 {
		t.Fatalf("expected >=4 registered clients, got %d: %+v", registered, after)
	}

	// Uninstall removes ohagents cleanly while keeping existing entries.
	if _, err := UninstallClients(home, nil); err != nil {
		t.Fatalf("UninstallClients failed: %v", err)
	}
	final := DetectClients(home, noLook)
	for _, st := range final {
		if st.Registered {
			t.Fatalf("expected %s unregistered after uninstall", st.ID)
		}
	}
	codexAfter, _ := os.ReadFile(codexPath)
	if !strings.Contains(string(codexAfter), "[mcp_servers.engram]") {
		t.Fatalf("uninstall removed unrelated codex entry:\n%s", codexAfter)
	}
}
