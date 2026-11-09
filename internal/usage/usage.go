// Package usage reads subscription rate-limit windows for each provider CLI.
package usage

import (
	"sync"
	"time"
)

type Window struct {
	Label    string    `json:"label"`
	Percent  float64   `json:"percent"`
	ResetsAt time.Time `json:"resets_at"`
}

type Snapshot struct {
	Provider string   `json:"provider"`
	Windows  []Window `json:"windows,omitempty"`
	Error    string   `json:"error,omitempty"`
}

type fetcher func() ([]Window, error)

// Cache refreshes lazily so a 1s status poll never hits the network more than once per ttl.
type Cache struct {
	mu       sync.Mutex
	fetchers map[string]fetcher
	snaps    map[string]Snapshot
	last     time.Time
	loading  bool
	ttl      time.Duration
}

func NewCache() *Cache {
	return &Cache{fetchers: map[string]fetcher{"claude": fetchClaude, "codex": fetchCodex, "agy": fetchAgy}, snaps: map[string]Snapshot{}, ttl: 60 * time.Second}
}

// Get returns the last snapshots for the requested providers and starts a refresh when stale.
func (c *Cache) Get(providers []string) []Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.loading && time.Since(c.last) > c.ttl {
		c.loading = true
		go c.refresh(providers)
	}
	out := []Snapshot{}
	for _, p := range providers {
		if s, ok := c.snaps[p]; ok {
			out = append(out, s)
		}
	}
	return out
}

func (c *Cache) refresh(providers []string) {
	next := map[string]Snapshot{}
	for _, name := range providers {
		fetch, ok := c.fetchers[name]
		if !ok {
			continue
		}
		snap := Snapshot{Provider: name}
		windows, err := fetch()
		if err != nil {
			snap.Error = err.Error()
		}
		snap.Windows = windows
		next[name] = snap
	}
	c.mu.Lock()
	c.snaps, c.last, c.loading = next, time.Now(), false
	c.mu.Unlock()
}
