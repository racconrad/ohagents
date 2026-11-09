package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"strings"

	"github.com/racconrad/ohagents/internal/hub"
)

const watchTailLimit = 8 << 10
const watchTaskLimit = 256

type observedTask struct {
	status, processState, tail       string
	activity                         string
	pid                              int
	bytes, inputTokens, outputTokens int64
	usageKnown                       bool
	outputHash, errorHash            [32]byte
}

type watchState struct {
	agentID, agentFingerprint string
	tasks                     map[string]observedTask
}

func (s *watchState) render(out io.Writer, snapshot statusSnapshot) error {
	if s.tasks == nil {
		s.tasks = map[string]observedTask{}
	}
	found := false
	for _, a := range snapshot.Agents {
		if a.ID != s.agentID {
			continue
		}
		found = true
		signature := fmt.Sprintf("%s | %s | %s", a.Status, a.Connection, a.Model)
		if a.Attached {
			signature = fmt.Sprintf("ATTACHED (own CLI open) | %s | %s", a.Connection, a.Model)
		}
		if signature != s.agentFingerprint {
			label := terminalText(s.agentID)
			if a.Name != "" {
				label = terminalText(a.Name) + " (" + label + ")"
			}
			if rs := richOf(out); rs != nil {
				rs.agentBar(terminalText(a.Name+" ("+s.agentID+")"), terminalText(signature))
			} else {
				fmt.Fprintf(out, "[%s] %s\n", label, terminalText(signature))
			}
			s.agentFingerprint = signature
		}
	}
	if !found {
		return fmt.Errorf("agent %q not found in hub configuration", s.agentID)
	}
	keep := map[string]bool{}
	for i := len(snapshot.Tasks) - 1; i >= 0 && len(keep) < watchTaskLimit; i-- {
		if task := snapshot.Tasks[i]; task.To == s.agentID {
			keep[task.ID] = true
		}
	}
	for id := range s.tasks {
		if !keep[id] {
			delete(s.tasks, id)
		}
	}
	for _, task := range snapshot.Tasks {
		if task.To != s.agentID || !keep[task.ID] {
			continue
		}
		previous, seen := s.tasks[task.ID]
		s.tasks[task.ID] = renderObservedTask(out, task, previous, seen)
	}
	return nil
}

func renderObservedTask(out io.Writer, task hub.TaskRecord, previous observedTask, seen bool) observedTask {
	if !seen || previous.status != task.Status {
		if rs := richOf(out); rs != nil {
			if seen {
				rs.note("↳", terminalText(task.ID)+" "+terminalText(task.Status))
			} else {
				rs.taskHeader(terminalText(task.ID), terminalText(task.Status), terminalText(task.Model), terminalText(task.Task))
			}
		} else {
			fmt.Fprintf(out, "\n[%s] %s | model: %s\n%s\n", terminalText(task.ID), terminalText(task.Status), terminalText(task.Model), terminalText(task.Task))
		}
	}
	if (!seen && (task.PID != 0 || task.ProcessState != "")) || (seen && (previous.pid != task.PID || previous.processState != task.ProcessState)) {
		fmt.Fprintf(out, "PID: %d | process: %s\n", task.PID, terminalText(task.ProcessState))
	}
	tail := task.LiveOutput
	if len(tail) > watchTailLimit {
		tail = tail[len(tail)-watchTailLimit:]
	}
	delta, gap := liveDelta(previous.tail, tail, previous.bytes, task.OutputBytes)
	if gap {
		fmt.Fprintln(out, "\n[updated output tail; earlier bytes are no longer available]")
	}
	if delta != "" {
		fmt.Fprint(out, terminalText(delta))
	}
	outputHash, errorHash := sha256.Sum256([]byte(task.Output)), sha256.Sum256([]byte(task.Error))
	if task.Output != "" && (!seen || outputHash != previous.outputHash) {
		if rs := richOf(out); rs != nil {
			rs.result(terminalText(task.Output))
		} else {
			fmt.Fprintf(out, "\nResult:\n%s\n", terminalText(task.Output))
		}
	}
	if task.Error != "" && (!seen || errorHash != previous.errorHash) {
		if rs := richOf(out); rs != nil {
			rs.failure(terminalText(task.Error))
		} else {
			fmt.Fprintf(out, "\nError: %s\n", terminalText(task.Error))
		}
	}
	if used := activityText(task); used != "" && (!seen || used != previous.activity) {
		if rs := richOf(out); rs != nil {
			rs.note("󰒓", terminalText(used))
		} else {
			fmt.Fprintf(out, "\nUsed: %s\n", terminalText(used))
		}
	}
	if task.UsageKnown && (!previous.usageKnown || task.InputTokens != previous.inputTokens || task.OutputTokens != previous.outputTokens) {
		if rs := richOf(out); rs != nil {
			rs.note("∑", fmt.Sprintf("tokens in %d · out %d", task.InputTokens, task.OutputTokens))
		} else {
			fmt.Fprintf(out, "\nReported tokens: input=%d output=%d\n", task.InputTokens, task.OutputTokens)
		}
	}
	return observedTask{status: task.Status, processState: task.ProcessState, pid: task.PID, tail: tail, bytes: task.OutputBytes, inputTokens: task.InputTokens, outputTokens: task.OutputTokens, activity: activityText(task), usageKnown: task.UsageKnown, outputHash: outputHash, errorHash: errorHash}
}

func liveDelta(previous, current string, previousBytes, currentBytes int64) (string, bool) {
	if current == "" {
		return "", false
	}
	if currentBytes > previousBytes {
		count := currentBytes - previousBytes
		if count > int64(len(current)) {
			return current, true
		}
		return current[len(current)-int(count):], false
	}
	if previous == current {
		return "", false
	}
	if strings.HasPrefix(current, previous) {
		return current[len(previous):], false
	}
	for overlap := min(len(previous), len(current)); overlap > 0; overlap-- {
		if previous[len(previous)-overlap:] == current[:overlap] {
			return current[overlap:], false
		}
	}
	return current, previous != ""
}

// activityText summarizes the skills and MCP servers a task called, and the mode it ran in.
func activityText(task hub.TaskRecord) string {
	var parts []string
	if len(task.Skills) > 0 {
		parts = append(parts, "skills "+strings.Join(task.Skills, ", "))
	}
	if len(task.MCP) > 0 {
		parts = append(parts, "mcp "+strings.Join(task.MCP, ", "))
	}
	if len(parts) > 0 && task.Mode != "" {
		parts = append(parts, task.Mode+" mode")
	}
	return strings.Join(parts, " | ")
}
