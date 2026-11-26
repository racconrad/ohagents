package mcp

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/safefile"
)

func TestInstallSelectedClientsBacksUpOnce(t *testing.T) {
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	safefile.Reset()
	t.Cleanup(safefile.Reset)
	noLook := func(string) (string, error) { return "", errors.New("not found") }

	claudePath := filepath.Join(home, ".claude.json")
	claudeSeed := `{"mcpServers":{"engram":{"command":"engram"}}}`
	if err := os.WriteFile(claudePath, []byte(claudeSeed), 0o600); err != nil {
		t.Fatal(err)
	}
	codexPath := filepath.Join(home, ".codex", "config.toml")
	if err := os.MkdirAll(filepath.Dir(codexPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(codexPath, []byte("model = \"o3\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := InstallClients(home, "/opt/ohagents", "", []string{"codex"}, noLook)
	if err != nil || len(res) != 1 || res[0].ID != "codex" || !res[0].Registered {
		t.Fatalf("install = %+v, %v", res, err)
	}
	if b, _ := os.ReadFile(claudePath); string(b) != claudeSeed {
		t.Fatalf("unselected client modified: %s", b)
	}
	baks, _ := filepath.Glob(codexPath + ".ohagents-bak-*")
	if len(baks) != 1 {
		t.Fatalf("want one codex backup, got %v", baks)
	}
	if info, _ := os.Stat(baks[0]); info.Mode().Perm() != 0o600 {
		t.Fatalf("backup perm = %v", info.Mode().Perm())
	}
	if cb, _ := filepath.Glob(claudePath + ".ohagents-bak-*"); len(cb) != 0 {
		t.Fatalf("unselected client backed up: %v", cb)
	}

	// A new run with the same selection changes nothing and adds no backup.
	safefile.Reset()
	if _, err := InstallClients(home, "/opt/ohagents", "", []string{"codex"}, noLook); err != nil {
		t.Fatal(err)
	}
	if j := safefile.Journal(); len(j) != 1 || j[0].Action != safefile.Unchanged {
		t.Fatalf("rerun journal = %+v", j)
	}
	if again, _ := filepath.Glob(codexPath + ".ohagents-bak-*"); len(again) != 1 {
		t.Fatalf("rerun added backups: %v", again)
	}

	if _, err := UninstallClients(home, []string{"codex"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(codexPath)
	if strings.Contains(string(data), "ohagents") || !strings.Contains(string(data), `model = "o3"`) {
		t.Fatalf("uninstall result:\n%s", data)
	}
	for _, st := range DetectClients(home, noLook) {
		if st.Registered {
			t.Fatalf("still registered: %+v", st)
		}
	}
}
