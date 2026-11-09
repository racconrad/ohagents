package router

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/racconrad/ohagents/internal/config"
)

func TestClassifyComplexity(t *testing.T) {
	tests := []struct {
		task     string
		expected Complexity
	}{
		{"Fix typo in README", ComplexityLow},
		{"Format code and clean imports", ComplexityLow},
		{"Refactor architecture of database layer", ComplexityHigh},
		{"Security audit and fix concurrency deadlock", ComplexityHigh},
		{"Add user validation handler", ComplexityMedium},
	}

	for _, tt := range tests {
		got := ClassifyComplexity(tt.task)
		if got != tt.expected {
			t.Errorf("ClassifyComplexity(%q) = %v; want %v", tt.task, got, tt.expected)
		}
	}
}

func TestSelectModel(t *testing.T) {
	cfg := config.DefaultConfig()
	agent := &cfg.Agents[0]

	modelLow := SelectModel(agent, &cfg.ModelRouting, ComplexityLow)
	if modelLow != cfg.ModelRouting.Low {
		t.Errorf("expected low model %s, got %s", cfg.ModelRouting.Low, modelLow)
	}

	modelHigh := SelectModel(agent, &cfg.ModelRouting, ComplexityHigh)
	if modelHigh != cfg.ModelRouting.High {
		t.Errorf("expected high model %s, got %s", cfg.ModelRouting.High, modelHigh)
	}
}

func TestFormatCommand(t *testing.T) {
	agent := &config.AgentConfig{
		App:     "claude",
		Command: "claude",
	}

	cmd := FormatCommand(agent, "run tests", "claude-3-5-sonnet")
	if !strings.Contains(cmd, `'claude' '-p' 'run tests' '--model' 'claude-3-5-sonnet'`) {
		t.Errorf("unexpected command: %s", cmd)
	}

	customAgent := &config.AgentConfig{
		Command:         "mytool",
		CommandTemplate: "{{.Cmd}} --do {{.Prompt}} -m {{.Model}}",
	}
	customCmd := FormatCommand(customAgent, "hello world", "fast")
	if customCmd != `'mytool' --do 'hello world' -m 'fast'` {
		t.Errorf("custom template failed: got %s", customCmd)
	}
}

func TestSelectModelDoesNotCrossProvider(t *testing.T) {
	cfg := config.DefaultConfig()
	agent := &cfg.Agents[1]
	if got := SelectModel(agent, &cfg.ModelRouting, ComplexityHigh); got != agent.Model {
		t.Fatalf("model %q does not belong to agent %q, want %q", got, agent.ID, agent.Model)
	}
}

func TestFormatCommandTreatsPromptAsLiteral(t *testing.T) {
	agent := &config.AgentConfig{Command: "printf", CommandTemplate: "{{.Cmd}} '%s' {{.Prompt}}"}
	prompt := "$(printf injected); echo danger"
	command := FormatCommand(agent, prompt, "default")
	output, err := exec.Command("sh", "-c", command).Output()
	if err != nil {
		t.Fatal(err)
	}
	if string(output) != prompt {
		t.Fatalf("shell interpreted prompt: got %q, want %q", output, prompt)
	}
}

func TestClassifySpanishInstructions(t *testing.T) {
	for _, tt := range []struct {
		task string
		want Complexity
	}{
		{"Corrige una errata", ComplexityLow},
		{"Diseña la arquitectura", ComplexityHigh},
		{"Auditoría de seguridad", ComplexityHigh},
		{"Implementa una funcionalidad", ComplexityMedium},
	} {
		t.Run(tt.task, func(t *testing.T) {
			if got := ClassifyComplexity(tt.task); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}
