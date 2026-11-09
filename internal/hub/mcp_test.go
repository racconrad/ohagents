package hub

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestDiscoverMCPAndHandleEndpoint(t *testing.T) {
	tempDir := t.TempDir()
	mcpDir := filepath.Join(tempDir, ".gemini", "antigravity-cli", "mcp", "testserver")
	if err := os.MkdirAll(mcpDir, 0755); err != nil {
		t.Fatal(err)
	}

	// Instructions file for server description
	instructions := "# Test Server\nHigh performance test server for MCP tools."
	if err := os.WriteFile(filepath.Join(mcpDir, "instructions.md"), []byte(instructions), 0644); err != nil {
		t.Fatal(err)
	}

	toolSchema := `{"name":"testtool","description":"A tool for unit testing","inputSchema":{"type":"object","properties":{"arg1":{"type":"string"},"arg2":{"type":"number"}}}}`
	if err := os.WriteFile(filepath.Join(mcpDir, "testtool.json"), []byte(toolSchema), 0644); err != nil {
		t.Fatal(err)
	}

	origHome := os.Getenv("HOME")
	defer os.Setenv("HOME", origHome)
	os.Setenv("HOME", tempDir)

	s := executionServer(t, nil)
	items := s.discoverMCP()
	if len(items) == 0 {
		t.Fatal("expected discovered MCP items, got none")
	}

	foundServer := false
	foundTool := false
	for _, it := range items {
		if it.Server == "testserver" && it.Tool == "" {
			foundServer = true
			if it.Description != "High performance test server for MCP tools." {
				t.Fatalf("unexpected server description from instructions.md: %q", it.Description)
			}
		}
		if it.Server == "testserver" && it.Tool == "testtool" {
			foundTool = true
			if it.Name != "testserver.testtool" {
				t.Fatalf("unexpected name: %s", it.Name)
			}
			if len(it.Parameters) != 2 || it.Parameters[0] != "arg1" || it.Parameters[1] != "arg2" {
				t.Fatalf("expected parameters [arg1, arg2], got: %v", it.Parameters)
			}
		}
	}
	if !foundServer {
		t.Fatalf("server not found in items: %+v", items)
	}
	if !foundTool {
		t.Fatalf("tool not found in discovered items: %+v", items)
	}

	// Normal GET /mcp
	req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	w := httptest.NewRecorder()
	s.handleMCP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", w.Code)
	}
	var resp []MCPItem
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("invalid json reply: %v", err)
	}
	if len(resp) != len(items) {
		t.Fatalf("mismatched count in endpoint: %d vs %d", len(resp), len(items))
	}

	// GET /mcp/refresh
	wRefresh := httptest.NewRecorder()
	reqRefresh := httptest.NewRequest(http.MethodGet, "/mcp/refresh", nil)
	s.handleMCPRefresh(wRefresh, reqRefresh)
	if wRefresh.Code != http.StatusOK {
		t.Fatalf("expected 200 OK from /mcp/refresh, got %d", wRefresh.Code)
	}
}
