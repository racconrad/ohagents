package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
)

func status(agentStatus, taskStatus string) statusResponseMsg {
	return statusResponseMsg{
		Agents: []*hub.AgentState{{ID: "codex", Status: agentStatus}},
		Tasks:  []hub.TaskRecord{{ID: "t1", To: "codex", Status: taskStatus}},
	}
}

func streamingModel() tea.Model {
	m := NewDashboardModel("")
	m.streamEvents = make(chan tea.Msg)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	next, _ = next.Update(status("WORKING", "running"))
	return next
}

func TestStreamedTokensRenderProgressively(t *testing.T) {
	model := streamingModel()
	for _, chunk := range []string{"Parsing ", "the input"} {
		model, _ = model.Update(streamEventMsg{TaskID: "t1", AgentID: "codex", Text: chunk})
	}
	view := model.View()
	if !strings.Contains(view, "Parsing") || !strings.Contains(view, "the input") {
		t.Fatalf("streamed text missing:\n%s", view)
	}
	if strings.Contains(view, "is typing") {
		t.Fatal("typing indicator shown next to live output")
	}
}

func TestLiveTextClearsWhenTaskFinishes(t *testing.T) {
	model := streamingModel()
	model, _ = model.Update(streamEventMsg{TaskID: "t1", AgentID: "codex", Text: "partial answer"})
	done := status("IDLE", "completed")
	done.Tasks[0].CompletedAt = time.Now().Add(-time.Second)
	done.ChatHistory = []hub.ChatMessage{{ID: "m1", Kind: "final", Sender: "orchestrator", AgentID: "codex", Text: "final answer", CreatedAt: time.Now()}}
	model, _ = model.Update(done)
	if strings.Contains(model.View(), "partial answer") {
		t.Fatal("live text outlived its final message")
	}
}

func TestLiveTextIsBoundedAndResetsPerTask(t *testing.T) {
	m := streamingModel().(DashboardModel)
	m.applyStream(streamEventMsg{TaskID: "t1", AgentID: "codex", Text: strings.Repeat("é", liveTextLimit)})
	if got := m.live["codex"].text; len(got) > liveTextLimit || !strings.HasPrefix(got, "é") {
		t.Fatalf("unbounded or split rune: %d", len(got))
	}
	m.applyStream(streamEventMsg{TaskID: "t2", AgentID: "codex", Text: "new"})
	if m.live["codex"].text != "new" {
		t.Fatal("previous task text leaked into the next task")
	}
}
