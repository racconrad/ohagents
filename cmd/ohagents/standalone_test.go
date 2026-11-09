package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"gopkg.in/yaml.v3"
	"github.com/racconrad/ohagents/internal/config"
)

func TestStartHubStandaloneDisablesPanes(t *testing.T) {
	if testing.Short() {
		t.Skip("integration test starts an HTTP hub and checks provider CLIs")
	}
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
			t.Skipf("sandbox denies TCP listeners: %v", err)
		}
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()
	cfg := config.DefaultConfig()
	cfg.Project.Root = t.TempDir()
	cfg.Hub.Listen = addr
	cfg.Kitty.Socket = filepath.Join(t.TempDir(), "kitty.sock")
	data, err := yaml.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "agents.yaml")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	loaded, url, stop, err := startHub(path, true)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	if loaded.Kitty.Socket != "" {
		t.Fatal("standalone hub retained Kitty socket")
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url+"/status", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var status struct {
		TerminalMode   string `json:"terminal_mode"`
		KittyConnected bool   `json:"kitty_connected"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK || status.TerminalMode != "standalone" || status.KittyConnected {
		t.Fatalf("unexpected status: %d %+v", resp.StatusCode, status)
	}
}
