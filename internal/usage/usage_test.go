package usage

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestClaudeWindowsSkipsNullBuckets(t *testing.T) {
	var body map[string]json.RawMessage
	raw := `{"five_hour":{"utilization":12.5,"resets_at":"2026-11-07T22:09:59+00:00"},"seven_day":{"utilization":29,"resets_at":"2026-11-09T00:59:59+00:00"},"seven_day_opus":null}`
	if err := json.Unmarshal([]byte(raw), &body); err != nil {
		t.Fatal(err)
	}
	w := claudeWindows(body)
	if len(w) != 2 || w[0].Label != "5h" || w[0].Percent != 12.5 || w[1].Label != "7d" {
		t.Fatalf("unexpected windows: %+v", w)
	}
}

func TestClaudeTokenRejectsExpired(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.json")
	_ = os.WriteFile(path, []byte(`{"claudeAiOauth":{"accessToken":"x","expiresAt":1}}`), 0o600)
	if _, err := claudeToken(path); err == nil {
		t.Fatal("expected expired token error")
	}
}

func TestCodexWindowsReadsLatestRateLimits(t *testing.T) {
	dir := t.TempDir()
	day := filepath.Join(dir, "2026", "11", "07")
	_ = os.MkdirAll(day, 0o755)
	lines := `{"payload":{"type":"token_count","rate_limits":{"primary":{"used_percent":10,"window_minutes":300,"resets_at":4102444800}}}}
{"payload":{"type":"token_count","rate_limits":{"primary":{"used_percent":88,"window_minutes":300,"resets_at":4102444800},"secondary":{"used_percent":18,"window_minutes":10080,"resets_at":4102444800}}}}
`
	_ = os.WriteFile(filepath.Join(day, "rollout-a.jsonl"), []byte(lines), 0o600)
	w, err := codexWindows(dir)
	if err != nil || len(w) != 2 || w[0].Percent != 88 || w[0].Label != "5h" || w[1].Label != "7d" {
		t.Fatalf("unexpected result: %+v %v", w, err)
	}
}

func TestCodexWindowsNoSessions(t *testing.T) {
	if _, err := codexWindows(t.TempDir()); err == nil {
		t.Fatal("expected error")
	}
}

func TestCodexWindowsZeroesElapsedWindow(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "rollout-a.jsonl"), []byte(`{"payload":{"rate_limits":{"primary":{"used_percent":88,"window_minutes":300,"resets_at":1000}}}}`+"\n"), 0o600)
	w, err := codexWindows(dir)
	if err != nil || len(w) != 1 || w[0].Percent != 0 {
		t.Fatalf("unexpected result: %+v %v", w, err)
	}
}

func TestFetchCodexAPIParsesWindows(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" || r.Header.Get("ChatGPT-Account-Id") != "acc" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"rate_limit":{"primary_window":{"used_percent":5,"limit_window_seconds":18000,"reset_at":4102444800},"secondary_window":{"used_percent":18,"limit_window_seconds":604800,"reset_at":4102444800}}}`))
	}))
	defer srv.Close()
	old := codexUsageURL
	codexUsageURL = srv.URL
	defer func() { codexUsageURL = old }()
	auth := filepath.Join(t.TempDir(), "auth.json")
	_ = os.WriteFile(auth, []byte(`{"tokens":{"access_token":"tok","account_id":"acc"}}`), 0o600)
	w, err := fetchCodexAPI(auth)
	if err != nil || len(w) != 2 || w[0].Label != "5h" || w[1].Label != "7d" || w[1].Percent != 18 {
		t.Fatalf("unexpected result: %+v %v", w, err)
	}
}

func TestAgyWindowsKeepsWorstBucketPerModelAndCaps(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	buckets := []agyBucket{
		{ModelID: "flash", RemainingFraction: f(0.9)},
		{ModelID: "flash", RemainingFraction: f(0.4)},
		{ModelID: "pro", RemainingFraction: f(0.75)},
		{ModelID: "skipped"},
	}
	w := agyWindows(buckets)
	if len(w) != 2 || w[0].Label != "flash" || w[0].Percent < 59.9 || w[0].Percent > 60.1 || w[1].Label != "pro" {
		t.Fatalf("unexpected windows: %+v", w)
	}
}

func TestAgyTokenRejectsExpired(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tok")
	_ = os.WriteFile(path, []byte(`{"token":{"access_token":"x","expiry":"2020-01-01T00:00:00Z"}}`), 0o600)
	if _, err := agyToken(path); err == nil {
		t.Fatal("expected expired token error")
	}
	_ = os.WriteFile(path, []byte(`{"token":{"access_token":"x","expiry":"2999-01-01T00:00:00Z"}}`), 0o600)
	if tok, err := agyToken(path); err != nil || tok != "x" {
		t.Fatalf("valid token rejected: %v", err)
	}
}

func TestFetchAgyCallsLoadThenQuota(t *testing.T) {
	var methods []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/v1internal:loadCodeAssist" {
			_, _ = w.Write([]byte(`{"cloudaicompanionProject":"p1"}`))
			return
		}
		_, _ = w.Write([]byte(`{"buckets":[{"modelId":"flash","remainingFraction":0.25,"resetTime":"2999-01-01T00:00:00Z"}]}`))
	}))
	defer srv.Close()
	old := agyAPI
	agyAPI = srv.URL + "/v1internal"
	defer func() { agyAPI = old }()
	var load struct {
		Project string `json:"cloudaicompanionProject"`
	}
	if err := agyPost("tok", "loadCodeAssist", `{}`, &load); err != nil || load.Project != "p1" {
		t.Fatalf("load failed: %v %+v", err, load)
	}
	var quota struct {
		Buckets []agyBucket `json:"buckets"`
	}
	if err := agyPost("tok", "retrieveUserQuota", `{"project":"p1"}`, &quota); err != nil || len(agyWindows(quota.Buckets)) != 1 {
		t.Fatalf("quota failed: %v", err)
	}
	if err := agyPost("bad", "retrieveUserQuota", `{}`, &quota); err == nil {
		t.Fatal("expected 401 error")
	}
}
