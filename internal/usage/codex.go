package usage

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"time"
)

const (
	codexTailBytes = 1 << 20
	codexMaxFiles  = 20
)

type codexWindow struct {
	UsedPercent   float64 `json:"used_percent"`
	WindowMinutes int     `json:"window_minutes"`
	ResetsAt      int64   `json:"resets_at"`
}

// The live endpoint is preferred; session rollouts record the same limits locally as an offline fallback.
// shortcut: the fallback is only as fresh as the last Codex turn.
func fetchCodex() ([]Window, error) {
	auth, err := codexHomeFile("auth.json")
	if err != nil {
		return nil, err
	}
	if w, err := fetchCodexAPI(auth); err == nil {
		return w, nil
	}
	sessions, _ := codexHomeFile("sessions")
	return codexWindows(sessions)
}

func codexWindows(root string) ([]Window, error) {
	var files []string
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(path) == ".jsonl" {
			files = append(files, path)
		}
		return nil
	})
	if len(files) == 0 {
		return nil, errors.New("no Codex sessions yet")
	}
	sort.Sort(sort.Reverse(sort.StringSlice(files)))
	for _, f := range files[:min(len(files), codexMaxFiles)] {
		if w := lastCodexLimits(f); len(w) > 0 {
			return w, nil
		}
	}
	return nil, errors.New("no rate limit data in recent sessions")
}

func lastCodexLimits(path string) []Window {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.Size() > codexTailBytes {
		_, _ = f.Seek(-codexTailBytes, io.SeekEnd)
	}
	data, _ := io.ReadAll(f)
	lines := bytes.Split(data, []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		if !bytes.Contains(lines[i], []byte(`"rate_limits"`)) {
			continue
		}
		var ev struct {
			Payload struct {
				RateLimits struct {
					Primary   *codexWindow `json:"primary"`
					Secondary *codexWindow `json:"secondary"`
				} `json:"rate_limits"`
			} `json:"payload"`
		}
		if json.Unmarshal(lines[i], &ev) != nil {
			continue
		}
		var out []Window
		for _, w := range []*codexWindow{ev.Payload.RateLimits.Primary, ev.Payload.RateLimits.Secondary} {
			if w != nil {
				resets := time.Unix(w.ResetsAt, 0)
				pct := w.UsedPercent
				if resets.Before(time.Now()) {
					pct = 0 // window rolled over since the last Codex turn
				}
				isWeekly := w.WindowMinutes == 7*24*60
				out = append(out, Window{Label: windowLabel(w.WindowMinutes), Percent: pct, ResetsAt: resets, Weekly: isWeekly})
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

func windowLabel(minutes int) string {
	switch {
	case minutes%1440 == 0 && minutes > 0:
		return strconv.Itoa(minutes/1440) + "d"
	case minutes%60 == 0 && minutes > 0:
		return strconv.Itoa(minutes/60) + "h"
	}
	return strconv.Itoa(minutes) + "m"
}
