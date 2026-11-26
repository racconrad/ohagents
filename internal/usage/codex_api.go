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

var codexUsageURL = "https://chatgpt.com/backend-api/wham/usage"

type codexAPIWindow struct {
	UsedPercent        float64 `json:"used_percent"`
	LimitWindowSeconds int     `json:"limit_window_seconds"`
	ResetAt            int64   `json:"reset_at"`
}

// Same endpoint the Codex CLI and CodexBar use; the token is read, never refreshed or written.
func fetchCodexAPI(authPath string) ([]Window, error) {
	data, err := os.ReadFile(authPath)
	if err != nil {
		return nil, errors.New("not signed in")
	}
	var auth struct {
		Tokens struct {
			AccessToken string `json:"access_token"`
			AccountID   string `json:"account_id"`
		} `json:"tokens"`
	}
	if json.Unmarshal(data, &auth) != nil || auth.Tokens.AccessToken == "" {
		return nil, errors.New("not signed in with ChatGPT")
	}
	req, _ := http.NewRequest(http.MethodGet, codexUsageURL, nil)
	req.Header.Set("Authorization", "Bearer "+auth.Tokens.AccessToken)
	if auth.Tokens.AccountID != "" {
		req.Header.Set("ChatGPT-Account-Id", auth.Tokens.AccountID)
	}
	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil {
		return nil, errors.New("usage endpoint unreachable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("usage endpoint returned %d", resp.StatusCode)
	}
	var body struct {
		RateLimit struct {
			Primary   *codexAPIWindow `json:"primary_window"`
			Secondary *codexAPIWindow `json:"secondary_window"`
		} `json:"rate_limit"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&body); err != nil {
		return nil, err
	}
	var out []Window
	for _, w := range []*codexAPIWindow{body.RateLimit.Primary, body.RateLimit.Secondary} {
		if w != nil {
			isWeekly := w.LimitWindowSeconds == 7*24*3600
			out = append(out, Window{Label: windowLabel(w.LimitWindowSeconds / 60), Percent: w.UsedPercent, ResetsAt: time.Unix(w.ResetAt, 0), Weekly: isWeekly})
		}
	}
	if len(out) == 0 {
		return nil, errors.New("usage endpoint returned no windows")
	}
	return out, nil
}

func codexHomeFile(name string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".codex", name), nil
}
