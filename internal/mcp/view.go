package mcp

import (
	"fmt"
	"unicode/utf8"

	"github.com/racconrad/ohagents/internal/hub"
)

const defaultMaxOutputChars = 8000

// outputOpts selects how much of a task record a tool returns.
type outputOpts struct {
	Verbose        bool `json:"verbose,omitempty"`
	MaxOutputChars int  `json:"max_output_chars,omitempty"`
}

var outputProperties = map[string]any{
	"verbose":          map[string]any{"type": "boolean", "description": "Return the full task record instead of the compact summary (default: false)."},
	"max_output_chars": map[string]any{"type": "integer", "description": "Truncate output to this many characters (default: 8000)."},
}

// taskSummary is the compact view: what a caller needs to act on a result.
type taskSummary struct {
	ID                 string   `json:"id"`
	Status             string   `json:"status"`
	Agent              string   `json:"agent"`
	Model              string   `json:"model,omitempty"`
	Effort             string   `json:"effort,omitempty"`
	Duration           string   `json:"duration,omitempty"`
	InputTokens        int64    `json:"input_tokens"`
	OutputTokens       int64    `json:"output_tokens"`
	SessionID          string   `json:"session_id,omitempty"`
	Output             string   `json:"output,omitempty"`
	OutputCharsDropped int      `json:"output_chars_dropped,omitempty"`
	Error              string   `json:"error,omitempty"`
	FilesChanged       []string `json:"files_changed,omitempty"`
	Worktree           string   `json:"worktree,omitempty"`
	WorktreeBranch     string   `json:"worktree_branch,omitempty"`
}

type taskDetail struct {
	hub.TaskRecord
	OutputCharsDropped int `json:"output_chars_dropped,omitempty"`
}

func (o outputOpts) view(rec hub.TaskRecord) any {
	limit := o.MaxOutputChars
	if limit <= 0 {
		limit = defaultMaxOutputChars
	}
	output, dropped := truncate(rec.Output, limit)
	if o.Verbose {
		rec.Output = output
		return taskDetail{TaskRecord: rec, OutputCharsDropped: dropped}
	}
	return taskSummary{ID: rec.ID, Status: rec.Status, Agent: rec.To, Model: rec.Model, Effort: rec.Effort, Duration: rec.Duration, InputTokens: rec.InputTokens, OutputTokens: rec.OutputTokens, SessionID: rec.SessionID, Output: output, OutputCharsDropped: dropped, Error: rec.Error, FilesChanged: rec.FilesChanged, Worktree: rec.Worktree, WorktreeBranch: rec.WorktreeBranch}
}

// truncate keeps the head and tail of text within limit characters and says how many were dropped.
func truncate(text string, limit int) (string, int) {
	n := utf8.RuneCountInString(text)
	if n <= limit {
		return text, 0
	}
	runes := []rune(text)
	head := limit / 2
	tail := limit - head
	dropped := n - limit
	return string(runes[:head]) + fmt.Sprintf("\n[... %d chars dropped ...]\n", dropped) + string(runes[n-tail:]), dropped
}
