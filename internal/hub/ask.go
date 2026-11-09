package hub

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// maxClarifications bounds how many times the planner may stop to ask before it must plan.
const maxClarifications = 3

const askHint = "\n6. QUESTIONS: if the request is ambiguous in a way that changes the plan, return only {\"question\":\"...\",\"options\":[\"...\"]} (options optional, at most 4) instead of a plan. Ask one question at a time."

func planAskHint(prompt string) string {
	if strings.Count(prompt, "\nClarification:") >= maxClarifications {
		return ""
	}
	return askHint
}

type question struct {
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
}

// pendingQuestion is the planner's question waiting for the user, with what is needed to resume planning.
type pendingQuestion struct {
	prompt  string
	execute bool
	q       question
}

// parseQuestion reports whether the planner answered with a question instead of a plan.
func parseQuestion(output string) (question, bool) {
	start, end := strings.Index(output, "{"), strings.LastIndex(output, "}")
	if start < 0 || end <= start {
		return question{}, false
	}
	var raw struct {
		question
		Steps json.RawMessage `json:"steps"`
	}
	if json.Unmarshal([]byte(output[start:end+1]), &raw) != nil || raw.Steps != nil || strings.TrimSpace(raw.Question) == "" {
		return question{}, false
	}
	q := raw.question
	if len(q.Options) > 4 {
		q.Options = q.Options[:4]
	}
	return q, true
}

func (q question) text() string {
	var b strings.Builder
	b.WriteString("󰋖 " + q.Question)
	for i, o := range q.Options {
		fmt.Fprintf(&b, "\n  %d. %s", i+1, o)
	}
	b.WriteString("\n\nAnswer in the chat")
	if len(q.Options) > 0 {
		b.WriteString(" with an option number or your own words")
	}
	return b.String() + "."
}

// answer maps an option number to its text and falls back to the user's own words.
func (q question) answer(reply string) string {
	reply = strings.TrimSpace(reply)
	if n, err := strconv.Atoi(reply); err == nil && n >= 1 && n <= len(q.Options) {
		return q.Options[n-1]
	}
	return reply
}

// resume is the original request plus the question and its answer.
func (p pendingQuestion) resume(reply string) string {
	return fmt.Sprintf("%s\nClarification: Q: %s A: %s", p.prompt, p.q.Question, p.q.answer(reply))
}
