package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Server exposes ohagents orchestration over the Model Context Protocol (JSON-RPC 2.0 stdio).
type Server struct {
	hubURL  string
	version string
	client  *http.Client
	writeMu sync.Mutex
	Models  Hook // backs list_models; nil reports the tool as unavailable
	Doctor  Hook // backs doctor; nil reports the tool as unavailable
}

// NewServer creates an MCP server backed by the local ohagents HTTP hub.
func NewServer(hubURL, version string) *Server {
	hubURL = strings.TrimRight(strings.TrimSpace(hubURL), "/")
	if hubURL == "" {
		hubURL = "http://127.0.0.1:9099"
	}
	if !strings.HasPrefix(hubURL, "http://") && !strings.HasPrefix(hubURL, "https://") {
		hubURL = "http://" + hubURL
	}
	if version == "" {
		version = "0.4.0"
	}
	return &Server{
		hubURL:  hubURL,
		version: version,
		client:  &http.Client{Timeout: 16 * time.Minute},
	}
}

// Serve processes newline-delimited JSON-RPC messages from in and writes responses to out.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 10*1024*1024)

	lines := make(chan []byte)
	scanErr := make(chan error, 1)
	go func() {
		defer close(lines)
		for scanner.Scan() {
			raw := append([]byte(nil), scanner.Bytes()...)
			select {
			case lines <- raw:
			case <-ctx.Done():
				return
			}
		}
		scanErr <- scanner.Err()
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case raw, ok := <-lines:
			if !ok {
				if err := <-scanErr; err != nil {
					return err
				}
				return nil
			}
			trimmed := strings.TrimSpace(string(raw))
			if trimmed == "" {
				continue
			}
			s.handleLine(ctx, []byte(trimmed), out)
		}
	}
}

func (s *Server) handleLine(ctx context.Context, raw []byte, out io.Writer) {
	var req rpcRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		s.writeResponse(out, rpcResponse{
			JSONRPC: jsonRPCVersion,
			Error:   &rpcError{Code: errCodeParse, Message: fmt.Sprintf("parse error: %v", err)},
		})
		return
	}
	// Notifications have no id and expect no reply.
	if len(req.ID) == 0 || string(req.ID) == "null" {
		return
	}

	resp := rpcResponse{JSONRPC: jsonRPCVersion, ID: req.ID}
	switch req.Method {
	case "initialize":
		var initParams struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &initParams)
		ver := protocolVersion
		if initParams.ProtocolVersion != "" {
			ver = initParams.ProtocolVersion
		}
		resp.Result = map[string]any{
			"protocolVersion": ver,
			"capabilities": map[string]any{
				"tools": map[string]any{},
			},
			"serverInfo": map[string]any{
				"name":    "ohagents",
				"version": s.version,
			},
			"instructions": "Use ohagents to orchestrate, organize, and manage multiple AI agents natively. Call list_agents first to see available agents, models, rules, and tools; run_task or run_parallel to delegate work (wait=false returns task IDs); wait_tasks, peek_task, and get_task to follow it; pass a result's session_id back to resume; manage_agent and manage_rules to configure agents, general rules, and tool rules.",
		}
	case "ping":
		resp.Result = map[string]any{}
	case "tools/list":
		resp.Result = map[string]any{"tools": toolDefinitions()}
	case "tools/call":
		var params callToolParams
		if err := json.Unmarshal(req.Params, &params); err != nil || strings.TrimSpace(params.Name) == "" {
			resp.Error = &rpcError{Code: errCodeInvalidParams, Message: "invalid tools/call params"}
		} else {
			resp.Result = s.callTool(ctx, params)
		}
	default:
		resp.Error = &rpcError{Code: errCodeMethodNotFound, Message: fmt.Sprintf("method not found: %s", req.Method)}
	}
	s.writeResponse(out, resp)
}

func (s *Server) writeResponse(out io.Writer, resp rpcResponse) {
	data, err := json.Marshal(resp)
	if err != nil {
		return
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_, _ = out.Write(append(data, '\n'))
}

// SelfCheck runs an in-process MCP initialize + tools/list handshake without network calls.
func SelfCheck(version string) (int, error) {
	s := NewServer("http://127.0.0.1:9099", version)
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}` + "\n")
	var out strings.Builder
	if err := s.Serve(context.Background(), in, &out); err != nil {
		return 0, err
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		return 0, fmt.Errorf("expected 2 MCP responses, got %d", len(lines))
	}
	var initResp rpcResponse
	if err := json.Unmarshal([]byte(lines[0]), &initResp); err != nil || initResp.Error != nil {
		return 0, fmt.Errorf("initialize failed: %v %+v", err, initResp.Error)
	}
	var listResp struct {
		Result struct {
			Tools []toolDefinition `json:"tools"`
		} `json:"result"`
		Error *rpcError `json:"error"`
	}
	if err := json.Unmarshal([]byte(lines[1]), &listResp); err != nil || listResp.Error != nil {
		return 0, fmt.Errorf("tools/list failed: %v %+v", err, listResp.Error)
	}
	if len(listResp.Result.Tools) == 0 {
		return 0, fmt.Errorf("MCP server exposed 0 tools")
	}
	return len(listResp.Result.Tools), nil
}
