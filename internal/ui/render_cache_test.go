package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"github.com/racconrad/ohagents/internal/hub"
)

func TestStreamTokensDoNotRerenderHistory(t *testing.T) {
	m := longConversation(2000)
	base := m.cache.renders
	for i := 0; i < 20; i++ {
		m.applyStream(streamEventMsg{TaskID: "t1", AgentID: "codex", Text: "token "})
		m.refreshViews()
	}
	if got := m.cache.renders - base; got != 0 {
		t.Fatalf("history re-rendered %d times during streaming", got)
	}
}

func TestRenderCacheInvalidatesOnWidthAndEdit(t *testing.T) {
	m := longConversation(50)
	warm := m.cache.renders
	m.refreshViews()
	if m.cache.renders != warm {
		t.Fatal("unchanged refresh re-rendered")
	}

	next, _ := m.Update(tea.WindowSizeMsg{Width: 90, Height: 40})
	m = next.(DashboardModel)
	if m.cache.renders == warm {
		t.Fatal("width change kept stale renders")
	}

	warm = m.cache.renders
	edited := m.chatHistory[10]
	edited.Text = "edited **body**"
	poll := quietPoll(m)
	poll.ChatHistory, poll.ChatDelta = []hub.ChatMessage{edited}, true
	next, _ = m.Update(poll)
	m = next.(DashboardModel)
	if got := m.cache.renders - warm; got != 1 {
		t.Fatalf("edit re-rendered %d messages, want 1", got)
	}
	if !strings.Contains(ansi.Strip(m.historyContent()), "edited body") {
		t.Fatal("edited text not shown")
	}
}

func TestRenderCacheFollowsFocusedAgent(t *testing.T) {
	m := longConversation(20)
	all := m.historyContent()
	m.focusedChatAgentID = "codex"
	if m.historyContent() == all {
		t.Fatal("focusing an agent kept the unfocused history")
	}
}

func TestStreamRefreshIsThrottledByCost(t *testing.T) {
	m := longConversation(20)
	m.cache.lastAt, m.cache.lastCost = time.Now(), 40*time.Millisecond
	before := m.cache.refreshes
	var model tea.Model = m
	flushes := 0
	for i := 0; i < 100; i++ {
		var cmd tea.Cmd
		model, cmd = model.Update(streamEventMsg{TaskID: "t1", AgentID: "codex", Text: "tok "})
		if cmd != nil && model.(DashboardModel).flushPending {
			flushes++
		}
	}
	m = model.(DashboardModel)
	if m.cache.refreshes != before {
		t.Fatalf("%d refreshes during the burst", m.cache.refreshes-before)
	}
	if !m.flushPending || flushes == 0 {
		t.Fatal("no flush scheduled")
	}
	if got := strings.Count(m.live["codex"].text, "tok "); got != 100 {
		t.Fatalf("tokens lost while deferring: %d", got)
	}
	model, _ = model.Update(streamFlushMsg{})
	if model.(DashboardModel).cache.refreshes != before+1 || model.(DashboardModel).flushPending {
		t.Fatal("flush did not render once")
	}
	if !strings.Contains(model.View(), "tok") {
		t.Fatal("flushed view misses streamed text")
	}
}

func TestPlanJSONIsStillHidden(t *testing.T) {
	plan := hub.ChatMessage{Text: "```json\n{\"steps\":[{\"id\":\"a\"}]}\n```"}
	if conversationMessage(plan) || !conversationMessage(hub.ChatMessage{Text: "plain answer"}) {
		t.Fatal("plan filtering changed")
	}
}
