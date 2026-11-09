package hub

import "testing"

func TestParseQuestion(t *testing.T) {
	q, ok := parseQuestion("```json\n{\"question\":\"Which db?\",\"options\":[\"sqlite\",\"postgres\"]}\n```")
	if !ok || q.Question != "Which db?" || len(q.Options) != 2 {
		t.Fatalf("question not parsed: %+v %v", q, ok)
	}
	if _, ok := parseQuestion(`{"steps":[{"id":"a","task":"x","depends_on":[]}]}`); ok {
		t.Fatal("a plan must not parse as a question")
	}
	if _, ok := parseQuestion("no json here"); ok {
		t.Fatal("plain text is not a question")
	}
}

func TestQuestionAnswerMapsOptionNumber(t *testing.T) {
	p := pendingQuestion{prompt: "build x", q: question{Question: "Which db?", Options: []string{"sqlite", "postgres"}}}
	if got := p.resume("2"); got != "build x\nClarification: Q: Which db? A: postgres" {
		t.Fatalf("got %q", got)
	}
	if got := p.q.answer("redis please"); got != "redis please" {
		t.Fatalf("free text lost: %q", got)
	}
	if got := p.q.answer("9"); got != "9" {
		t.Fatalf("out of range number must stay literal: %q", got)
	}
}
