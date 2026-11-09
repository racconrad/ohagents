package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("DefaultConfig() is invalid: %v", err)
	}

	if len(cfg.Agents) != 3 {
		t.Errorf("expected 3 default agents, got %d", len(cfg.Agents))
	}

	if !cfg.ModelRouting.Enabled {
		t.Errorf("expected model routing enabled by default")
	}

	if cfg.TokenSafeguard.MaxSessionTokens == 0 {
		t.Errorf("expected non-zero token safeguard")
	}
}

func TestConfigValidation_NoLeader(t *testing.T) {
	cfg := DefaultConfig()
	for i := range cfg.Agents {
		cfg.Agents[i].Role = "worker"
	}

	if err := cfg.Validate(); err == nil {
		t.Errorf("expected error when no leader is configured")
	}
}

func TestConfigValidation_InsecureListen(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Hub.Listen = "0.0.0.0:9099"
	if err := cfg.Validate(); err == nil {
		t.Errorf("expected validation error for 0.0.0.0 listen address")
	}
}

func TestConfigSaveAndLoad(t *testing.T) {
	tmpDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmpDir) // keep the user's real global config out of the test
	confPath := filepath.Join(tmpDir, "agents.yaml")

	cfg := DefaultConfig()
	if err := cfg.Save(confPath); err != nil {
		t.Fatalf("failed to save config: %v", err)
	}

	loaded, err := Load(confPath)
	if err != nil {
		t.Fatalf("failed to load saved config: %v", err)
	}

	if loaded.Project.Name != cfg.Project.Name {
		t.Errorf("expected project name %q, got %q", cfg.Project.Name, loaded.Project.Name)
	}
	if len(loaded.Agents) != len(cfg.Agents) {
		t.Errorf("agent count mismatch")
	}

	// Verify file permissions are 0600
	info, err := os.Stat(confPath)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0600 {
		t.Errorf("expected 0600 permissions, got %04o", perm)
	}
}

func TestHierarchicalConfigMergesGlobalAndProject(t *testing.T) {
	tempGlobalDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tempGlobalDir)

	globalConfDir := filepath.Join(tempGlobalDir, "kagents")
	if err := os.MkdirAll(globalConfDir, 0755); err != nil {
		t.Fatal(err)
	}

	globalCfg := DefaultConfig()
	globalCfg.Agents = []AgentConfig{
		{ID: "leader", Role: "leader", App: "claude", Command: "claude", Model: "sonnet"},
		{ID: "global-worker", Role: "worker", App: "agy", Command: "agy", Model: "default"},
	}
	globalCfgPath := filepath.Join(globalConfDir, "agents.yaml")
	if err := globalCfg.Save(globalCfgPath); err != nil {
		t.Fatal(err)
	}

	// Case 1: Project with no agents.yaml inherits global config cleanly
	loadedNoProject, err := Load("")
	if err != nil {
		t.Fatalf("expected global config to load when no project config exists: %v", err)
	}
	if len(loadedNoProject.Agents) != 2 || loadedNoProject.Agents[1].ID != "global-worker" {
		t.Fatalf("unexpected global agents: %+v", loadedNoProject.Agents)
	}

	// Case 2: Project config overrides leader model and adds a project worker
	projectDir := t.TempDir()
	projectConfPath := filepath.Join(projectDir, "agents.yaml")
	projectCfg := DefaultConfig()
	projectCfg.Agents = []AgentConfig{
		{ID: "leader", Role: "leader", App: "claude", Command: "claude", Model: "opus"},
		{ID: "project-worker", Role: "worker", App: "codex", Command: "codex", Model: "default"},
	}
	if err := projectCfg.Save(projectConfPath); err != nil {
		t.Fatal(err)
	}

	loadedMerged, err := Load(projectConfPath)
	if err != nil {
		t.Fatalf("failed to load merged config: %v", err)
	}
	if len(loadedMerged.Agents) != 3 {
		t.Fatalf("expected 3 merged agents, got %d: %+v", len(loadedMerged.Agents), loadedMerged.Agents)
	}
	if loadedMerged.Agents[0].Model != "opus" {
		t.Errorf("expected leader model to be overridden by project config to 'opus', got %q", loadedMerged.Agents[0].Model)
	}
}
