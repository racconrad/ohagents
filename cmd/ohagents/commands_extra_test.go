package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/racconrad/ohagents/internal/hub"
)

func TestExtraCommands(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/panic", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/session/clear", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/skills", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]hub.Skill{{Name: "test-skill", Kind: "skill", Description: "testing"}})
	})
	mux.HandleFunc("/mcp", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode([]hub.MCPItem{{Server: "engram", Name: "engram", Description: "memory"}})
	})
	mux.HandleFunc("/status", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"active_leader_id": "codex", "active_leader_model": "gpt-6.1-sol"})
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	cmdPanic([]string{"--hub", server.URL})
	cmdClear([]string{"--hub", server.URL})
	cmdSkills([]string{"--hub", server.URL})
	cmdMCP([]string{"--hub", server.URL})
	cmdLeader([]string{"--hub", server.URL})
}
