package provider

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/config"
)

func TestACPDriverMetadata(t *testing.T) {
	d, err := GetDriver("acp")
	if err != nil {
		t.Fatalf("GetDriver(acp): %v", err)
	}
	if !d.SupportsPlan() {
		t.Fatalf("expected SupportsPlan to be true")
	}
	cmd, args, err := d.Invocation(config.AgentConfig{App: "acp"}, "hello", "default", false)
	if err != nil {
		t.Fatalf("Invocation error: %v", err)
	}
	if cmd != "opencode" {
		t.Errorf("expected opencode, got %q", cmd)
	}
	if len(args) != 1 || args[0] != "acp" {
		t.Errorf("expected [acp], got %v", args)
	}

	dOpenCode, err := GetDriver("opencode")
	if err != nil {
		t.Fatalf("GetDriver(opencode): %v", err)
	}
	if dOpenCode.DefaultCommand() != "opencode" {
		t.Errorf("expected opencode, got %q", dOpenCode.DefaultCommand())
	}
}

func TestACPDriverDecode(t *testing.T) {
	d := acpDriver{}
	// Raw text
	res, err := d.Decode([]byte("Hello world"))
	if err != nil || res.Output != "Hello world" {
		t.Fatalf("unexpected decode result: %v, %v", res, err)
	}

	// JSON-RPC success
	rpcData := []byte(`{"jsonrpc":"2.0","id":1,"result":{"output":"Refactored code","inputTokens":120,"outputTokens":45,"sessionId":"s-1"}}`)
	res, err = d.Decode(rpcData)
	if err != nil {
		t.Fatalf("decode JSON-RPC error: %v", err)
	}
	if res.Output != "Refactored code" || res.InputTokens != 120 || res.OutputTokens != 45 || res.SessionID != "s-1" {
		t.Fatalf("mismatched decoded values: %+v", res)
	}

	// JSON-RPC error
	rpcErr := []byte(`{"jsonrpc":"2.0","id":1,"error":{"code":-32600,"message":"Invalid request"}}`)
	_, err = d.Decode(rpcErr)
	if err == nil || !strings.Contains(err.Error(), "Invalid request") {
		t.Fatalf("expected error containing 'Invalid request', got %v", err)
	}
}

func TestRunACPStreamLifecycle(t *testing.T) {
	clientRead, serverWrite := io.Pipe()
	serverRead, clientWrite := io.Pipe()

	var streamedChunks []string
	var chunkMu sync.Mutex

	req := Request{
		Prompt: "Implement feature X",
		Model:  "claude-3-5-sonnet",
		OnProgress: func(p Progress) {
			chunkMu.Lock()
			streamedChunks = append(streamedChunks, p.Text)
			chunkMu.Unlock()
		},
	}

	// Mock ACP Server goroutine
	serverDone := make(chan error, 1)
	go func() {
		defer serverWrite.Close()
		scanner := bufio.NewScanner(serverRead)

		for scanner.Scan() {
			var msg jsonrpcMessage
			if err := json.Unmarshal(scanner.Bytes(), &msg); err != nil {
				continue
			}

			switch msg.Method {
			case "initialize":
				resp := map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"protocolVersion": "2024-11-05",
						"serverInfo":      map[string]string{"name": "mock-acp-agent", "version": "1.0"},
					},
				}
				data, _ := json.Marshal(resp)
				_, _ = serverWrite.Write(append(data, '\n'))

			case "session/new":
				resp := map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"sessionId": "sess-xyz-99",
					},
				}
				data, _ := json.Marshal(resp)
				_, _ = serverWrite.Write(append(data, '\n'))

			case "session/prompt":
				// Stream chunk 1
				c1 := map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/chunk",
					"params": map[string]any{
						"sessionId": "sess-xyz-99",
						"delta":     "Step 1: Analyzed codebase.\n",
					},
				}
				d1, _ := json.Marshal(c1)
				_, _ = serverWrite.Write(append(d1, '\n'))

				// Stream usage
				u := map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/usage",
					"params": map[string]any{
						"sessionId":    "sess-xyz-99",
						"inputTokens":  250,
						"outputTokens": 80,
					},
				}
				du, _ := json.Marshal(u)
				_, _ = serverWrite.Write(append(du, '\n'))

				// Stream chunk 2
				c2 := map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/chunk",
					"params": map[string]any{
						"sessionId": "sess-xyz-99",
						"delta":     "Step 2: Completed implementation.",
					},
				}
				d2, _ := json.Marshal(c2)
				_, _ = serverWrite.Write(append(d2, '\n'))

				// Stream tool call
				t1 := map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/tool",
					"params": map[string]any{
						"sessionId": "sess-xyz-99",
						"name":      "go-testing",
						"type":      "skill",
					},
				}
				dt, _ := json.Marshal(t1)
				_, _ = serverWrite.Write(append(dt, '\n'))

				// Final prompt response
				resp := map[string]any{
					"jsonrpc": "2.0",
					"id":      msg.ID,
					"result": map[string]any{
						"sessionId":    "sess-xyz-99",
						"output":       "Step 1: Analyzed codebase.\nStep 2: Completed implementation.",
						"inputTokens":  250,
						"outputTokens": 80,
						"skills":       []string{"go-testing"},
					},
				}
				data, _ := json.Marshal(resp)
				_, _ = serverWrite.Write(append(data, '\n'))
				serverDone <- nil
				return
			}
		}
		serverDone <- scanner.Err()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	result, err := RunACPStream(ctx, clientRead, clientWrite, req)
	if err != nil {
		t.Fatalf("RunACPStream error: %v", err)
	}

	select {
	case err := <-serverDone:
		if err != nil {
			t.Fatalf("server error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for server")
	}

	if result.SessionID != "sess-xyz-99" {
		t.Errorf("expected session sess-xyz-99, got %q", result.SessionID)
	}
	if result.InputTokens != 250 || result.OutputTokens != 80 || !result.UsageKnown {
		t.Errorf("unexpected token usage: %+v", result)
	}
	if !strings.Contains(result.Output, "Completed implementation") {
		t.Errorf("unexpected result output: %q", result.Output)
	}
	if len(result.Skills) != 1 || result.Skills[0] != "go-testing" {
		t.Errorf("expected skill [go-testing], got %v", result.Skills)
	}

	chunkMu.Lock()
	defer chunkMu.Unlock()
	if len(streamedChunks) != 2 {
		t.Errorf("expected 2 streamed chunks, got %d (%v)", len(streamedChunks), streamedChunks)
	}
}
