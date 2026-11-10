package provider

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/racconrad/ohagents/internal/config"
)

type acpDriver struct {
	defaultCommand string
}

func (d acpDriver) DefaultCommand() string {
	if d.defaultCommand != "" {
		return d.defaultCommand
	}
	return "opencode"
}

func (d acpDriver) SupportsPlan() bool {
	return true
}

func (d acpDriver) Decode(data []byte) (Result, error) {
	var resp jsonrpcMessage
	if err := json.Unmarshal(data, &resp); err == nil && (resp.Result != nil || resp.Error != nil) {
		if resp.Error != nil {
			return Result{}, fmt.Errorf("acp error %d: %s", resp.Error.Code, resp.Error.Message)
		}
		var promptRes acpPromptResult
		if err := json.Unmarshal(resp.Result, &promptRes); err == nil && promptRes.Output != "" {
			return Result{
				Output:       promptRes.Output,
				InputTokens:  promptRes.InputTokens,
				OutputTokens: promptRes.OutputTokens,
				UsageKnown:   promptRes.InputTokens > 0 || promptRes.OutputTokens > 0,
				SessionID:    promptRes.SessionID,
			}, nil
		}
		return Result{Output: string(resp.Result)}, nil
	}
	return Result{Output: string(data)}, nil
}

func (d acpDriver) Invocation(agent config.AgentConfig, prompt, model string, planOnly bool) (string, []string, error) {
	cmd := commandOr(agent, d.DefaultCommand())
	args := []string{"acp"}
	if len(agent.Args) > 0 {
		args = make([]string, len(agent.Args))
		copy(args, agent.Args)
	}
	return cmd, args, nil
}

func (d acpDriver) Resume(args []string, sessionID string) []string {
	if sessionID == "" {
		return args
	}
	return append(args, "--resume", sessionID)
}

type jsonrpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      any             `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *jsonrpcError   `json:"error,omitempty"`
}

type jsonrpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type acpPromptResult struct {
	Output       string   `json:"output"`
	Status       string   `json:"status,omitempty"`
	SessionID    string   `json:"sessionId,omitempty"`
	InputTokens  int64    `json:"inputTokens,omitempty"`
	OutputTokens int64    `json:"outputTokens,omitempty"`
	Skills       []string `json:"skills,omitempty"`
	MCP          []string `json:"mcp,omitempty"`
}

type acpChunkNotification struct {
	SessionID string `json:"sessionId"`
	Delta     string `json:"delta"`
}

type acpUsageNotification struct {
	SessionID    string `json:"sessionId"`
	InputTokens  int64  `json:"inputTokens"`
	OutputTokens int64  `json:"outputTokens"`
}

type acpToolNotification struct {
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	Type      string `json:"type"` // "skill" or "mcp"
}

// RunDirect launches the ACP agent process and speaks JSON-RPC 2.0 over stdio pipes.
func (d acpDriver) RunDirect(ctx context.Context, req Request) (Result, error) {
	cmdName, args, err := d.Invocation(req.Agent, req.Prompt, req.Model, req.PlanOnly)
	if err != nil {
		return Result{}, err
	}

	root := req.Root
	if root == "" {
		root = "."
	}
	dir := req.Agent.Cwd
	if req.Agent.Worktree != "" {
		dir = req.Agent.Worktree
	}
	if dir == "" {
		dir = root
	} else if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}

	cmd := exec.CommandContext(ctx, cmdName, args...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	for k, v := range req.Agent.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}

	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		return Result{}, fmt.Errorf("acp stdin pipe: %w", err)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdinPipe.Close()
		return Result{}, fmt.Errorf("acp stdout pipe: %w", err)
	}

	if err := cmd.Start(); err != nil {
		_ = stdinPipe.Close()
		_ = stdoutPipe.Close()
		return Result{}, fmt.Errorf("acp process %q start failed: %w", cmdName, err)
	}

	defer func() {
		_ = stdinPipe.Close()
		_ = cmd.Wait()
	}()

	res, runErr := RunACPStream(ctx, stdoutPipe, stdinPipe, req)
	res.Command = cmdName + " " + strings.Join(args, " ")
	return res, runErr
}

// RunACPStream executes the ACP JSON-RPC handshake, session creation, and prompt streaming over arbitrary reader/writer.
func RunACPStream(ctx context.Context, r io.Reader, w io.Writer, req Request) (Result, error) {
	scanner := bufio.NewScanner(r)
	buf := make([]byte, 0, 64*1024)
	scanner.Buffer(buf, 1024*1024)

	var nextID int64
	sendReq := func(method string, params any) (int64, error) {
		id := atomic.AddInt64(&nextID, 1)
		msg := map[string]any{
			"jsonrpc": "2.0",
			"id":      id,
			"method":  method,
			"params":  params,
		}
		data, err := json.Marshal(msg)
		if err != nil {
			return 0, err
		}
		data = append(data, '\n')
		if _, err := w.Write(data); err != nil {
			return 0, err
		}
		return id, nil
	}

	// 1. Initialize Handshake
	initID, err := sendReq("initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"clientInfo": map[string]string{
			"name":    "ohagents",
			"version": "1.0.0",
		},
		"capabilities": map[string]bool{
			"streaming": true,
			"tools":     true,
		},
	})
	if err != nil {
		return Result{}, fmt.Errorf("acp initialize send: %w", err)
	}

	sessionID := req.SessionID
	var promptID int64
	var pendingSessionID int64
	var initialized bool

	result := Result{
		SessionID: sessionID,
	}
	var outputBuilder strings.Builder
	var outputMu sync.Mutex

	// Helper to send prompt once session is confirmed
	sendPrompt := func(sID string) error {
		pID, pErr := sendReq("session/prompt", map[string]any{
			"sessionId": sID,
			"prompt":    req.Prompt,
			"model":     req.Model,
			"planOnly":  req.PlanOnly,
		})
		if pErr != nil {
			return fmt.Errorf("acp session/prompt send: %w", pErr)
		}
		promptID = pID
		return nil
	}

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}

		var msg jsonrpcMessage
		if err := json.Unmarshal(line, &msg); err != nil {
			continue
		}

		// Handle initialize response
		if !initialized {
			if idNum, ok := toInt64(msg.ID); ok && idNum == initID {
				if msg.Error != nil {
					return Result{}, fmt.Errorf("acp initialize failed (%d): %s", msg.Error.Code, msg.Error.Message)
				}
				initialized = true

				// 2. Create or resume session
				if sessionID != "" {
					sID, err := sendReq("session/resume", map[string]any{
						"sessionId": sessionID,
					})
					if err != nil {
						return Result{}, err
					}
					pendingSessionID = sID
				} else {
					sID, err := sendReq("session/new", map[string]any{
						"model": req.Model,
						"cwd":   req.Agent.Cwd,
					})
					if err != nil {
						return Result{}, err
					}
					pendingSessionID = sID
				}
				continue
			}
		}

		// Handle session response
		if pendingSessionID > 0 {
			if idNum, ok := toInt64(msg.ID); ok && idNum == pendingSessionID {
				pendingSessionID = 0
				if msg.Error != nil {
					// Fallback to session/new if resume failed
					if sessionID != "" {
						sessionID = ""
						sID, err := sendReq("session/new", map[string]any{
							"model": req.Model,
							"cwd":   req.Agent.Cwd,
						})
						if err != nil {
							return Result{}, err
						}
						pendingSessionID = sID
						continue
					}
					return Result{}, fmt.Errorf("acp session error (%d): %s", msg.Error.Code, msg.Error.Message)
				}

				var sRes struct {
					SessionID string `json:"sessionId"`
				}
				_ = json.Unmarshal(msg.Result, &sRes)
				if sRes.SessionID != "" {
					sessionID = sRes.SessionID
					result.SessionID = sessionID
				}

				// 3. Send Prompt
				if err := sendPrompt(sessionID); err != nil {
					return Result{}, err
				}
				continue
			}
		}

		// Handle streaming notifications
		switch msg.Method {
		case "session/chunk":
			var chunk acpChunkNotification
			if err := json.Unmarshal(msg.Params, &chunk); err == nil && chunk.Delta != "" {
				outputMu.Lock()
				outputBuilder.WriteString(chunk.Delta)
				outputMu.Unlock()

				if req.OnProgress != nil {
					req.OnProgress(Progress{
						At:     time.Now(),
						State:  "running",
						Stream: "stdout",
						Text:   chunk.Delta,
					})
				}
			}
		case "session/usage":
			var usage acpUsageNotification
			if err := json.Unmarshal(msg.Params, &usage); err == nil {
				result.InputTokens = usage.InputTokens
				result.OutputTokens = usage.OutputTokens
				result.UsageKnown = true
			}
		case "session/tool":
			var tool acpToolNotification
			if err := json.Unmarshal(msg.Params, &tool); err == nil && tool.Name != "" {
				if tool.Type == "mcp" {
					result.MCP = appendUnique(result.MCP, tool.Name)
				} else {
					result.Skills = appendUnique(result.Skills, tool.Name)
				}
			}
		}

		// Handle prompt response (final result)
		if promptID > 0 {
			if idNum, ok := toInt64(msg.ID); ok && idNum == promptID {
				if msg.Error != nil {
					return Result{}, fmt.Errorf("acp prompt error (%d): %s", msg.Error.Code, msg.Error.Message)
				}
				var pRes acpPromptResult
				if err := json.Unmarshal(msg.Result, &pRes); err == nil {
					outputMu.Lock()
					if pRes.Output != "" {
						result.Output = pRes.Output
					} else {
						result.Output = outputBuilder.String()
					}
					outputMu.Unlock()

					if pRes.InputTokens > 0 || pRes.OutputTokens > 0 {
						result.InputTokens = pRes.InputTokens
						result.OutputTokens = pRes.OutputTokens
						result.UsageKnown = true
					}
					if len(pRes.Skills) > 0 {
						result.Skills = appendUnique(result.Skills, pRes.Skills...)
					}
					if len(pRes.MCP) > 0 {
						result.MCP = appendUnique(result.MCP, pRes.MCP...)
					}
					if pRes.SessionID != "" {
						result.SessionID = pRes.SessionID
					}
				} else {
					outputMu.Lock()
					result.Output = outputBuilder.String()
					outputMu.Unlock()
				}
				return result, nil
			}
		}
	}

	if err := scanner.Err(); err != nil && !errors.Is(err, io.EOF) {
		return result, fmt.Errorf("acp stream read: %w", err)
	}

	outputMu.Lock()
	result.Output = outputBuilder.String()
	outputMu.Unlock()

	if result.Output != "" {
		return result, nil
	}
	return result, errors.New("acp session ended without final result")
}

func appendUnique(slice []string, items ...string) []string {
	seen := make(map[string]bool, len(slice))
	for _, s := range slice {
		seen[s] = true
	}
	for _, item := range items {
		if !seen[item] {
			slice = append(slice, item)
			seen[item] = true
		}
	}
	return slice
}

func toInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	case json.Number:
		val, err := n.Int64()
		return val, err == nil
	}
	return 0, false
}
