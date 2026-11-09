package ui

import (
	"fmt"
	"time"

	"github.com/racconrad/ohagents/internal/hub"
	"github.com/racconrad/ohagents/internal/usage"
)

// quotaLines renders subscription rate-limit windows reported by each provider.
func quotaLines(snaps []usage.Snapshot) []string {
	lines := []string{heading.Render("Subscription limits")}
	if len(snaps) == 0 {
		return append(lines, muted.Render("loading..."), "")
	}
	for _, snap := range snaps {
		lines = append(lines, heading.Render(agentIcon(&hub.AgentState{App: snap.Provider})+" "+snap.Provider))
		if snap.Error != "" {
			lines = append(lines, muted.Render("  "+safeText(snap.Error)))
		}
		for _, w := range snap.Windows {
			pct := w.Percent
			style := active
			switch {
			case pct >= 90:
				style = danger
			case pct >= 70:
				style = warning
			}
			lines = append(lines, fmt.Sprintf("  %-9s [%s] %s %s", w.Label, bar(int64(pct), 100, 10), style.Render(fmt.Sprintf("%3.0f%%", pct)), muted.Render(resetIn(w.ResetsAt))))
		}
	}
	return append(lines, "")
}

func resetIn(t time.Time) string {
	d := time.Until(t)
	switch {
	case t.IsZero():
		return ""
	case d <= 0:
		return "reset passed"
	case d < time.Hour:
		return fmt.Sprintf("resets in %dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("resets in %dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("resets in %dd", int(d.Hours()/24))
}
