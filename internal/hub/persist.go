package hub

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// persistInterval bounds how often state reaches the disk; a crash loses at most this much.
const persistInterval = time.Second

type persistState struct {
	mu        sync.Mutex // one flush at a time, so an older snapshot never lands after a newer one
	dirty     atomic.Bool
	lastChat  []byte
	lastState []byte
	lastErr   string
}

func (s *Server) markDirty() { s.persist.dirty.Store(true) }

func (s *Server) persistLoop() {
	defer s.wg.Done()
	ticker := time.NewTicker(persistInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			if s.persist.dirty.Load() {
				s.flushState()
			}
		}
	}
}

func runtimeStatePath(projectRoot string) string {
	chat := sessionStoragePath(projectRoot)
	return filepath.Join(filepath.Dir(chat), "runtime_"+strings.TrimPrefix(filepath.Base(chat), "chat_"))
}

// flushState writes the chat and the runtime state when they changed. Snapshots are marshalled under
// the read lock; the disk writes happen after it is released.
func (s *Server) flushState() {
	if s.cfg == nil || s.cfg.Project.Root == "" {
		return
	}
	s.persist.mu.Lock()
	defer s.persist.mu.Unlock()
	s.persist.dirty.Store(false)
	s.mu.RLock()
	chat, chatErr := json.MarshalIndent(s.chatSnapshotLocked(), "", "  ")
	state, stateErr := json.Marshal(s.runtimeSnapshotLocked())
	s.mu.RUnlock()
	if chatErr != nil || stateErr != nil {
		return
	}
	var failed error
	if !sameContent(chat, s.persist.lastChat) {
		if failed = writeFileAtomic(sessionStoragePath(s.cfg.Project.Root), chat); failed == nil {
			s.persist.lastChat = chat
		}
	}
	if !sameContent(state, s.persist.lastState) {
		if err := writeFileAtomic(runtimeStatePath(s.cfg.Project.Root), state); err == nil {
			s.persist.lastState = state
		} else if failed == nil {
			failed = err
		}
	}
	s.reportPersistError(failed)
}

// sameContent ignores the chat timestamp, which changes on every snapshot.
func sameContent(a, b []byte) bool {
	return bytes.Equal(dropUpdatedAt(a), dropUpdatedAt(b))
}

func dropUpdatedAt(data []byte) []byte {
	i := bytes.Index(data, []byte(`"updated_at"`))
	if i < 0 {
		return data
	}
	end := bytes.IndexByte(data[i:], '\n')
	if end < 0 {
		return data[:i]
	}
	return append(append([]byte(nil), data[:i]...), data[i+end:]...)
}

// reportPersistError tells the user once per distinct failure instead of on every retry.
func (s *Server) reportPersistError(err error) {
	text := ""
	if err != nil {
		text = err.Error()
	}
	if text == s.persist.lastErr {
		return
	}
	s.persist.lastErr = text
	if err == nil {
		return
	}
	s.mu.Lock()
	s.message("system", s.activeLeaderID, "Could not save session state: "+text)
	s.mu.Unlock()
}

func writeFileAtomic(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
