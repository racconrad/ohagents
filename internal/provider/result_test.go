package provider

import (
	"slices"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
)

func TestInvocationKeepsPromptAndModelAsArguments(t *testing.T) {
	for _, app := range []string{"claude", "codex", "agy", "antigravity"} {
		t.Run(app, func(t *testing.T) {
			prompt := "--dangerously-skip-permissions; $(false)"
			model := "model; false"
			_, args, err := invocation(config.AgentConfig{App: app}, prompt, model)
			if err != nil {
				t.Fatal(err)
			}
			foundPrompt, foundModel := false, false
			for _, arg := range args {
				foundPrompt = foundPrompt || arg == prompt || arg == "--print="+prompt
				foundModel = foundModel || arg == model
			}
			if !foundPrompt || !foundModel {
				t.Fatalf("arguments lost: %q", args)
			}
			for _, arg := range args {
				if (arg == "--dangerously-skip-permissions" && app != "agy" && app != "antigravity") || arg == "--dangerously-bypass-approvals-and-sandbox" {
					t.Fatalf("unsafe bypass flag: %q", args)
				}
			}
		})
	}
}

func TestDecodeClaudePrefersWholeTreeUsage(t *testing.T) {
	result, err := decodeClaude([]byte(`{"type":"result","result":"ok","usage":{"input_tokens":1,"output_tokens":1},"modelUsage":{"sonnet":{"inputTokens":10,"outputTokens":4,"cacheReadInputTokens":5},"haiku":{"inputTokens":6,"outputTokens":3,"cacheCreationInputTokens":2}}}`))
	if err != nil || result.InputTokens != 18 || result.OutputTokens != 7 || !result.UsageKnown {
		t.Fatalf("result=%+v err=%v", result, err)
	}
}

func TestDecodeRejectsInvalidProtocol(t *testing.T) {
	for _, tc := range []struct{ app, data string }{
		{"claude", `not JSON`},
		{"claude", `{"type":"result","usage":{"input_tokens":-1}}`},
		{"claude", `{"type":"system"}`},
		{"codex", `{"type":"turn.completed","usage":{"output_tokens":-2}}`},
		{"codex", `not JSON`},
	} {
		t.Run(tc.app+tc.data, func(t *testing.T) {
			if _, err := decodeResult(tc.app, []byte(tc.data)); err == nil {
				t.Fatal("invalid response accepted")
			}
		})
	}
}

func TestRejectsLegacyShellTemplate(t *testing.T) {
	_, _, err := invocation(config.AgentConfig{App: "claude", CommandTemplate: "{{.Cmd}} {{.Prompt}}"}, "task", "sonnet")
	if err == nil || !strings.Contains(err.Error(), "command_template") {
		t.Fatalf("err=%v", err)
	}
}

func TestDecodeRejectsOverflowedTokenUsage(t *testing.T) {
	_, err := decodeClaude([]byte(`{"type":"result","usage":{"input_tokens":9223372036854775807,"cache_read_input_tokens":1}}`))
	if err == nil {
		t.Fatal("overflowed token usage accepted")
	}
}

func TestDecodeRejectsTotalTokenOverflow(t *testing.T) {
	for _, tc := range []struct{ app, data string }{
		{"claude", `{"type":"result","usage":{"input_tokens":9223372036854775807,"output_tokens":1}}`},
		{"codex", `{"type":"turn.completed","usage":{"input_tokens":9223372036854775807,"output_tokens":1}}`},
	} {
		t.Run(tc.app, func(t *testing.T) {
			if _, err := decodeResult(tc.app, []byte(tc.data)); err == nil {
				t.Fatal("input plus output token overflow accepted")
			}
		})
	}
}

func TestAntigravityPrintPromptCannotBecomeFlag(t *testing.T) {
	prompt := "--dangerously-skip-permissions"
	_, args, err := invocation(config.AgentConfig{App: "agy"}, prompt, "model")
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range args {
		if arg == "--print="+prompt {
			return
		}
	}
	t.Fatalf("print prompt must be a single flag value: %q", args)
}

func TestDecodeClaudeStreamReportsSkillAndMCPUse(t *testing.T) {
	stream := `{"type":"system","subtype":"init"}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Skill","input":{"skill":"obsidian-manage"}},{"type":"tool_use","name":"mcp__engram__mem_save","input":{}}]}}
{"type":"assistant","message":{"content":[{"type":"tool_use","name":"mcp__engram__mem_search","input":{}},{"type":"tool_use","name":"Read","input":{}}]}}
{"type":"result","result":"ok","usage":{"input_tokens":3,"output_tokens":2}}
`
	result, err := decodeClaude([]byte(stream))
	if err != nil || result.Output != "ok" || !result.UsageKnown {
		t.Fatalf("result lost: %+v %v", result, err)
	}
	if !slices.Equal(result.Skills, []string{"obsidian-manage"}) || !slices.Equal(result.MCP, []string{"engram×2"}) {
		t.Fatalf("activity wrong: skills=%v mcp=%v", result.Skills, result.MCP)
	}
}

func TestAgyInvocationApprovesHeadlessPermissions(t *testing.T) {
	for _, planOnly := range []bool{false, true} {
		t.Run(map[bool]string{false: "worker", true: "planner"}[planOnly], func(t *testing.T) {
			_, args, err := (agyDriver{}).Invocation(config.AgentConfig{}, "task", "default", planOnly)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(args, "--dangerously-skip-permissions") {
				t.Fatalf("missing headless permissions: %q", args)
			}
			if slices.Contains(args, "--sandbox") {
				t.Fatalf("unexpected sandbox flag: %q", args)
			}
		})
	}
}
