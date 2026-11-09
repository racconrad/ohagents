package provider

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

type agyUsage struct {
	Input     int64 `json:"input_tokens"`
	Output    int64 `json:"output_tokens"`
	Thinking  int64 `json:"thinking_tokens"`
	CacheRead int64 `json:"cache_read_tokens"`
}

type agyEvent struct {
	Event string          `json:"event"`
	Error json.RawMessage `json:"error"`
	Step  struct {
		State    string `json:"state"`
		Type     string `json:"step_type"`
		Tool     string `json:"tool_name"`
		Delta    string `json:"text_delta"`
		ToolInfo struct {
			Parameters struct {
				Path        string `json:"Path"`
				CommandLine string `json:"CommandLine"`
			} `json:"parameters"`
		} `json:"tool_info"`
	} `json:"step_update"`
	Result struct {
		ConversationID string   `json:"conversation_id"`
		Status         string   `json:"status"`
		Response       string   `json:"response"`
		Usage          agyUsage `json:"usage"`
	} `json:"result"`
}

// Filter keeps the final result and slim tool-start events, and prints one readable line per step.
func (agyDriver) Filter(line []byte) (keep []byte, progress string) {
	var event agyEvent
	if json.Unmarshal(line, &event) != nil {
		return line, string(line)
	}
	step := event.Step
	switch {
	case event.Event == "result":
		return line, ""
	case event.Event == "step_update" && step.Type == "tool" && step.State == "ACTIVE":
		detail := step.ToolInfo.Parameters.CommandLine
		if detail == "" {
			detail = step.ToolInfo.Parameters.Path
		}
		slim, _ := json.Marshal(map[string]any{"event": "step_update", "step_update": map[string]any{"state": "ACTIVE", "step_type": "tool", "tool_name": step.Tool, "tool_info": map[string]any{"parameters": map[string]string{"Path": step.ToolInfo.Parameters.Path}}}})
		return slim, strings.TrimSpace("tool " + step.Tool + " " + clipLine(detail, 140))
	case event.Event == "step_update" && step.Delta != "":
		return nil, clipLine(step.Delta, 160)
	case event.Event == "step_update":
		return []byte(`{"event":"step_update"}`), ""
	}
	return line, ""
}

// decodeAgy reads agy's stream-json log. Plain text (older agy) is returned as the answer.
func decodeAgy(data []byte) (Result, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return Result{}, errors.New("agy returned an empty response")
	}
	var result Result
	var seen activity
	final, streamed := false, false
	for _, line := range bytes.Split(data, []byte("\n")) {
		var event agyEvent
		if json.Unmarshal(line, &event) != nil || event.Event == "" {
			continue
		}
		streamed = true
		switch {
		case event.Event == "error":
			return result, fmt.Errorf("agy error: %s", event.Error)
		case event.Event == "result":
			final = true
			result.SessionID = event.Result.ConversationID
			result.Output = event.Result.Response
			u := event.Result.Usage
			if u.Input < 0 || u.Output < 0 || u.Thinking < 0 || u.CacheRead < 0 || u.Input > math.MaxInt64/4 || u.CacheRead > math.MaxInt64/4 || u.Output > math.MaxInt64/4 || u.Thinking > math.MaxInt64/4 {
				return result, errors.New("provider returned invalid token usage")
			}
			result.InputTokens, result.OutputTokens, result.UsageKnown = u.Input, u.Output+u.Thinking, true
			if event.Result.Status != "SUCCESS" {
				return result, fmt.Errorf("agy finished with status %q: %s", event.Result.Status, event.Result.Response)
			}
		case event.Event == "step_update" && event.Step.Type == "tool":
			seen.addSkill(skillFromCommand(event.Step.ToolInfo.Parameters.Path))
		}
	}
	if !streamed {
		return Result{Output: string(data)}, nil
	}
	if !final {
		return result, errors.New("agy response is missing the final result")
	}
	result.Skills, result.MCP = seen.lines()
	return result, nil
}
