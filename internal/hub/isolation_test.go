package hub

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
)

func initRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.email=t@t", "-c", "user.name=t", "commit", "-q", "--allow-empty", "-m", "init"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	return dir
}

func TestWorktreeLifecycleKeepsDirtyTrees(t *testing.T) {
	repo := initRepo(t)
	if err := os.Mkdir(filepath.Join(repo, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	path, branch, cwd, err := createWorktree(filepath.Join(repo, "sub"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = git(repo, "worktree", "remove", "--force", path); _ = os.RemoveAll(path) })
	if !strings.HasPrefix(branch, "ohagents/") || cwd != filepath.Join(path, "sub/") {
		t.Fatalf("branch %q cwd %q path %q", branch, cwd, path)
	}
	if err := os.WriteFile(filepath.Join(path, "new.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := removeWorktree(path, branch); err == nil || !strings.Contains(err.Error(), "uncommitted") {
		t.Fatalf("dirty worktree must be kept, got %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("dirty worktree was deleted: %v", err)
	}
	_ = os.Remove(filepath.Join(path, "new.txt"))
	if err := removeWorktree(path, branch); err != nil {
		t.Fatalf("clean worktree: %v", err)
	}
	if _, err := git(repo, "rev-parse", "--verify", branch); err == nil {
		t.Fatal("merged task branch should be deleted")
	}
}

func TestIsolationRefusesNonRepo(t *testing.T) {
	s := parityServer(t, nil, func(context.Context, provider.Request) (provider.Result, error) { return provider.Result{}, nil })
	req := DelegateRequest{Task: "x", Isolation: "worktree", Cwd: t.TempDir()}
	if err := s.isolate(&req); err == nil || !strings.Contains(err.Error(), "git repository") {
		t.Fatalf("want git repository error, got %v", err)
	}
	req.Isolation = "container"
	if err := s.isolate(&req); err == nil {
		t.Fatal("unknown isolation must fail")
	}
}

func TestChangedFiles(t *testing.T) {
	before := map[string]bool{" M kept.go": true, " M reverted.go": true, "?? same.txt": true}
	after := map[string]bool{" M kept.go": true, "?? same.txt": true, "?? new.go": true, "MM staged.go": true}
	if got := changedFiles(before, after); !slices.Equal(got, []string{"new.go", "reverted.go", "staged.go"}) {
		t.Fatalf("got %v", got)
	}
	if gitStatus(t.TempDir()) != nil {
		t.Fatal("non-repo must report nil status")
	}
}

func TestTaskReportsFilesChanged(t *testing.T) {
	repo := initRepo(t)
	s := parityServer(t, func(c *config.Config) { c.Project.Root = repo }, func(_ context.Context, r provider.Request) (provider.Result, error) {
		return provider.Result{Output: "ok"}, os.WriteFile(filepath.Join(repo, "made.go"), []byte("package x"), 0o644)
	})
	rec, err := s.Dispatch(context.Background(), DelegateRequest{To: "codex", Task: "write a file"})
	if err != nil {
		t.Fatal(err)
	}
	if got := waitTask(t, s, rec.ID).FilesChanged; !slices.Equal(got, []string{"made.go"}) {
		t.Fatalf("files_changed %v", got)
	}
}
