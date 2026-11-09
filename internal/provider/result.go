package provider

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

type usage struct {
	Input       int64 `json:"input_tokens"`
	Output      int64 `json:"output_tokens"`
	CacheRead   int64 `json:"cache_read_input_tokens"`
	CacheCreate int64 `json:"cache_creation_input_tokens"`
}

func (u usage) apply(result *Result) error {
	if u.Input < 0 || u.Output < 0 || u.CacheRead < 0 || u.CacheCreate < 0 {
		return errors.New("provider returned negative token usage")
	}
	if u.Input > math.MaxInt64-u.CacheRead || u.Input+u.CacheRead > math.MaxInt64-u.CacheCreate {
		return errors.New("provider token usage overflow")
	}
	// Cache reads re-bill the same context every turn at a fraction of the price; counting them would exhaust the budget on one agentic run.
	input := u.Input + u.CacheCreate
	if input > math.MaxInt64-u.Output {
		return errors.New("provider token usage overflow")
	}
	result.InputTokens = input
	result.OutputTokens = u.Output
	result.UsageKnown = true
	return nil
}

func decodeResult(app string, data []byte) (Result, error) {
	switch strings.ToLower(app) {
	case "claude":
		return decodeClaude(data)
	case "codex":
		return decodeCodex(data)
	default:
		return Result{Output: string(data)}, nil
	}
}

// decodeClaude reads either the single JSON result or the stream-json event log.
func decodeClaude(data []byte) (Result, error) {
	final := bytes.TrimSpace(data)
	for _, line := range bytes.Split(final, []byte("\n")) {
		var head struct {
			Type string `json:"type"`
		}
		if json.Unmarshal(line, &head) == nil && head.Type == "result" {
			final = line
		}
	}
	result, err := decodeClaudeResult(final)
	result.Skills, result.MCP = claudeActivity(data)
	return result, err
}

func decodeClaudeResult(data []byte) (Result, error) {
	var message struct {
		Type       string `json:"type"`
		SessionID  string `json:"session_id"`
		Result     string `json:"result"`
		IsError    bool   `json:"is_error"`
		Usage      *usage `json:"usage"`
		ModelUsage map[string]struct {
			Input       int64 `json:"inputTokens"`
			Output      int64 `json:"outputTokens"`
			CacheRead   int64 `json:"cacheReadInputTokens"`
			CacheCreate int64 `json:"cacheCreationInputTokens"`
		} `json:"modelUsage"`
	}
	if err := json.Unmarshal(data, &message); err != nil {
		return Result{}, fmt.Errorf("invalid Claude JSON result: %w", err)
	}
	result := Result{Output: message.Result, SessionID: message.SessionID}
	if message.Type != "result" {
		return result, errors.New("Claude response is missing final result")
	}
	if len(message.ModelUsage) > 0 {
		var total usage
		for _, model := range message.ModelUsage {
			part := usage{Input: model.Input, Output: model.Output, CacheRead: model.CacheRead, CacheCreate: model.CacheCreate}
			if err := part.apply(&Result{}); err != nil {
				return result, err
			}
			if total.Input > math.MaxInt64-part.Input || total.Output > math.MaxInt64-part.Output || total.CacheRead > math.MaxInt64-part.CacheRead || total.CacheCreate > math.MaxInt64-part.CacheCreate {
				return result, errors.New("provider token usage overflow")
			}
			total.Input += part.Input
			total.Output += part.Output
			total.CacheRead += part.CacheRead
			total.CacheCreate += part.CacheCreate
		}
		if err := total.apply(&result); err != nil {
			return result, err
		}
	} else if message.Usage != nil {
		if err := message.Usage.apply(&result); err != nil {
			return result, err
		}
	}
	if message.IsError {
		return result, fmt.Errorf("Claude returned an error: %s", message.Result)
	}
	return result, nil
}

func decodeCodex(data []byte) (Result, error) {
	result := Result{}
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 4096), 4<<20)
	completed := false
	var failure error
	var messages []string
	var seen activity
	for scanner.Scan() {
		if len(bytes.TrimSpace(scanner.Bytes())) == 0 {
			continue
		}
		var event struct {
			Type     string `json:"type"`
			ThreadID string `json:"thread_id"`
			Usage    *usage `json:"usage"`
			Item     struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"item"`
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			return result, fmt.Errorf("invalid Codex JSON event: %w", err)
		}
		switch event.Type {
		case "thread.started":
			result.SessionID = event.ThreadID
		case "item.completed":
			if event.Item.Type == "agent_message" {
				messages = append(messages, event.Item.Text)
			}
			var use codexEvent
			if json.Unmarshal(scanner.Bytes(), &use) == nil {
				seen.addCodex(use)
			}
		case "turn.completed":
			completed = true
			if event.Usage != nil {
				if err := event.Usage.apply(&result); err != nil {
					return result, err
				}
			}
		case "turn.failed":
			failure = fmt.Errorf("Codex turn failed: %s", event.Error.Message)
		}
	}
	result.Output = strings.Join(messages, "\n")
	result.Skills, result.MCP = seen.lines()
	if err := scanner.Err(); err != nil {
		return result, err
	}
	if failure != nil {
		return result, failure
	}
	if !completed {
		return result, errors.New("Codex response is missing turn.completed")
	}
	return result, nil
}
