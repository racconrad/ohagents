package safefile

import (
	"os"
	"path/filepath"
	"testing"
)

func backups(t *testing.T, path string) []string {
	t.Helper()
	m, err := filepath.Glob(path + ".ohagents-bak-*")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestWriteBacksUpOncePreservingPerm(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	path := filepath.Join(t.TempDir(), "cfg.json")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := Write(path, []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, []byte("newer"), 0o644); err != nil {
		t.Fatal(err)
	}

	baks := backups(t, path)
	if len(baks) != 1 {
		t.Fatalf("want 1 backup per run, got %v", baks)
	}
	if b, _ := os.ReadFile(baks[0]); string(b) != "old" {
		t.Fatalf("backup content = %q", b)
	}
	for _, p := range []string{path, baks[0]} {
		if info, _ := os.Stat(p); info.Mode().Perm() != 0o600 {
			t.Fatalf("%s perm = %v, want 0600", p, info.Mode().Perm())
		}
	}
	if b, _ := os.ReadFile(path); string(b) != "newer" {
		t.Fatalf("content = %q", b)
	}
}

func TestWriteIdenticalIsNoop(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	path := filepath.Join(t.TempDir(), "cfg.toml")
	if err := os.WriteFile(path, []byte("same"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, []byte("same"), 0o600); err != nil {
		t.Fatal(err)
	}
	if baks := backups(t, path); len(baks) != 0 {
		t.Fatalf("no-op must not back up: %v", baks)
	}
	if j := Journal(); len(j) != 1 || j[0].Action != Unchanged {
		t.Fatalf("journal = %+v", j)
	}
}

func TestWriteDryRunTouchesNothing(t *testing.T) {
	Reset()
	SetDryRun(true)
	t.Cleanup(func() { SetDryRun(false); Reset() })
	dir := t.TempDir()
	existing := filepath.Join(dir, "a.json")
	if err := os.WriteFile(existing, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	fresh := filepath.Join(dir, "sub", "b.json")

	if err := Write(existing, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Write(fresh, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	if b, _ := os.ReadFile(existing); string(b) != "old" {
		t.Fatalf("dry run modified file: %q", b)
	}
	if _, err := os.Stat(filepath.Dir(fresh)); !os.IsNotExist(err) {
		t.Fatalf("dry run created directory")
	}
	if baks := backups(t, existing); len(baks) != 0 {
		t.Fatalf("dry run wrote backup: %v", baks)
	}
	j := Journal()
	if len(j) != 3 || j[0].Action != BackedUp || j[1].Action != Updated || j[2].Action != Created {
		t.Fatalf("journal = %+v", j)
	}
}

func TestWriteKeepsSymlink(t *testing.T) {
	Reset()
	t.Cleanup(Reset)
	dir := t.TempDir()
	target := filepath.Join(dir, "real.json")
	link := filepath.Join(dir, "link.json")
	if err := os.WriteFile(target, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if err := Write(link, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Lstat(link); info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("symlink replaced by regular file")
	}
	if b, _ := os.ReadFile(target); string(b) != "new" {
		t.Fatalf("target = %q", b)
	}
}
