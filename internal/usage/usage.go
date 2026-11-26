// Package usage reads subscription rate-limit windows for each provider CLI.
package usage

import (
	"fmt"
	"math"
	"sync"
	"time"
)

type Window struct {
	Label    string    `json:"label"`
	Percent  float64   `json:"percent"`
	ResetsAt time.Time `json:"resets_at"`
	Weekly   bool      `json:"weekly,omitempty"`
}

type Snapshot struct {
	Provider  string    `json:"provider"`
	Windows   []Window  `json:"windows,omitempty"`
	Error     string    `json:"error,omitempty"`
	FetchedAt time.Time `json:"fetched_at,omitempty"`
}

type WeeklyQuotaState string

const (
	WeeklyQuotaOK      WeeklyQuotaState = "ok"
	WeeklyQuotaBlocked WeeklyQuotaState = "blocked"
	WeeklyQuotaUnknown WeeklyQuotaState = "unknown"
)

type WeeklyQuotaEvaluation struct {
	State        WeeklyQuotaState
	Provider     string
	RemainingPct float64
	WindowLabel  string
	Reason       string
}

// EvaluateWeeklyQuota determines whether a provider's weekly quota meets the minimum remaining threshold.
// Strict < threshold blocks; at exactly threshold allow.
func (s Snapshot) EvaluateWeeklyQuota(thresholdPct float64, maxAge time.Duration) WeeklyQuotaEvaluation {
	if s.Error != "" {
		return WeeklyQuotaEvaluation{
			State:    WeeklyQuotaUnknown,
			Provider: s.Provider,
			Reason:   "provider telemetry error: " + s.Error,
		}
	}
	if s.FetchedAt.IsZero() || (maxAge > 0 && time.Since(s.FetchedAt) > maxAge) {
		return WeeklyQuotaEvaluation{
			State:    WeeklyQuotaUnknown,
			Provider: s.Provider,
			Reason:   "telemetry is stale or missing",
		}
	}
	var weeklyWindows []Window
	for _, w := range s.Windows {
		if w.Weekly {
			weeklyWindows = append(weeklyWindows, w)
		}
	}
	if len(weeklyWindows) == 0 {
		return WeeklyQuotaEvaluation{
			State:    WeeklyQuotaUnknown,
			Provider: s.Provider,
			Reason:   "no weekly quota window reported by provider",
		}
	}

	var worst *Window
	worstRemaining := 100.0
	for i := range weeklyWindows {
		w := &weeklyWindows[i]
		if !w.ResetsAt.IsZero() && w.ResetsAt.Before(time.Now()) {
			return WeeklyQuotaEvaluation{
				State:       WeeklyQuotaUnknown,
				Provider:    s.Provider,
				WindowLabel: w.Label,
				Reason:      fmt.Sprintf("%s weekly quota window is expired (reset at %s)", w.Label, w.ResetsAt.Format(time.RFC3339)),
			}
		}
		if math.IsNaN(w.Percent) || math.IsInf(w.Percent, 0) || w.Percent < 0 || w.Percent > 100 {
			return WeeklyQuotaEvaluation{
				State:       WeeklyQuotaUnknown,
				Provider:    s.Provider,
				WindowLabel: w.Label,
				Reason:      fmt.Sprintf("%s invalid telemetry percentage %v", w.Label, w.Percent),
			}
		}
		rem := 100.0 - w.Percent
		if worst == nil || rem < worstRemaining {
			worst = w
			worstRemaining = rem
		}
	}

	// Strict < threshold blocks; at exactly threshold allow
	if worstRemaining < thresholdPct {
		return WeeklyQuotaEvaluation{
			State:        WeeklyQuotaBlocked,
			Provider:     s.Provider,
			RemainingPct: worstRemaining,
			WindowLabel:  worst.Label,
			Reason:       fmt.Sprintf("%s remaining %.1f%% < %.1f%%", worst.Label, worstRemaining, thresholdPct),
		}
	}

	return WeeklyQuotaEvaluation{
		State:        WeeklyQuotaOK,
		Provider:     s.Provider,
		RemainingPct: worstRemaining,
		WindowLabel:  worst.Label,
	}
}

type fetcher func() ([]Window, error)

// Cache refreshes lazily per provider so a 1s status poll never hits the network more than once per ttl.
type Cache struct {
	mu       sync.Mutex
	fetchers map[string]fetcher
	snaps    map[string]Snapshot
	last     map[string]time.Time
	loading  map[string]bool
	ttl      time.Duration
}

func NewCache() *Cache {
	return NewCustomCache(map[string]fetcher{"claude": fetchClaude, "codex": fetchCodex, "agy": fetchAgy}, 60*time.Second)
}

func NewCustomCache(fetchers map[string]fetcher, ttl time.Duration) *Cache {
	return &Cache{
		fetchers: fetchers,
		snaps:    make(map[string]Snapshot),
		last:     make(map[string]time.Time),
		loading:  make(map[string]bool),
		ttl:      ttl,
	}
}

// Get returns the last snapshots for the requested providers and starts a refresh for any that are stale.
// Concurrent multi-provider queries never drop cached snapshots for other providers.
func (c *Cache) Get(providers []string) []Snapshot {
	c.mu.Lock()
	var toFetch []string
	now := time.Now()
	for _, p := range providers {
		if _, ok := c.fetchers[p]; ok {
			if !c.loading[p] && now.Sub(c.last[p]) > c.ttl {
				c.loading[p] = true
				toFetch = append(toFetch, p)
			}
		}
	}
	out := make([]Snapshot, 0, len(providers))
	for _, p := range providers {
		if s, ok := c.snaps[p]; ok {
			out = append(out, s)
		}
	}
	c.mu.Unlock()

	for _, p := range toFetch {
		go c.fetchOne(p)
	}
	return out
}

// SnapshotFor returns the cached snapshot for the named provider.
func (c *Cache) SnapshotFor(provider string) (Snapshot, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.snaps[provider]
	return s, ok
}

// SetSnapshot records a snapshot directly into the cache (useful for tests or immediate state updates).
func (c *Cache) SetSnapshot(provider string, s Snapshot) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s.Provider = provider
	if s.FetchedAt.IsZero() {
		s.FetchedAt = time.Now()
	}
	c.snaps[provider] = s
	c.last[provider] = s.FetchedAt
}

func (c *Cache) fetchOne(name string) {
	c.mu.Lock()
	fetch, ok := c.fetchers[name]
	c.mu.Unlock()
	if !ok {
		c.mu.Lock()
		c.loading[name] = false
		c.mu.Unlock()
		return
	}
	snap := Snapshot{Provider: name, FetchedAt: time.Now()}
	windows, err := fetch()
	if err != nil {
		snap.Error = err.Error()
	}
	snap.Windows = windows

	c.mu.Lock()
	c.snaps[name] = snap
	c.last[name] = time.Now()
	c.loading[name] = false
	c.mu.Unlock()
}
