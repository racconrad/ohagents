package hub

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/racconrad/ohagents/internal/provider"
)

const (
	activityRecent   = 4
	activityLabelMax = 80
)

// Activity is what an agent is doing right now plus its last few steps. It travels in every /status
// response, so it stays small: bounded labels and a short ring. The task title, requester and plan step
// are not repeated here; clients read them from the agent's task record and the flow list.
type Activity struct {
	Kind   string          `json:"kind"` // waiting, thinking, tool, edit, command, working, idle, error
	Label  string          `json:"label,omitempty"`
	Since  time.Time       `json:"since,omitzero"`
	Recent []ActivityEntry `json:"recent,omitempty"` // finished steps, newest last
	seen   bool            // the provider reports structured actions; otherwise output lines stand in
}

type ActivityEntry struct {
	Kind  string    `json:"kind"`
	Label string    `json:"label,omitempty"`
	At    time.Time `json:"at"`
}

// begin starts a run: the process is not up yet, so the agent is waiting.
func (a *Activity) begin(at time.Time) {
	*a = Activity{Kind: "waiting", Label: "starting", Since: at}
}

func (a *Activity) set(kind, label string, at time.Time) {
	label = clipActivity(label)
	if a.Kind == kind && (a.Label == label || kind == "thinking" || kind == "working") {
		a.Label = label
		return
	}
	a.archive()
	a.Kind, a.Label, a.Since = kind, label, at
}

// archive moves the current step into the ring; waiting and end states are not steps.
func (a *Activity) archive() {
	if a.Kind == "" || a.Kind == "waiting" || a.Kind == "idle" || a.Kind == "error" {
		return
	}
	a.Recent = append(a.Recent, ActivityEntry{a.Kind, a.Label, a.Since})
	if len(a.Recent) > activityRecent {
		a.Recent = slices.Delete(a.Recent, 0, len(a.Recent)-activityRecent)
	}
}

// track folds one provider progress event into the activity. Providers that expose no actions
// degrade to "working" with the last output line.
func (a *Activity) track(p provider.Progress, at time.Time) {
	switch {
	case p.State == "action":
		a.seen = true
		a.set(p.Kind, p.Label, at)
	case p.State == "exited":
		a.set("waiting", "finishing", at)
	case p.State == "output" && p.Stream != "stderr" && !a.seen:
		if line := lastLine(p.Text); line != "" {
			a.set("working", line, at)
		}
	}
}

// snapshot copies the activity for marshaling outside the lock and derives the end states from the
// agent status, which is where a run finishes or fails.
func (a Activity) snapshot(status string) Activity {
	a.Recent = slices.Clone(a.Recent)
	switch status {
	case "WORKING", "PLANNING":
	case "ERROR":
		a.archive()
		a.Kind, a.Label = "error", "last run failed"
	default:
		a.archive()
		a.Kind, a.Label = "idle", ""
	}
	return a
}

func lastLine(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	return strings.Join(strings.Fields(lines[len(lines)-1]), " ")
}

func clipActivity(label string) string {
	if utf8.RuneCountInString(label) <= activityLabelMax {
		return label
	}
	return string([]rune(label)[:activityLabelMax-1]) + "…"
}
