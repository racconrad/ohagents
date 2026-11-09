package obsidian

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"
)

type TaskItem struct {
	ID          string `json:"id"`
	LineNumber  int    `json:"line_number"`
	Title       string `json:"title"`
	Completed   bool   `json:"completed"`
	Surface     string `json:"surface,omitempty"`
	Verify      string `json:"verify,omitempty"`
	Constraints string `json:"constraints,omitempty"`
}

// FullPrompt formats a complete bounded prompt for a worker agent.
func (t TaskItem) FullPrompt() string {
	var parts []string
	parts = append(parts, fmt.Sprintf("Execute Task [%s]: %s", t.ID, t.Title))
	if t.Surface != "" {
		parts = append(parts, fmt.Sprintf("Allowed Edit Surface: %s", t.Surface))
	}
	if t.Constraints != "" {
		parts = append(parts, fmt.Sprintf("Constraints: %s", t.Constraints))
	}
	if t.Verify != "" {
		parts = append(parts, fmt.Sprintf("Verification Command: %s", t.Verify))
	}
	parts = append(parts, "Follow Conventional Commits. Do not touch unlisted files.")
	return strings.Join(parts, " | ")
}

var taskRegex = regexp.MustCompile(`^\s*-\s*\[([ xX])\]\s*(.*)$`)
var idRegex = regexp.MustCompile(`\[([A-Za-z0-9_-]+)\]`)
var subFieldRegex = regexp.MustCompile(`^\s*-\s*\*\*(Surface|Verify|Constraints|Superficie|Verificación|Restricciones):\*\*\s*(.*)$`)

// ParseTasks reads markdown task checkboxes (- [ ] and - [x]) and associated metadata bullets.
func ParseTasks(filePath string) ([]TaskItem, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("open tasks file: %w", err)
	}
	defer file.Close()

	var tasks []TaskItem
	scanner := bufio.NewScanner(file)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()

		matches := taskRegex.FindStringSubmatch(line)
		if len(matches) == 3 {
			isDone := matches[1] == "x" || matches[1] == "X"
			content := strings.TrimSpace(matches[2])

			taskID := fmt.Sprintf("TASK-%02d", len(tasks)+1)
			idMatch := idRegex.FindStringSubmatch(content)
			if len(idMatch) == 2 {
				taskID = idMatch[1]
			}

			tasks = append(tasks, TaskItem{
				ID:         taskID,
				LineNumber: lineNum,
				Title:      content,
				Completed:  isDone,
			})
			continue
		}

		// Check for sub-field metadata under the current task
		if len(tasks) > 0 {
			subMatches := subFieldRegex.FindStringSubmatch(line)
			if len(subMatches) == 3 {
				key := strings.ToLower(subMatches[1])
				val := strings.TrimSpace(subMatches[2])
				idx := len(tasks) - 1

				switch key {
				case "surface", "superficie":
					tasks[idx].Surface = val
				case "verify", "verificación":
					tasks[idx].Verify = val
				case "constraints", "restricciones":
					tasks[idx].Constraints = val
				}
			}
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan tasks: %w", err)
	}

	return tasks, nil
}

// MarkTaskDone updates the checkbox in the file from [ ] to [x].
func MarkTaskDone(filePath string, taskID string) error {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("read tasks file: %w", err)
	}

	lines := strings.Split(string(data), "\n")
	found := false

	for i, line := range lines {
		matches := taskRegex.FindStringSubmatch(line)
		if len(matches) == 3 {
			content := matches[2]
			idMatch := idRegex.FindStringSubmatch(content)
			isThisTask := false
			if len(idMatch) == 2 && idMatch[1] == taskID {
				isThisTask = true
			} else if taskID == fmt.Sprintf("TASK-%02d", i+1) {
				isThisTask = true
			}

			if isThisTask {
				lines[i] = strings.Replace(line, "[ ]", "[x]", 1)
				found = true
				break
			}
		}
	}

	if !found {
		return fmt.Errorf("task id %q not found in %s", taskID, filePath)
	}

	return os.WriteFile(filePath, []byte(strings.Join(lines, "\n")), 0600)
}
