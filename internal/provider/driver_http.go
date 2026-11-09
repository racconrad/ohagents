package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/racconrad/ohagents/internal/config"
)

type httpDriver struct {
	defaultEndpoint string
}

func (d httpDriver) DefaultCommand() string {
	return d.defaultEndpoint
}

func (d httpDriver) SupportsPlan() bool {
	return true
}

func (d httpDriver) Decode(data []byte) (Result, error) {
	return Result{Output: string(data)}, nil
}

func (d httpDriver) resolveEndpoint(agent config.AgentConfig) string {
	if strings.HasPrefix(agent.Command, "http://") || strings.HasPrefix(agent.Command, "https://") {
		return strings.TrimRight(agent.Command, "/")
	}
	if ep, ok := agent.Env["OPENAI_BASE_URL"]; ok && ep != "" {
		return strings.TrimRight(ep, "/")
	}
	if ep, ok := agent.Env["OLLAMA_HOST"]; ok && ep != "" {
		ep = strings.TrimRight(ep, "/")
		if !strings.HasPrefix(ep, "http://") && !strings.HasPrefix(ep, "https://") {
			ep = "http://" + ep
		}
		if !strings.HasSuffix(ep, "/v1") {
			ep += "/v1"
		}
		return ep
	}
	if ep := os.Getenv("OPENAI_BASE_URL"); ep != "" {
		return strings.TrimRight(ep, "/")
	}
	if ep := os.Getenv("OLLAMA_HOST"); ep != "" {
		ep = strings.TrimRight(ep, "/")
		if !strings.HasPrefix(ep, "http://") && !strings.HasPrefix(ep, "https://") {
			ep = "http://" + ep
		}
		if !strings.HasSuffix(ep, "/v1") {
			ep += "/v1"
		}
		return ep
	}
	return strings.TrimRight(d.defaultEndpoint, "/")
}

func (d httpDriver) resolveAPIKey(agent config.AgentConfig) string {
	if key, ok := agent.Env["OPENAI_API_KEY"]; ok && key != "" {
		return key
	}
	if key, ok := agent.Env["API_KEY"]; ok && key != "" {
		return key
	}
	return os.Getenv("OPENAI_API_KEY")
}

func (d httpDriver) resolveModel(agent config.AgentConfig, requestedModel string) string {
	if requestedModel != "" && requestedModel != "default" {
		return requestedModel
	}
	if agent.Model != "" && agent.Model != "default" {
		return agent.Model
	}
	if agent.App == "ollama" {
		return "llama3"
	}
	return "gpt-4o-mini"
}

func (d httpDriver) Invocation(agent config.AgentConfig, prompt, model string, planOnly bool) (string, []string, error) {
	return d.resolveEndpoint(agent), nil, nil
}

type openAIChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIChatRequest struct {
	Model       string              `json:"model"`
	Messages    []openAIChatMessage `json:"messages"`
	Stream      bool                `json:"stream"`
	Temperature *float64            `json:"temperature,omitempty"`
}

type openAIStreamChunk struct {
	Choices []struct {
		Delta struct {
			Content string `json:"content"`
		} `json:"delta"`
		FinishReason *string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int64 `json:"prompt_tokens"`
		CompletionTokens int64 `json:"completion_tokens"`
	} `json:"usage"`
}

type openAIChatResponse struct {
	Choices []struct {
		Message openAIChatMessage `json:"message"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int64 `json:"prompt_tokens"`
		CompletionTokens int64 `json:"completion_tokens"`
	} `json:"usage"`
}

func (d httpDriver) RunDirect(ctx context.Context, req Request) (Result, error) {
	endpoint := d.resolveEndpoint(req.Agent)
	apiKey := d.resolveAPIKey(req.Agent)
	model := d.resolveModel(req.Agent, req.Model)

	var messages []openAIChatMessage
	var systemParts []string
	if req.Agent.Instructions != "" {
		systemParts = append(systemParts, req.Agent.Instructions)
	}
	if req.Agent.BasePrompt != "" {
		systemParts = append(systemParts, req.Agent.BasePrompt)
	} else if req.Agent.Prompt != "" {
		systemParts = append(systemParts, req.Agent.Prompt)
	}
	if req.PlanOnly {
		systemParts = append(systemParts, "You are in PLAN-ONLY mode. Provide a structured execution plan. Do not execute or claim to have executed any file edits or commands.")
	}
	if len(systemParts) > 0 {
		messages = append(messages, openAIChatMessage{
			Role:    "system",
			Content: strings.Join(systemParts, "\n\n"),
		})
	}
	messages = append(messages, openAIChatMessage{
		Role:    "user",
		Content: req.Prompt,
	})

	chatReq := openAIChatRequest{
		Model:    model,
		Messages: messages,
		Stream:   true,
	}

	bodyBytes, err := json.Marshal(chatReq)
	if err != nil {
		return Result{}, fmt.Errorf("marshal request: %w", err)
	}

	url := endpoint + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return Result{}, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	if apiKey != "" {
		httpReq.Header.Set("Authorization", "Bearer "+apiKey)
	}

	client := &http.Client{
		Timeout: 0, // Managed by context and idleClock
	}

	runCtx, stopRun := context.WithCancelCause(ctx)
	defer stopRun(nil)
	httpReq = httpReq.WithContext(runCtx)

	clock := &idleClock{}
	clock.touch()
	if req.IdleTimeout > 0 {
		go clock.watch(runCtx, req.IdleTimeout, stopRun)
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		if cause := context.Cause(runCtx); cause != nil && errors.Is(cause, ErrIdle) {
			return Result{}, ErrIdle
		}
		return Result{}, fmt.Errorf("http request %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		errBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return Result{}, fmt.Errorf("http %s status %d: %s", url, resp.StatusCode, string(errBody))
	}

	contentType := resp.Header.Get("Content-Type")
	// If the server answered with non-SSE JSON (e.g. streaming not supported), parse as JSON directly
	if !strings.Contains(contentType, "event-stream") {
		var fullResp openAIChatResponse
		if err := json.NewDecoder(resp.Body).Decode(&fullResp); err != nil {
			return Result{}, fmt.Errorf("decode non-stream response: %w", err)
		}
		var out string
		if len(fullResp.Choices) > 0 {
			out = fullResp.Choices[0].Message.Content
		}
		res := Result{
			Command: endpoint,
			Output:  out,
		}
		if fullResp.Usage != nil {
			res.InputTokens = fullResp.Usage.PromptTokens
			res.OutputTokens = fullResp.Usage.CompletionTokens
			res.UsageKnown = true
		}
		if req.OnProgress != nil && out != "" {
			req.OnProgress(Progress{At: time.Now(), State: "running", Stream: "stdout", Text: out})
		}
		return res, nil
	}

	// SSE streaming reader
	reader := bufio.NewReader(resp.Body)
	var fullOutput strings.Builder
	var inputTokens, outputTokens int64
	var usageKnown bool

	for {
		line, err := reader.ReadString('\n')
		if len(line) > 0 {
			clock.touch()
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			if cause := context.Cause(runCtx); cause != nil && errors.Is(cause, ErrIdle) {
				return Result{}, ErrIdle
			}
			if errors.Is(runCtx.Err(), context.Canceled) {
				break
			}
			return Result{}, fmt.Errorf("read stream: %w", err)
		}

		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			break
		}
		if payload == "" {
			continue
		}

		var chunk openAIStreamChunk
		if err := json.Unmarshal([]byte(payload), &chunk); err != nil {
			continue
		}

		if chunk.Usage != nil {
			inputTokens = chunk.Usage.PromptTokens
			outputTokens = chunk.Usage.CompletionTokens
			usageKnown = true
		}

		for _, choice := range chunk.Choices {
			delta := choice.Delta.Content
			if delta != "" {
				fullOutput.WriteString(delta)
				if req.OnProgress != nil {
					req.OnProgress(Progress{
						At:     time.Now(),
						State:  "running",
						Stream: "stdout",
						Text:   delta,
					})
				}
			}
		}
	}

	return Result{
		Command:      endpoint,
		Output:       fullOutput.String(),
		InputTokens:  inputTokens,
		OutputTokens: outputTokens,
		UsageKnown:   usageKnown,
	}, nil
}

func (d httpDriver) Models(agent config.AgentConfig) ([]ModelInfo, error) {
	endpoint := d.resolveEndpoint(agent)
	apiKey := d.resolveAPIKey(agent)

	client := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequest(http.MethodGet, endpoint+"/models", nil)
	if err != nil {
		return d.fallbackModels(agent), nil
	}
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		if resp != nil {
			_ = resp.Body.Close()
		}
		return d.fallbackModels(agent), nil
	}
	defer resp.Body.Close()

	var result struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil || len(result.Data) == 0 {
		return d.fallbackModels(agent), nil
	}

	var out []ModelInfo
	for _, m := range result.Data {
		if m.ID != "" {
			out = append(out, ModelInfo{ID: m.ID})
		}
	}
	return out, nil
}

func (d httpDriver) fallbackModels(agent config.AgentConfig) []ModelInfo {
	if agent.App == "ollama" {
		return []ModelInfo{
			{ID: "llama3"},
			{ID: "llama3.1"},
			{ID: "mistral"},
			{ID: "qwen2.5-coder"},
			{ID: "deepseek-r1"},
		}
	}
	return []ModelInfo{
		{ID: "gpt-4o"},
		{ID: "gpt-4o-mini"},
		{ID: "o1-mini"},
		{ID: "o3-mini"},
	}
}
