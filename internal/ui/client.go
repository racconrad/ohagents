package ui

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
	"github.com/racconrad/ohagents/internal/obsidian"
)

const maxResponseBytes = 32 << 20

// requestTimeout bounds every hub call, so a send that hangs fails with a visible error instead of locking the input.
var requestTimeout = 5 * time.Second

// errResponseTooLarge marks a reply the client refuses to read, so it is reported instead of looking like an offline hub.
var errResponseTooLarge = errors.New("hub response too large")

func request(hubURL, method, path string, body any) ([]byte, error) {
	var payload io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		payload = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, hubURL+path, payload)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	client := http.Client{Timeout: requestTimeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(data) > maxResponseBytes {
		return nil, fmt.Errorf("%s: %w (over %d MiB)", path, errResponseTooLarge, maxResponseBytes>>20)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%s: HTTP %d: %s", path, resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return data, nil
}

func fetchStatus(hubURL string) tea.Cmd { return fetchStatusQuery(hubURL, "") }

func fetchStatusQuery(hubURL, query string) tea.Cmd {
	return func() tea.Msg {
		path := "/status"
		if query != "" {
			path += "?" + query
		}
		data, err := request(hubURL, http.MethodGet, path, nil)
		if err != nil {
			return statusError{err}
		}
		var status statusResponseMsg
		if err := json.Unmarshal(data, &status); err != nil {
			return statusError{fmt.Errorf("decode /status: %w", err)}
		}
		return status
	}
}

func postAction(hubURL, path string, body any) tea.Cmd {
	return func() tea.Msg {
		if _, err := request(hubURL, http.MethodPost, path, body); err != nil {
			return err
		}
		return actionSuccessMsg{}
	}
}

func sendChatMessage(hubURL, text string) tea.Cmd {
	return func() tea.Msg {
		if _, err := request(hubURL, http.MethodPost, "/chat", map[string]string{"message": text}); err != nil {
			return err
		}
		return chatSentMsg{Text: text}
	}
}

func sendAgentMessage(hubURL, agentID, text string) tea.Cmd {
	return func() tea.Msg {
		if _, err := request(hubURL, http.MethodPost, "/delegate", map[string]string{"from": "user", "to": agentID, "task": text}); err != nil {
			return err
		}
		return chatSentMsg{Text: text}
	}
}

type skillsMsg []hub.Skill
type mcpMsg []hub.MCPItem
type cachedSkillsMsg []hub.Skill
type cachedMCPMsg []hub.MCPItem

func preloadSkills(hubURL string) tea.Cmd {
	return func() tea.Msg {
		data, err := request(hubURL, http.MethodGet, "/skills", nil)
		if err != nil {
			return nil
		}
		var skills []hub.Skill
		if err := json.Unmarshal(data, &skills); err != nil {
			return nil
		}
		return cachedSkillsMsg(skills)
	}
}

func preloadMCP(hubURL string) tea.Cmd {
	return func() tea.Msg {
		data, err := request(hubURL, http.MethodGet, "/mcp", nil)
		if err != nil {
			return nil
		}
		var items []hub.MCPItem
		if err := json.Unmarshal(data, &items); err != nil {
			return nil
		}
		return cachedMCPMsg(items)
	}
}

func fetchMCP(hubURL string) tea.Cmd {
	return func() tea.Msg {
		data, err := request(hubURL, http.MethodGet, "/mcp", nil)
		if err != nil {
			return err
		}
		var items []hub.MCPItem
		if err := json.Unmarshal(data, &items); err != nil {
			return fmt.Errorf("decode /mcp: %w", err)
		}
		return mcpMsg(items)
	}
}

func fetchSkills(hubURL string) tea.Cmd {
	return func() tea.Msg {
		data, err := request(hubURL, http.MethodGet, "/skills", nil)
		if err != nil {
			return err
		}
		var skills []hub.Skill
		if err := json.Unmarshal(data, &skills); err != nil {
			return fmt.Errorf("decode /skills: %w", err)
		}
		return skillsMsg(skills)
	}
}

func switchLeader(hubURL, id, model string) tea.Cmd {
	return postAction(hubURL, "/leader/switch", map[string]string{"leader_id": id, "model": model})
}

func resetTokens(hubURL string) tea.Cmd { return postAction(hubURL, "/tokens/reset", nil) }

func triggerPanic(hubURL string) tea.Cmd { return postAction(hubURL, "/panic", nil) }

func cancelQueued(hubURL string, index int) tea.Cmd {
	return postAction(hubURL, "/queue/cancel", map[string]int{"index": index})
}

func clearSession(hubURL string) tea.Cmd { return postAction(hubURL, "/session/clear", nil) }

func configureAgentModel(hubURL, agentID, model string) tea.Cmd {
	return postAction(hubURL, "/agents/configure", map[string]any{"agent_id": agentID, "model": model})
}

func configureAgentEffort(hubURL, agentID, effort string) tea.Cmd {
	return postAction(hubURL, "/agents/configure", map[string]any{"agent_id": agentID, "effort": effort})
}

func addNewAgent(hubURL string, payload map[string]any) tea.Cmd {
	return postAction(hubURL, "/agents/add", payload)
}

func resetAgent(hubURL, agentID string) tea.Cmd {
	return postAction(hubURL, "/agents/reset", map[string]string{"agent_id": agentID})
}

type obsidianSyncMsg struct {
	Output string              `json:"output"`
	Tasks  []obsidian.TaskItem `json:"tasks,omitempty"`
}

func syncObsidian(hubURL, project string) tea.Cmd {
	return func() tea.Msg {
		body := map[string]string{}
		if project != "" {
			body["project"] = project
		}
		data, err := request(hubURL, http.MethodPost, "/obsidian/sync", body)
		if err != nil {
			return err
		}
		var resp struct {
			Status string              `json:"status"`
			Output string              `json:"output"`
			Tasks  []obsidian.TaskItem `json:"tasks"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			return fmt.Errorf("decode /obsidian/sync: %w", err)
		}
		return obsidianSyncMsg{
			Output: resp.Output,
			Tasks:  resp.Tasks,
		}
	}
}

type worktreeDiffMsg struct {
	Path string `json:"path"`
	Diff string `json:"diff"`
}

func fetchWorktreeDiff(hubURL, path string) tea.Cmd {
	return func() tea.Msg {
		endpoint := "/worktrees/diff"
		if path != "" {
			endpoint += "?path=" + path
		}
		data, err := request(hubURL, http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}
		var msg worktreeDiffMsg
		if err := json.Unmarshal(data, &msg); err != nil {
			return fmt.Errorf("decode /worktrees/diff: %w", err)
		}
		return msg
	}
}
