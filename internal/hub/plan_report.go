package hub

import (
	"fmt"
	"strings"
)

const (
	stepResultMax  = 2048 // bytes of a step output posted to the team channel
	stepSummaryMax = 500  // bytes of an intermediate step in the final report
)

// postStepResult makes a plan step's output visible to the team, since internal steps never reach the chat.
func (s *Server) postStepResult(step string, r TaskRecord) {
	if strings.TrimSpace(r.Output) == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.messageWithChannel("worker", r.To, fmt.Sprintf("step %s result:\n%s", step, clipTo(r.Output, stepResultMax)), "team")
	s.chatHistory[len(s.chatHistory)-1].Kind = "result"
	s.saveMainChatHistoryLocked()
}

// planReport joins the outputs of the final steps and a short summary of every step they built on.
func planReport(plan taskPlan, completed map[string]TaskRecord) string {
	hasDependent := map[string]bool{}
	for _, step := range plan.Steps {
		for _, dep := range step.DependsOn {
			hasDependent[dep] = true
		}
	}
	var final, middle []string
	for _, step := range plan.Steps {
		r := completed[step.ID]
		if !hasDependent[step.ID] {
			final = append(final, r.Output)
		} else if out := strings.TrimSpace(r.Output); out != "" {
			middle = append(middle, fmt.Sprintf("- %s (@%s): %s", step.ID, r.To, clipTo(out, stepSummaryMax)))
		}
	}
	report := strings.Join(final, "\n\n")
	if len(middle) > 0 {
		report = "Intermediate steps (summary):\n" + strings.Join(middle, "\n") + "\n\nFinal steps:\n" + report
	}
	return report
}
