package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/config"
)

func TestHTTPDriverRunDirectStreaming(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)

		chunks := []string{
			`data: {"choices":[{"delta":{"content":"Hello "}}]}`,
			`data: {"choices":[{"delta":{"content":"from "}}]}`,
			`data: {"choices":[{"delta":{"content":"Ollama/OpenAI"}}], "usage":{"prompt_tokens":12,"completion_tokens":5}}`,
			`data: [DONE]`,
		}
		for _, c := range chunks {
			fmt.Fprintf(w, "%s\n\n", c)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
		}
	}))
	defer server.Close()

	agent := config.AgentConfig{
		ID:      "local-ai",
		App:     "ollama",
		Command: server.URL,
		Env:     map[string]string{"OPENAI_API_KEY": "test-key"},
	}

	var progressDeltas []string
	req := Request{
		Agent:  agent,
		Prompt: "Say hello",
		OnProgress: func(p Progress) {
			progressDeltas = append(progressDeltas, p.Text)
		},
	}

	runner := Runner{}
	res, err := runner.Run(context.Background(), req)
	if err != nil {
		t.Fatalf("unexpected run error: %v", err)
	}

	expected := "Hello from Ollama/OpenAI"
	if res.Output != expected {
		t.Fatalf("expected output %q, got %q", expected, res.Output)
	}
	if strings.Join(progressDeltas, "") != expected {
		t.Fatalf("progress deltas mismatch: %v", progressDeltas)
	}
	if !res.UsageKnown || res.InputTokens != 12 || res.OutputTokens != 5 {
		t.Fatalf("usage not recorded properly: %+v", res)
	}
}

func TestHTTPDriverRunDirectNonStreaming(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":"Direct response"}}],"usage":{"prompt_tokens":8,"completion_tokens":4}}`)
	}))
	defer server.Close()

	agent := config.AgentConfig{
		ID:      "custom-http",
		App:     "http",
		Command: server.URL,
	}

	res, err := Runner{}.Run(context.Background(), Request{
		Agent:  agent,
		Prompt: "Test non-stream",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.Output != "Direct response" {
		t.Fatalf("expected 'Direct response', got %q", res.Output)
	}
	if res.InputTokens != 8 || res.OutputTokens != 4 {
		t.Fatalf("expected tokens 8 and 4, got %d and %d", res.InputTokens, res.OutputTokens)
	}
}

func TestHTTPDriverCheckAndModels(t *testing.T) {
	agent := config.AgentConfig{
		ID:   "cloud-gpt",
		App:  "openai",
		Env:  map[string]string{"OPENAI_API_KEY": "sk-dummy"},
	}

	// Check should succeed without needing a local CLI
	if err := Check(agent); err != nil {
		t.Fatalf("expected Check to pass for direct HTTP driver: %v", err)
	}

	// Models fallback when endpoint is offline
	models, ok, err := AvailableModels(agent)
	if !ok || err != nil {
		t.Fatalf("expected AvailableModels ok=true, got ok=%v, err=%v", ok, err)
	}
	if len(models) == 0 {
		t.Fatalf("expected default models fallback, got empty")
	}

	// Mock endpoint for models
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"data":[{"id":"custom-llama3"},{"id":"custom-deepseek"}]}`)
	}))
	defer server.Close()

	agent.Command = server.URL
	models, ok, err = AvailableModels(agent)
	if !ok || err != nil || len(models) != 2 || models[0].ID != "custom-llama3" {
		t.Fatalf("expected custom models from endpoint, got %+v", models)
	}
}

func TestHTTPDriverIdleTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":\"first\"}}]}\n\n")
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		// Stall longer than IdleTimeout
		time.Sleep(100 * time.Millisecond)
	}))
	defer server.Close()

	agent := config.AgentConfig{
		ID:      "stalling-agent",
		App:     "http",
		Command: server.URL,
	}

	_, err := Runner{}.Run(context.Background(), Request{
		Agent:       agent,
		Prompt:      "Hello",
		IdleTimeout: 20 * time.Millisecond,
	})
	if err == nil {
		t.Fatalf("expected timeout error, got nil")
	}
	if !strings.Contains(err.Error(), "idle") && !strings.Contains(err.Error(), "context canceled") {
		t.Fatalf("expected idle error, got: %v", err)
	}
}
