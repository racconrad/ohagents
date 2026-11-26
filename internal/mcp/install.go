package mcp

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/racconrad/ohagents/internal/safefile"
)

// ClientTarget describes a native AI environment where ohagents can be registered as an MCP server.
type ClientTarget struct {
	ID         string // claude, codex, antigravity, gemini, opencode
	Name       string
	ConfigPath string
	Format     string // "mcp_servers_json" | "codex_toml" | "opencode_json"
	CLI        string // optional CLI binary name used for presence detection
}

// ClientStatus reports detection and registration state for one native AI client.
type ClientStatus struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	ConfigPath string `json:"config_path"`
	Detected   bool   `json:"detected"`
	Registered bool   `json:"registered"`
	Error      string `json:"error,omitempty"`
}

// DefaultTargets returns the known native AI MCP configuration targets under homeDir.
func DefaultTargets(homeDir string) []ClientTarget {
	xdg := os.Getenv("XDG_CONFIG_HOME")
	if xdg == "" || !strings.HasPrefix(xdg, homeDir) {
		xdg = filepath.Join(homeDir, ".config")
	}
	return []ClientTarget{
		{
			ID:         "claude",
			Name:       "Claude Code",
			ConfigPath: filepath.Join(homeDir, ".claude.json"),
			Format:     "mcp_servers_json",
			CLI:        "claude",
		},
		{
			ID:         "codex",
			Name:       "Codex",
			ConfigPath: filepath.Join(homeDir, ".codex", "config.toml"),
			Format:     "codex_toml",
			CLI:        "codex",
		},
		{
			ID:         "antigravity",
			Name:       "Antigravity",
			ConfigPath: filepath.Join(homeDir, ".gemini", "antigravity-cli", "mcp_config.json"),
			Format:     "mcp_servers_json",
			CLI:        "agy",
		},
		{
			ID:         "gemini",
			Name:       "Gemini CLI",
			ConfigPath: filepath.Join(homeDir, ".gemini", "settings.json"),
			Format:     "mcp_servers_json",
			CLI:        "gemini",
		},
		{
			ID:         "opencode",
			Name:       "OpenCode",
			ConfigPath: filepath.Join(xdg, "opencode", "opencode.json"),
			Format:     "opencode_json",
			CLI:        "opencode",
		},
	}
}

// DetectClients inspects all known native AI clients for presence and ohagents MCP registration.
func DetectClients(homeDir string, lookPath func(string) (string, error)) []ClientStatus {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	targets := DefaultTargets(homeDir)
	statuses := make([]ClientStatus, 0, len(targets))
	for _, t := range targets {
		st := ClientStatus{
			ID:         t.ID,
			Name:       t.Name,
			ConfigPath: t.ConfigPath,
		}
		_, fileErr := os.Stat(t.ConfigPath)
		_, dirErr := os.Stat(filepath.Dir(t.ConfigPath))
		cliFound := false
		if t.CLI != "" {
			_, err := lookPath(t.CLI)
			cliFound = err == nil
		}
		st.Detected = fileErr == nil || cliFound || (filepath.Dir(t.ConfigPath) != homeDir && dirErr == nil)
		if fileErr == nil {
			reg, err := isRegistered(t)
			st.Registered = reg
			if err != nil {
				st.Error = err.Error()
			}
		}
		statuses = append(statuses, st)
	}
	return statuses
}

// InstallClients registers ohagents in the selected (or all detected) native AI clients.
func InstallClients(homeDir, binaryPath, configPath string, selected []string, lookPath func(string) (string, error)) ([]ClientStatus, error) {
	targets := filterTargets(DefaultTargets(homeDir), selected, homeDir, lookPath)
	args := []string{"mcp", "serve"}
	if configPath != "" {
		args = append(args, "--config", configPath)
	}
	var results []ClientStatus
	var firstErr error
	for _, t := range targets {
		st := ClientStatus{ID: t.ID, Name: t.Name, ConfigPath: t.ConfigPath, Detected: true}
		if err := installTarget(t, binaryPath, args); err != nil {
			st.Error = err.Error()
			if firstErr == nil {
				firstErr = err
			}
		} else {
			st.Registered = true
		}
		results = append(results, st)
	}
	return results, firstErr
}

// UninstallClients removes the ohagents MCP entry from selected (or all registered) native AI clients.
func UninstallClients(homeDir string, selected []string) ([]ClientStatus, error) {
	all := DefaultTargets(homeDir)
	var targets []ClientTarget
	for _, t := range all {
		if len(selected) > 0 && !containsFold(selected, t.ID) {
			continue
		}
		if _, err := os.Stat(t.ConfigPath); err != nil {
			continue
		}
		targets = append(targets, t)
	}
	var results []ClientStatus
	var firstErr error
	for _, t := range targets {
		st := ClientStatus{ID: t.ID, Name: t.Name, ConfigPath: t.ConfigPath, Detected: true}
		if err := uninstallTarget(t); err != nil {
			st.Error = err.Error()
			if firstErr == nil {
				firstErr = err
			}
		}
		results = append(results, st)
	}
	return results, firstErr
}

func filterTargets(all []ClientTarget, selected []string, homeDir string, lookPath func(string) (string, error)) []ClientTarget {
	if len(selected) > 0 {
		var out []ClientTarget
		for _, t := range all {
			if containsFold(selected, t.ID) {
				out = append(out, t)
			}
		}
		return out
	}
	statuses := DetectClients(homeDir, lookPath)
	var out []ClientTarget
	for i, st := range statuses {
		if st.Detected {
			out = append(out, all[i])
		}
	}
	return out
}

func containsFold(list []string, target string) bool {
	return slices.ContainsFunc(list, func(s string) bool {
		return strings.EqualFold(strings.TrimSpace(s), target)
	})
}

func isRegistered(t ClientTarget) (bool, error) {
	data, err := os.ReadFile(t.ConfigPath)
	if err != nil {
		return false, err
	}
	switch t.Format {
	case "mcp_servers_json":
		var doc map[string]any
		if err := json.Unmarshal(data, &doc); err != nil {
			return false, fmt.Errorf("invalid json: %w", err)
		}
		servers, _ := doc["mcpServers"].(map[string]any)
		_, ok := servers["ohagents"]
		return ok, nil
	case "opencode_json":
		var doc map[string]any
		if err := json.Unmarshal(data, &doc); err != nil {
			return false, fmt.Errorf("invalid json: %w", err)
		}
		servers, _ := doc["mcp"].(map[string]any)
		_, ok := servers["ohagents"]
		return ok, nil
	case "codex_toml":
		for _, line := range strings.Split(string(data), "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "[mcp_servers.ohagents]" || trimmed == `[mcp_servers."ohagents"]` {
				return true, nil
			}
		}
		return false, nil
	default:
		return false, fmt.Errorf("unsupported format %q", t.Format)
	}
}

func installTarget(t ClientTarget, binaryPath string, args []string) error {
	switch t.Format {
	case "mcp_servers_json":
		return upsertJSONKey(t.ConfigPath, "mcpServers", "ohagents", map[string]any{
			"command": binaryPath,
			"args":    args,
		})
	case "opencode_json":
		cmd := append([]string{binaryPath}, args...)
		return upsertJSONKey(t.ConfigPath, "mcp", "ohagents", map[string]any{
			"type":    "local",
			"command": cmd,
			"enabled": true,
		})
	case "codex_toml":
		return upsertCodexTOML(t.ConfigPath, binaryPath, args)
	default:
		return fmt.Errorf("unsupported format %q", t.Format)
	}
}

func uninstallTarget(t ClientTarget) error {
	switch t.Format {
	case "mcp_servers_json":
		return deleteJSONKey(t.ConfigPath, "mcpServers", "ohagents")
	case "opencode_json":
		return deleteJSONKey(t.ConfigPath, "mcp", "ohagents")
	case "codex_toml":
		return deleteCodexTOML(t.ConfigPath)
	default:
		return fmt.Errorf("unsupported format %q", t.Format)
	}
}

func upsertJSONKey(path, section, key string, entry any) error {
	doc := map[string]any{}
	perm := os.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if len(strings.TrimSpace(string(data))) > 0 {
			if err := json.Unmarshal(data, &doc); err != nil {
				return fmt.Errorf("parse %s: %w", path, err)
			}
		}
	}
	sub, _ := doc[section].(map[string]any)
	if sub == nil {
		sub = map[string]any{}
	}
	sub[key] = entry
	doc[section] = sub
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(out, '\n'), perm)
}

func deleteJSONKey(path, section, key string) error {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("parse %s: %w", path, err)
	}
	sub, _ := doc[section].(map[string]any)
	if sub == nil {
		return nil
	}
	if _, exists := sub[key]; !exists {
		return nil
	}
	delete(sub, key)
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(path, append(out, '\n'), info.Mode().Perm())
}

func upsertCodexTOML(path, binaryPath string, args []string) error {
	var existing string
	perm := os.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		existing = string(data)
	}
	cleaned := stripTOMLSection(existing, "[mcp_servers.ohagents]")
	cleaned = stripTOMLSection(cleaned, `[mcp_servers."ohagents"]`)

	quotedArgs := make([]string, len(args))
	for i, a := range args {
		quotedArgs[i] = fmt.Sprintf("%q", a)
	}
	block := fmt.Sprintf("[mcp_servers.ohagents]\ncommand = %q\nargs = [%s]\n", binaryPath, strings.Join(quotedArgs, ", "))

	var out string
	if strings.TrimSpace(cleaned) == "" {
		out = block
	} else {
		out = strings.TrimRight(cleaned, "\n") + "\n\n" + block
	}
	return writeAtomic(path, []byte(out), perm)
}

func deleteCodexTOML(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	cleaned := stripTOMLSection(string(data), "[mcp_servers.ohagents]")
	cleaned = stripTOMLSection(cleaned, `[mcp_servers."ohagents"]`)
	return writeAtomic(path, []byte(cleaned), info.Mode().Perm())
}

func stripTOMLSection(content, header string) string {
	lines := strings.Split(content, "\n")
	out := make([]string, 0, len(lines))
	skipping := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == header {
			skipping = true
			continue
		}
		if skipping && strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
			skipping = false
		}
		if !skipping {
			out = append(out, line)
		}
	}
	return strings.TrimRight(strings.Join(out, "\n"), "\n") + "\n"
}

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	return safefile.Write(path, data, perm)
}
