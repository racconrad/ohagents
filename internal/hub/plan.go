package hub

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

type planStep struct {
	ID        string   `json:"id"`
	Task      string   `json:"task"`
	Agent     string   `json:"agent,omitempty"`
	Kind      string   `json:"kind,omitempty"`
	DependsOn []string `json:"depends_on"`
}

type taskPlan struct {
	ID              string                `json:"id,omitempty"`
	Hash            string                `json:"hash,omitempty"`
	Status          string                `json:"status,omitempty"` // proposed, approved, running, blocked, failed, done, canceled
	Steps           []planStep            `json:"steps"`
	Results         map[string]StepResult `json:"results,omitempty"`
	FailedStep      string                `json:"failed_step,omitempty"`
	BlockedReason   string                `json:"blocked_reason,omitempty"`
	CreatedAt       time.Time             `json:"created_at,omitempty"`
	Prompt          string                `json:"prompt,omitempty"`
	AdaptiveRetries map[string]int        `json:"adaptive_retries,omitempty"`
}

func parsePlan(output string, maxSteps int) (taskPlan, error) {
	text := strings.TrimSpace(output)
	if strings.HasPrefix(text, "```json\n") {
		text = strings.TrimSuffix(strings.TrimPrefix(text, "```json\n"), "```")
	} else if strings.HasPrefix(text, "```json") {
		text = strings.TrimSuffix(strings.TrimPrefix(text, "```json"), "```")
	} else if strings.HasPrefix(text, "```\n") {
		text = strings.TrimSuffix(strings.TrimPrefix(text, "```\n"), "```")
	} else if strings.HasPrefix(text, "```") {
		text = strings.TrimSuffix(strings.TrimPrefix(text, "```"), "```")
	}
	text = strings.TrimSpace(text)
	var plan taskPlan
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&plan); err != nil {
		return plan, fmt.Errorf("invalid orchestration JSON: %w", err)
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return plan, fmt.Errorf("plan must contain exactly one JSON object")
	}
	if len(plan.Steps) == 0 || len(plan.Steps) > maxSteps {
		return plan, fmt.Errorf("plan requires 1..%d steps", maxSteps)
	}
	ids := map[string]planStep{}
	for _, step := range plan.Steps {
		if strings.TrimSpace(step.ID) == "" || len(step.ID) > 64 || strings.TrimSpace(step.Task) == "" || len(step.Task) > 8192 || len(step.Kind) > 64 || len(step.Agent) > 64 {
			return plan, fmt.Errorf("invalid plan step")
		}
		if _, ok := ids[step.ID]; ok {
			return plan, fmt.Errorf("duplicate plan step %s", step.ID)
		}
		ids[step.ID] = step
	}
	visiting, visited := map[string]bool{}, map[string]bool{}
	var visit func(string) error
	visit = func(id string) error {
		if visited[id] {
			return nil
		}
		if visiting[id] {
			return fmt.Errorf("cyclic plan dependency")
		}
		step, ok := ids[id]
		if !ok {
			return fmt.Errorf("unknown dependency %s", id)
		}
		visiting[id] = true
		for _, dep := range step.DependsOn {
			if err := visit(dep); err != nil {
				return err
			}
		}
		visiting[id] = false
		visited[id] = true
		return nil
	}
	for id := range ids {
		if err := visit(id); err != nil {
			return plan, err
		}
	}
	return plan, nil
}
