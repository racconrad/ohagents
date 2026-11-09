package provider

import (
	"bytes"
	"slices"
	"strings"
	"testing"
)

func TestDecodeCodexReportsMCPAndSkillReads(t *testing.T) {
	stream := `{"type":"thread.started"}
{"type":"item.completed","item":{"type":"command_execution","command":"sed -n 1,80p /home/u/.codex/skills/obsidian-manage/SKILL.md"}}
{"type":"item.completed","item":{"type":"mcp_tool_call","server":"engram","tool":"mem_save"}}
{"type":"item.completed","item":{"type":"mcp_tool_call","server":"engram","tool":"mem_search"}}
{"type":"item.completed","item":{"type":"agent_message","text":"done"}}
{"type":"turn.completed","usage":{"input_tokens":5,"output_tokens":2}}
`
	result, err := decodeCodex([]byte(stream))
	if err != nil || result.Output != "done" || !result.UsageKnown {
		t.Fatalf("result lost: %+v %v", result, err)
	}
	if !slices.Equal(result.Skills, []string{"obsidian-manage"}) || !slices.Equal(result.MCP, []string{"engram×2"}) {
		t.Fatalf("activity wrong: skills=%v mcp=%v", result.Skills, result.MCP)
	}
}

func TestCodexFilterDropsCommandOutputButKeepsDecodableEvents(t *testing.T) {
	drv, _ := GetDriver("codex")
	var kept bytes.Buffer
	w := &lineWriter{filter: drv.(StreamFilter), buffer: &kept}
	_, _ = w.Write([]byte(`{"type":"item.completed","item":{"type":"command_execution","command":"ls","aggregated_output":"HUGE OUTPUT"}}` + "\n" +
		`{"type":"item.completed","item":{"type":"reasoning","text":"thinking"}}` + "\n" +
		`{"type":"item.completed","item":{"type":"agent_message","text":"hi"}}` + "\n" +
		`{"type":"turn.completed","usage":{"input_tokens":1,"output_tokens":1}}` + "\n"))
	if strings.Contains(kept.String(), "HUGE") || strings.Contains(kept.String(), "thinking") {
		t.Fatalf("kept noise: %q", kept.String())
	}
	result, err := decodeCodex(kept.Bytes())
	if err != nil || result.Output != "hi" || !result.UsageKnown {
		t.Fatalf("filtered stream no longer decodes: %+v %v", result, err)
	}
}

func TestDecodeAgyStreamGivesAnswerUsageAndSkills(t *testing.T) {
	stream := `{"event":"init"}
{"event":"step_update","step_update":{"state":"ACTIVE","step_type":"tool","tool_name":"read_file","tool_info":{"parameters":{"Path":"/home/u/.agents/skills/caveman/SKILL.md"}}}}
{"event":"result","result":{"status":"SUCCESS","response":"done\n","usage":{"input_tokens":10,"output_tokens":3,"thinking_tokens":4,"cache_read_tokens":5}}}
`
	result, err := decodeAgy([]byte(stream))
	if err != nil || result.Output != "done\n" || !result.UsageKnown || result.InputTokens != 10 || result.OutputTokens != 7 {
		t.Fatalf("unexpected result: %+v %v", result, err)
	}
	if !slices.Equal(result.Skills, []string{"caveman"}) {
		t.Fatalf("skills wrong: %v", result.Skills)
	}
	if _, err := decodeAgy([]byte(`{"event":"init"}` + "\n")); err == nil {
		t.Fatal("stream without a result must fail")
	}
	if r, err := decodeAgy([]byte("plain old answer")); err != nil || r.Output != "plain old answer" || r.UsageKnown {
		t.Fatalf("plain text fallback broken: %+v %v", r, err)
	}
	if _, err := decodeAgy([]byte(`{"event":"result","result":{"status":"ERROR","response":"x"}}`)); err == nil {
		t.Fatal("non-success status accepted")
	}
}
