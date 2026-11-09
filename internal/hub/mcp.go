package hub

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// MCPItem represents a discovered MCP server or tool with rich metadata.
type MCPItem struct {
	Server      string   `json:"server"`
	Tool        string   `json:"tool,omitempty"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Parameters  []string `json:"parameters,omitempty"`
	Source      string   `json:"source,omitempty"` // "antigravity", "codex", "claude", "project"
	Type        string   `json:"type,omitempty"`   // "server" | "tool"
}

// discoverMCP returns discovered MCP items, utilizing a thread-safe TTL cache.
func (s *Server) discoverMCP() []MCPItem {
	return s.discoverMCPCached(false)
}

// discoverMCPCached discovers MCP items with cache support or forced refresh.
func (s *Server) discoverMCPCached(force bool) []MCPItem {
	s.mcpMu.RLock()
	if !force && s.mcpCache != nil && time.Since(s.mcpCacheTime) < 30*time.Second {
		defer s.mcpMu.RUnlock()
		cached := make([]MCPItem, len(s.mcpCache))
		copy(cached, s.mcpCache)
		return cached
	}
	s.mcpMu.RUnlock()

	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	if !force && s.mcpCache != nil && time.Since(s.mcpCacheTime) < 30*time.Second {
		cached := make([]MCPItem, len(s.mcpCache))
		copy(cached, s.mcpCache)
		return cached
	}

	home, _ := os.UserHomeDir()
	found := map[string]MCPItem{}

	add := func(item MCPItem) {
		key := item.Server + "/" + item.Tool
		if existing, exists := found[key]; !exists {
			found[key] = item
		} else {
			// Merge richer metadata if available
			if existing.Description == "" && item.Description != "" {
				existing.Description = item.Description
			}
			if len(existing.Parameters) == 0 && len(item.Parameters) > 0 {
				existing.Parameters = item.Parameters
			}
			if existing.Source == "" && item.Source != "" {
				existing.Source = item.Source
			}
			if existing.Type == "" && item.Type != "" {
				existing.Type = item.Type
			}
			found[key] = existing
		}
	}

	// 1. Antigravity MCP directory in ~/.gemini/antigravity-cli/mcp/
	if home != "" {
		mcpDir := filepath.Join(home, ".gemini", "antigravity-cli", "mcp")
		if entries, err := os.ReadDir(mcpDir); err == nil {
			for _, entry := range entries {
				if !entry.IsDir() {
					continue
				}
				serverName := entry.Name()
				serverPath := filepath.Join(mcpDir, serverName)

				serverDesc := "MCP server: " + serverName
				if instrData, err := os.ReadFile(filepath.Join(serverPath, "instructions.md")); err == nil {
					for _, line := range strings.Split(string(instrData), "\n") {
						trimmed := strings.TrimSpace(line)
						if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
							serverDesc = trimmed
							break
						}
					}
				}

				add(MCPItem{
					Server:      serverName,
					Name:        serverName,
					Description: serverDesc,
					Source:      "antigravity",
					Type:        "server",
				})

				toolFiles, _ := filepath.Glob(filepath.Join(serverPath, "*.json"))
				for _, tf := range toolFiles {
					toolName := strings.TrimSuffix(filepath.Base(tf), ".json")
					desc := "MCP tool " + serverName + ":" + toolName
					var params []string

					if data, err := os.ReadFile(tf); err == nil {
						var parsed struct {
							Description string `json:"description"`
							InputSchema struct {
								Properties map[string]any `json:"properties"`
							} `json:"inputSchema"`
						}
						if json.Unmarshal(data, &parsed) == nil {
							if parsed.Description != "" {
								desc = strings.SplitN(strings.TrimSpace(parsed.Description), "\n", 2)[0]
							}
							for p := range parsed.InputSchema.Properties {
								params = append(params, p)
							}
							sort.Strings(params)
						}
					}

					add(MCPItem{
						Server:      serverName,
						Tool:        toolName,
						Name:        serverName + "." + toolName,
						Description: desc,
						Parameters:  params,
						Source:      "antigravity",
						Type:        "tool",
					})
				}
			}
		}
	}

	// 2. Codex config in ~/.codex/config.toml
	if home != "" {
		codexConfig := filepath.Join(home, ".codex", "config.toml")
		if data, err := os.ReadFile(codexConfig); err == nil {
			lines := strings.Split(string(data), "\n")
			for _, line := range lines {
				line = strings.TrimSpace(line)
				if strings.HasPrefix(line, "[mcp_servers.") && strings.HasSuffix(line, "]") {
					serverName := strings.TrimSuffix(strings.TrimPrefix(line, "[mcp_servers."), "]")
					serverName = strings.Trim(serverName, `"'`)
					add(MCPItem{
						Server:      serverName,
						Name:        serverName,
						Description: "Codex MCP server: " + serverName,
						Source:      "codex",
						Type:        "server",
					})
				}
			}
		}
	}

	// 3. Claude settings & Claude Desktop config
	if home != "" {
		claudeSettings := filepath.Join(home, ".claude", "settings.json")
		if data, err := os.ReadFile(claudeSettings); err == nil {
			var parsed struct {
				Permissions struct {
					Allow []string `json:"allow"`
				} `json:"permissions"`
			}
			if json.Unmarshal(data, &parsed) == nil {
				for _, perm := range parsed.Permissions.Allow {
					if strings.HasPrefix(perm, "mcp__") {
						parts := strings.Split(perm, "__")
						if len(parts) >= 2 {
							server := parts[1]
							tool := ""
							if len(parts) >= 3 {
								tool = parts[2]
							}
							name := server
							itemType := "server"
							if tool != "" && tool != "*" {
								name = server + "." + tool
								itemType = "tool"
							}
							add(MCPItem{
								Server:      server,
								Tool:        tool,
								Name:        name,
								Description: "Claude MCP: " + name,
								Source:      "claude",
								Type:        itemType,
							})
						}
					}
				}
			}
		}

		// Also check ~/.config/Claude/claude_desktop_config.json and ~/.claude.json
		for _, confPath := range []string{
			filepath.Join(home, ".config", "Claude", "claude_desktop_config.json"),
			filepath.Join(home, ".claude.json"),
		} {
			if data, err := os.ReadFile(confPath); err == nil {
				var parsed struct {
					MCPServers map[string]any `json:"mcpServers"`
				}
				if json.Unmarshal(data, &parsed) == nil {
					for srv := range parsed.MCPServers {
						add(MCPItem{
							Server:      srv,
							Name:        srv,
							Description: "Claude Desktop MCP: " + srv,
							Source:      "claude",
							Type:        "server",
						})
					}
				}
			}
		}
	}

	// 4. Project .mcp.json if exists
	if s.cfg != nil && s.cfg.Project.Root != "" {
		mcpProject := filepath.Join(s.cfg.Project.Root, ".mcp.json")
		if data, err := os.ReadFile(mcpProject); err == nil {
			var parsed struct {
				MCPServers map[string]any `json:"mcpServers"`
			}
			if json.Unmarshal(data, &parsed) == nil {
				for server := range parsed.MCPServers {
					add(MCPItem{
						Server:      server,
						Name:        server,
						Description: "Project MCP server: " + server,
						Source:      "project",
						Type:        "server",
					})
				}
			}
		}
	}

	items := make([]MCPItem, 0, len(found))
	for _, it := range found {
		items = append(items, it)
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Server != items[j].Server {
			return items[i].Server < items[j].Server
		}
		return items[i].Name < items[j].Name
	})

	s.mcpCache = items
	s.mcpCacheTime = time.Now()
	return items
}

func (s *Server) handleMCP(w http.ResponseWriter, r *http.Request) {
	refresh := r.URL.Query().Get("refresh") == "true" || r.URL.Query().Get("force") == "true"
	writeJSON(w, http.StatusOK, s.discoverMCPCached(refresh))
}

func (s *Server) handleMCPRefresh(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.discoverMCPCached(true))
}
