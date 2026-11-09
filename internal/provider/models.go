package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/racconrad/ohagents/internal/config"
)

// ModelInfo is a model a provider CLI offers, with the reasoning efforts it accepts.
type ModelInfo struct {
	ID            string   `json:"id"`
	Name          string   `json:"name,omitempty"`
	Efforts       []string `json:"efforts,omitempty"`
	DefaultEffort string   `json:"default_effort,omitempty"`
}

// ModelLister is implemented by drivers that can report the models their CLI offers.
type ModelLister interface {
	Models(agent config.AgentConfig) ([]ModelInfo, error)
}

// AvailableModels lists what the agent's provider CLI offers; ok is false when the provider cannot say.
func AvailableModels(agent config.AgentConfig) (models []ModelInfo, ok bool, err error) {
	driver, err := GetDriver(agent.App)
	if err != nil {
		return nil, false, err
	}
	lister, isLister := driver.(ModelLister)
	if !isLister {
		return nil, false, nil
	}
	models, err = lister.Models(agent)
	return models, true, err
}

var claudeEfforts = []string{"low", "medium", "high", "xhigh", "max"}

// The claude CLI has no model listing, so this is its documented alias and full-name set.
func (claudeDriver) Models(config.AgentConfig) ([]ModelInfo, error) {
	var out []ModelInfo
	for _, id := range []string{"fable", "opus", "sonnet", "haiku", "claude-fable-5-1", "claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"} {
		out = append(out, ModelInfo{ID: id, Efforts: claudeEfforts})
	}
	return out, nil
}

// Codex keeps its catalog, including supported efforts, in models_cache.json.
func (codexDriver) Models(config.AgentConfig) ([]ModelInfo, error) {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		userHome, err := os.UserHomeDir()
		if err != nil {
			return nil, err
		}
		home = filepath.Join(userHome, ".codex")
	}
	data, err := os.ReadFile(filepath.Join(home, "models_cache.json"))
	if err != nil {
		return nil, errors.New("run codex once to create its model cache")
	}
	return parseCodexModels(data)
}

func parseCodexModels(data []byte) ([]ModelInfo, error) {
	var cache struct {
		Models []struct {
			Slug        string `json:"slug"`
			DisplayName string `json:"display_name"`
			Default     string `json:"default_reasoning_level"`
			Visibility  string `json:"visibility"`
			Levels      []struct {
				Effort string `json:"effort"`
			} `json:"supported_reasoning_levels"`
		} `json:"models"`
	}
	if err := json.Unmarshal(data, &cache); err != nil {
		return nil, err
	}
	var out []ModelInfo
	for _, m := range cache.Models {
		if m.Visibility == "hide" {
			continue
		}
		info := ModelInfo{ID: m.Slug, Name: m.DisplayName, DefaultEffort: m.Default}
		for _, l := range m.Levels {
			info.Efforts = append(info.Efforts, l.Effort)
		}
		out = append(out, info)
	}
	return out, nil
}

// agy lists its models with `agy models` (no model usage). Reasoning level is part of each model id.
func (agyDriver) Models(agent config.AgentConfig) ([]ModelInfo, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, commandOr(agent, "agy"), "models").Output()
	if err != nil {
		return nil, errors.New("agy models failed")
	}
	return parseAgyModels(output), nil
}

func parseAgyModels(output []byte) []ModelInfo {
	var out []ModelInfo
	scanner := bufio.NewScanner(bytes.NewReader(output))
	for scanner.Scan() {
		id, name, found := strings.Cut(scanner.Text(), "\t")
		if found && strings.TrimSpace(id) != "" {
			out = append(out, ModelInfo{ID: strings.TrimSpace(id), Name: strings.TrimSpace(name)})
		}
	}
	return out
}
