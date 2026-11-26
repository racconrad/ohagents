package hub

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func git(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		return text, fmt.Errorf("git %s: %s", args[0], text)
	}
	return text, nil
}

// createWorktree checks out HEAD of the repository at base into a new temporary worktree on its own branch.
// cwd is base's counterpart inside the worktree, so a task started in a subfolder stays there.
func createWorktree(base string) (path, branch, cwd string, err error) {
	prefix, err := git(base, "rev-parse", "--show-prefix")
	if err != nil {
		return "", "", "", fmt.Errorf("isolation worktree needs a git repository, %s is not one", base)
	}
	path, err = os.MkdirTemp("", "ohagents-wt-")
	if err != nil {
		return "", "", "", err
	}
	branch = "ohagents/" + strings.TrimPrefix(filepath.Base(path), "ohagents-")
	if _, err := git(base, "worktree", "add", "-q", "-b", branch, path, "HEAD"); err != nil {
		_ = os.Remove(path)
		return "", "", "", err
	}
	return path, branch, filepath.Join(path, prefix), nil
}

// removeWorktree deletes a task worktree and its branch. Git itself refuses a worktree with
// uncommitted or untracked files and a branch with unmerged commits, so no work is lost.
func removeWorktree(path, branch string) error {
	if dirty, err := git(path, "status", "--porcelain"); err != nil {
		return err
	} else if dirty != "" {
		return fmt.Errorf("kept %s: it has uncommitted changes", path)
	}
	common, err := git(path, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return err
	}
	if _, err := git(path, "worktree", "remove", path); err != nil {
		return err
	}
	if branch != "" {
		if _, err := git(filepath.Dir(common), "branch", "-d", branch); err != nil {
			return fmt.Errorf("removed %s but kept branch %s: %w", path, branch, err)
		}
	}
	return nil
}

// gitStatus returns the porcelain status lines of dir, or nil when dir is not a git work tree.
func gitStatus(dir string) map[string]bool {
	out, err := exec.Command("git", "-C", dir, "status", "--porcelain").Output()
	if err != nil {
		return nil
	}
	lines := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		if len(line) > 3 {
			lines[line] = true
		}
	}
	return lines
}

// changedFiles lists the paths whose status line appeared, changed or vanished during a run.
// shortcut: a file that was already dirty and stays dirty with the same status code is not seen; hash contents if that matters.
func changedFiles(before, after map[string]bool) []string {
	seen := map[string]bool{}
	for _, pair := range [][2]map[string]bool{{after, before}, {before, after}} {
		for line := range pair[0] {
			if !pair[1][line] {
				seen[line[3:]] = true
			}
		}
	}
	files := make([]string, 0, len(seen))
	for f := range seen {
		files = append(files, f)
	}
	slices.Sort(files)
	return files
}
