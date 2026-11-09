package ui

import (
	"github.com/charmbracelet/x/ansi"
	"strings"
	"testing"
	"time"

	"github.com/racconrad/ohagents/internal/hub"
	"github.com/racconrad/ohagents/internal/usage"
)

func TestUsageViewListsAgentsByNameBelowProviderLimits(t *testing.T) {
	m := DashboardModel{
		agents:        []*hub.AgentState{{ID: "codex", Name: "Forge", App: "codex"}, {ID: "plain", App: "claude"}},
		providerUsage: []usage.Snapshot{{Provider: "codex", Windows: []usage.Window{{Label: "5h", Percent: 42, ResetsAt: time.Now().Add(90 * time.Minute)}}}},
	}
	out := m.usageDetails()
	limits, agents := strings.Index(out, "Subscription limits"), strings.Index(out, "Agents")
	if limits < 0 || agents < limits || !strings.Contains(out, "42%") || !strings.Contains(out, "Forge") || !strings.Contains(out, "plain") {
		t.Fatalf("unexpected usage view:\n%s", out)
	}
}

func TestCompactPanelShowsAgentsLeftAndChatRight(t *testing.T) {
	m := DashboardModel{width: 48, height: 14, isLoaded: true, connected: true, activeLeaderID: "lead",
		agents: []*hub.AgentState{{ID: "lead", Name: "Atlas", Status: "IDLE"}, {ID: "w", Name: "Scout", Status: "WORKING"}}, selectedAgentID: "lead"}
	m.textInput.Placeholder = "Message"
	layout := m.layout()
	if !layout.compact || !layout.twoColumns || layout.agentWidth != 18 || layout.top != 3 {
		t.Fatalf("unexpected compact layout: %+v", layout)
	}
	m.refreshViews()
	view := ansi.Strip(m.View())
	first := strings.Split(view, "\n")
	if strings.Index(view, "Agents") > strings.Index(view, "Chat") || !strings.Contains(view, "Atlas") || len(first) > m.height {
		t.Fatalf("agents must come first and fit the panel:\n%s", view)
	}
	for _, line := range first {
		if ansi.StringWidth(line) > m.width {
			t.Fatalf("line wider than the panel (%d): %q", ansi.StringWidth(line), line)
		}
	}
	if (DashboardModel{width: 30}).layout().compact {
		t.Fatal("below 32 columns the single-column fallback must apply")
	}
}
