package usage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"time"
)

var agyAPI = "https://cloudcode-pa.googleapis.com/v1internal"

const agyMaxModels = 4

type agyBucket struct {
	ModelID           string    `json:"modelId"`
	RemainingFraction *float64  `json:"remainingFraction"`
	ResetTime         time.Time `json:"resetTime"`
}

// Antigravity (agy) uses the Code Assist backend. The token file is read, never refreshed or written.
// shortcut: request and response shapes follow the Gemini CLI and CodexBar sources, not a live call, because the stored token had expired.
func fetchAgy() ([]Window, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	token, err := agyToken(filepath.Join(home, ".gemini", "antigravity-cli", "antigravity-oauth-token"))
	if err != nil {
		return nil, err
	}
	var load struct {
		Project string `json:"cloudaicompanionProject"`
	}
	loadBody := `{"metadata":{"ideType":"IDE_UNSPECIFIED","platform":"PLATFORM_UNSPECIFIED","pluginType":"GEMINI"}}`
	if err := agyPost(token, "loadCodeAssist", loadBody, &load); err != nil {
		return nil, err
	}
	if load.Project == "" {
		return nil, errors.New("no Code Assist project for this account")
	}
	var quota struct {
		Buckets []agyBucket `json:"buckets"`
	}
	quotaBody, _ := json.Marshal(map[string]string{"project": load.Project})
	if err := agyPost(token, "retrieveUserQuota", string(quotaBody), &quota); err != nil {
		return nil, err
	}
	return agyWindows(quota.Buckets), nil
}

func agyToken(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", errors.New("login is in the system keyring; quota not readable")
	}
	var file struct {
		Token struct {
			AccessToken string    `json:"access_token"`
			Expiry      time.Time `json:"expiry"`
		} `json:"token"`
	}
	if json.Unmarshal(data, &file) != nil || file.Token.AccessToken == "" {
		return "", errors.New("not signed in")
	}
	if !file.Token.Expiry.IsZero() && time.Now().After(file.Token.Expiry) {
		return "", errors.New("token expired; sign in again with agy")
	}
	return file.Token.AccessToken, nil
}

func agyPost(token, method, body string, out any) error {
	req, _ := http.NewRequest(http.MethodPost, agyAPI+":"+method, bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 8 * time.Second}).Do(req)
	if err != nil {
		return errors.New("usage endpoint unreachable")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s returned %d", method, resp.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}

// agyWindows keeps the most used bucket per model and the few models closest to their limit.
func agyWindows(buckets []agyBucket) []Window {
	worst := map[string]Window{}
	for _, b := range buckets {
		if b.RemainingFraction == nil || b.ModelID == "" {
			continue
		}
		used := (1 - *b.RemainingFraction) * 100
		if w, ok := worst[b.ModelID]; !ok || used > w.Percent {
			worst[b.ModelID] = Window{Label: b.ModelID, Percent: used, ResetsAt: b.ResetTime}
		}
	}
	out := make([]Window, 0, len(worst))
	for _, w := range worst {
		out = append(out, w)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Percent != out[j].Percent {
			return out[i].Percent > out[j].Percent
		}
		return out[i].Label < out[j].Label
	})
	return out[:min(len(out), agyMaxModels)]
}
