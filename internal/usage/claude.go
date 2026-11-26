package usage

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const claudeUsageURL = "https://api.anthropic.com/api/oauth/usage"

type claudeBucket struct {
	Utilization float64   `json:"utilization"`
	ResetsAt    time.Time `json:"resets_at"`
}

// Undocumented endpoint used by Claude Code itself; null buckets are skipped.
func fetchClaude() ([]Window, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	token, err := claudeToken(filepath.Join(home, ".claude", ".credentials.json"))
	if err != nil {
		return nil, err
	}
	req, _ := http.NewRequest(http.MethodGet, claudeUsageURL, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("anthropic-beta", "oauth-2025-04-20")
	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil {
		return nil, errors.New("usage endpoint unreachable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("usage endpoint returned %d", resp.StatusCode)
	}
	var body map[string]json.RawMessage
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return nil, err
	}
	return claudeWindows(body), nil
}

func claudeToken(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("not signed in")
	}
	var creds struct {
		OAuth struct {
			AccessToken string `json:"accessToken"`
			ExpiresAt   int64  `json:"expiresAt"`
		} `json:"claudeAiOauth"`
	}
	if json.Unmarshal(data, &creds) != nil || creds.OAuth.AccessToken == "" {
		return "", errors.New("not signed in")
	}
	if creds.OAuth.ExpiresAt > 0 && time.Now().UnixMilli() > creds.OAuth.ExpiresAt {
		return "", errors.New("token expired; run claude once")
	}
	return creds.OAuth.AccessToken, nil
}

func claudeWindows(body map[string]json.RawMessage) []Window {
	var out []Window
	for _, b := range []struct {
		key, label string
		weekly     bool
	}{
		{"five_hour", "5h", false},
		{"seven_day", "7d", true},
		{"seven_day_opus", "7d opus", true},
		{"seven_day_sonnet", "7d sonnet", true},
	} {
		var bucket claudeBucket
		if raw, ok := body[b.key]; ok && string(raw) != "null" && json.Unmarshal(raw, &bucket) == nil {
			out = append(out, Window{Label: b.label, Percent: bucket.Utilization, ResetsAt: bucket.ResetsAt, Weekly: b.weekly})
		}
	}
	return out
}
