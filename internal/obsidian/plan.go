package obsidian

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

var planFileMu sync.Mutex

// PlanStepDoc represents a single step within a multi-agent plan for Obsidian.
type PlanStepDoc struct {
	ID        string   `json:"id"`
	Agent     string   `json:"agent"`
	Task      string   `json:"task"`
	DependsOn []string `json:"depends_on,omitempty"`
	Status    string   `json:"status"` // "pending", "running", "done", "failed"
}

// PlanDoc represents the multi-agent plan data to persist in Obsidian.
type PlanDoc struct {
	ID        string        `json:"id"`
	Prompt    string        `json:"prompt"`
	Status    string        `json:"status"` // "proposed", "approved", "running", "completed", "failed"
	CreatedAt time.Time     `json:"created_at"`
	Steps     []PlanStepDoc `json:"steps"`
}

// FormatPlanMarkdown formats a plan into structured Obsidian Markdown with tracking tags.
func FormatPlanMarkdown(plan PlanDoc) string {
	var b strings.Builder
	timeStr := plan.CreatedAt.Format("2006-01-02 15:04")
	if plan.CreatedAt.IsZero() {
		timeStr = time.Now().Format("2006-01-02 15:04")
	}

	startTag := fmt.Sprintf("<!-- kagents-plan:start id=%q status=%q -->", plan.ID, plan.Status)
	endTag := fmt.Sprintf("<!-- kagents-plan:end id=%q -->", plan.ID)

	b.WriteString(startTag + "\n")
	b.WriteString(fmt.Sprintf("### Plan [%s]: %s\n", plan.ID, plan.Prompt))
	b.WriteString(fmt.Sprintf("- **Estado:** %s | **Creado:** %s\n", plan.Status, timeStr))

	for _, step := range plan.Steps {
		check := " "
		if step.Status == "done" || step.Status == "completed" || plan.Status == "completed" || plan.Status == "done" {
			check = "x"
		}
		agent := step.Agent
		if agent == "" {
			agent = "worker"
		}
		b.WriteString(fmt.Sprintf("- [%s] [%s] [@%s] %s\n", check, step.ID, agent, step.Task))
		b.WriteString(fmt.Sprintf("  - **Agente:** @%s\n", agent))
		if len(step.DependsOn) > 0 {
			b.WriteString(fmt.Sprintf("  - **Dependencias:** %s\n", strings.Join(step.DependsOn, ", ")))
		} else {
			b.WriteString("  - **Dependencias:** ninguna\n")
		}
		if step.Status != "" && step.Status != "pending" {
			b.WriteString(fmt.Sprintf("  - **Estado paso:** %s\n", step.Status))
		}
	}
	b.WriteString(endTag + "\n")
	return b.String()
}

// SyncPlanToTasks writes, updates, or moves a plan block inside Tasks.md.
func SyncPlanToTasks(filePath string, plan PlanDoc) error {
	planFileMu.Lock()
	defer planFileMu.Unlock()

	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read tasks file: %w", err)
	}

	content := string(data)
	startMarker := fmt.Sprintf("<!-- kagents-plan:start id=%q", plan.ID)
	endMarker := fmt.Sprintf("<!-- kagents-plan:end id=%q -->", plan.ID)

	formattedBlock := FormatPlanMarkdown(plan)

	startIdx := strings.Index(content, startMarker)
	if startIdx != -1 {
		endIdx := strings.Index(content, endMarker)
		if endIdx != -1 {
			endIdx += len(endMarker)
			// Eat trailing newline if present
			if endIdx < len(content) && content[endIdx] == '\n' {
				endIdx++
			}

			if plan.Status == "completed" || plan.Status == "done" {
				// Remove from old location and move to ## Completadas
				before := content[:startIdx]
				after := content[endIdx:]
				cleaned := strings.TrimRight(before, "\n") + "\n\n" + strings.TrimLeft(after, "\n")

				compIdx := strings.Index(cleaned, "## Completadas")
				if compIdx != -1 {
					insertPos := compIdx + len("## Completadas")
					if insertPos < len(cleaned) && cleaned[insertPos] == '\n' {
						insertPos++
					}
					newContent := cleaned[:insertPos] + "\n" + formattedBlock + "\n" + cleaned[insertPos:]
					return os.WriteFile(filePath, []byte(strings.TrimRight(newContent, "\n")+"\n"), 0600)
				}
				// If no ## Completadas, append
				cleaned = strings.TrimRight(cleaned, "\n") + "\n\n## Completadas\n\n" + formattedBlock
				return os.WriteFile(filePath, []byte(strings.TrimRight(cleaned, "\n")+"\n"), 0600)
			}

			// In-place replacement
			newContent := content[:startIdx] + formattedBlock + content[endIdx:]
			return os.WriteFile(filePath, []byte(newContent), 0600)
		}
	}

	// Not found: insert fresh block
	targetSection := "## En progreso"
	if plan.Status == "proposed" && strings.Contains(content, "## Siguiente acción") {
		targetSection = "## Siguiente acción"
	} else if (plan.Status == "completed" || plan.Status == "done") && strings.Contains(content, "## Completadas") {
		targetSection = "## Completadas"
	}

	secIdx := strings.Index(content, targetSection)
	if secIdx != -1 {
		insertPos := secIdx + len(targetSection)
		if insertPos < len(content) && content[insertPos] == '\n' {
			insertPos++
		}
		newContent := content[:insertPos] + "\n" + formattedBlock + "\n" + content[insertPos:]
		return os.WriteFile(filePath, []byte(strings.TrimRight(newContent, "\n")+"\n"), 0600)
	}

	// Fallback: append to end
	newContent := strings.TrimRight(content, "\n") + "\n\n" + targetSection + "\n\n" + formattedBlock
	return os.WriteFile(filePath, []byte(strings.TrimRight(newContent, "\n")+"\n"), 0600)
}

// UpdatePlanStepStatus updates the status and checkbox of an individual step in Tasks.md.
func UpdatePlanStepStatus(filePath, planID, stepID, status string) error {
	planFileMu.Lock()
	defer planFileMu.Unlock()

	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read tasks file: %w", err)
	}

	content := string(data)
	startMarker := fmt.Sprintf("<!-- kagents-plan:start id=%q", planID)
	endMarker := fmt.Sprintf("<!-- kagents-plan:end id=%q -->", planID)

	startIdx := strings.Index(content, startMarker)
	if startIdx == -1 {
		return nil // plan not in tasks file
	}
	endIdx := strings.Index(content, endMarker)
	if endIdx == -1 {
		return nil
	}

	planBlock := content[startIdx:endIdx]
	stepPattern := fmt.Sprintf("[%s]", stepID)

	lines := strings.Split(planBlock, "\n")
	for i, line := range lines {
		if strings.Contains(line, stepPattern) && strings.Contains(line, "- [") {
			if status == "done" || status == "completed" {
				lines[i] = strings.Replace(line, "- [ ]", "- [x]", 1)
			} else if status == "failed" {
				lines[i] = strings.Replace(line, "- [ ]", "- [!]", 1)
			}
			break
		}
	}

	newPlanBlock := strings.Join(lines, "\n")
	newContent := content[:startIdx] + newPlanBlock + content[endIdx:]
	return os.WriteFile(filePath, []byte(newContent), 0600)
}
