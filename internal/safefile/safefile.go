// Package safefile writes user config files atomically, backing up the previous
// content once per process and recording every file it touches.
package safefile

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	Created   = "created"
	Updated   = "updated"
	BackedUp  = "backed up"
	Unchanged = "unchanged"
)

// Change is one file action taken (or planned, in dry-run mode) during this run.
type Change struct {
	Action string
	Path   string
}

var (
	mu       sync.Mutex
	dryRun   bool
	backedUp = map[string]bool{}
	journal  []Change
	now      = time.Now
)

// SetDryRun makes Write report what it would do without touching the filesystem.
func SetDryRun(v bool) {
	mu.Lock()
	defer mu.Unlock()
	dryRun = v
}

// Journal returns the changes recorded so far, in order.
func Journal() []Change {
	mu.Lock()
	defer mu.Unlock()
	return append([]Change(nil), journal...)
}

// Reset forgets recorded changes and backups so the next Write behaves like a new run.
func Reset() {
	mu.Lock()
	defer mu.Unlock()
	journal = nil
	backedUp = map[string]bool{}
}

// Write replaces path with data. Identical content is a no-op; an existing file is
// backed up to <path>.ohagents-bak-<timestamp> first and keeps its permissions.
func Write(path string, data []byte, perm os.FileMode) error {
	// Write through symlinks so dotfile-managed configs keep their link.
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	mu.Lock()
	defer mu.Unlock()

	old, err := os.ReadFile(path)
	action := Updated
	switch {
	case err == nil && bytes.Equal(old, data):
		journal = append(journal, Change{Unchanged, path})
		return nil
	case err == nil:
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		perm = info.Mode().Perm()
		if !backedUp[path] {
			bak, err := backup(path, old, perm)
			if err != nil {
				return fmt.Errorf("backup %s: %w", path, err)
			}
			backedUp[path] = true
			journal = append(journal, Change{BackedUp, bak})
		}
	case errors.Is(err, fs.ErrNotExist):
		action = Created
	default:
		return err
	}
	if !dryRun {
		if err := writeAtomic(path, data, perm); err != nil {
			return err
		}
	}
	journal = append(journal, Change{action, path})
	return nil
}

func backup(path string, data []byte, perm os.FileMode) (string, error) {
	base := path + ".ohagents-bak-" + now().Format("20060102-150405")
	for i := 0; ; i++ {
		name := base
		if i > 0 {
			name = fmt.Sprintf("%s.%d", base, i)
		}
		if dryRun {
			if _, err := os.Lstat(name); err == nil {
				continue
			}
			return name, nil
		}
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}
		_, werr := f.Write(data)
		cerr := f.Close()
		if err := errors.Join(werr, cerr, os.Chmod(name, perm)); err != nil {
			os.Remove(name)
			return "", err
		}
		return name, nil
	}
}

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ohagents-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), perm); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
