package hub

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
)

func TestHubEndpoints(t *testing.T) {
	cfg := config.DefaultConfig()
	server := NewServer(cfg)

	// Health check
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	server.handleHealth(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for health, got %d", w.Code)
	}

	// Status check
	req = httptest.NewRequest(http.MethodGet, "/status", nil)
	w = httptest.NewRecorder()
	server.handleStatus(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for status, got %d", w.Code)
	}

	var statusResp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &statusResp); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
}

func TestHubLeaderSwitch(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Agents[1].Models = []config.ModelConfig{{ID: "o3-mini", Tier: "high"}}
	server := NewServer(cfg)

	body, _ := json.Marshal(LeaderSwitchRequest{
		LeaderID: "codex",
		Model:    "o3-mini",
	})
	req := httptest.NewRequest(http.MethodPost, "/leader/switch", bytes.NewReader(body))
	w := httptest.NewRecorder()
	server.handleLeaderSwitch(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for leader switch, got %d", w.Code)
	}

	if server.activeLeaderID != "codex" {
		t.Errorf("expected active leader codex, got %s", server.activeLeaderID)
	}
	if server.activeLeaderModel != "o3-mini" {
		t.Errorf("expected active leader model o3-mini, got %s", server.activeLeaderModel)
	}
}

func TestHubChatValidation(t *testing.T) {
	cfg := config.DefaultConfig()
	server := NewServer(cfg)

	// Empty message
	body, _ := json.Marshal(ChatRequest{Message: ""})
	req := httptest.NewRequest(http.MethodPost, "/chat", bytes.NewReader(body))
	w := httptest.NewRecorder()
	server.handleChat(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 Bad Request for empty chat, got %d", w.Code)
	}
}

func TestHubObsidianSync(t *testing.T) {
	tmpDir := t.TempDir()
	scriptsDir := filepath.Join(tmpDir, "System", "scripts")
	if err := os.MkdirAll(scriptsDir, 0755); err != nil {
		t.Fatal(err)
	}

	fakeScript := filepath.Join(scriptsDir, "tashnotes_sync.py")
	scriptContent := `import sys
proj = sys.argv[2] if len(sys.argv) > 2 else "all"
print(f"synced {proj} -> Projects/Test")
`
	if err := os.WriteFile(fakeScript, []byte(scriptContent), 0755); err != nil {
		t.Fatal(err)
	}

	tasksFile := filepath.Join(tmpDir, "Tasks.md")
	if err := os.WriteFile(tasksFile, []byte("- [ ] [T-1] Test task\n"), 0644); err != nil {
		t.Fatal(err)
	}

	cfg := config.DefaultConfig()
	cfg.Obsidian.Enabled = true
	cfg.Obsidian.VaultPath = tmpDir
	cfg.Obsidian.TasksFile = tasksFile
	server := NewServer(cfg)

	body, _ := json.Marshal(ObsidianSyncRequest{Project: "test-mesh"})
	req := httptest.NewRequest(http.MethodPost, "/obsidian/sync", bytes.NewReader(body))
	w := httptest.NewRecorder()
	server.handleObsidianSync(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for obsidian sync, got %d: %s", w.Code, w.Body.String())
	}

	var resp struct {
		Status string `json:"status"`
		Output string `json:"output"`
		Tasks  []any  `json:"tasks"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
	if resp.Status != "ok" || !strings.Contains(resp.Output, "synced test-mesh") {
		t.Errorf("unexpected sync response: %+v", resp)
	}
	if len(resp.Tasks) != 1 {
		t.Errorf("expected 1 task parsed, got %d", len(resp.Tasks))
	}

	// Verify chat history received telemetry
	found := false
	for _, msg := range server.chatHistory {
		if msg.Sender == "obsidian" && strings.Contains(msg.Text, "Obsidian synchronized") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected obsidian sync message in chatHistory, got: %+v", server.chatHistory)
	}
}
