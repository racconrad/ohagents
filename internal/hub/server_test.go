package hub

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
