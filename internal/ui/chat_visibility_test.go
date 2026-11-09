package ui

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
)

func countText(messages []hub.ChatMessage, text string) int {
	n := 0
	for _, message := range messages {
		if message.Text == text {
			n++
		}
	}
	return n
}

func TestDirectScopeShowsWorkerReplyForUser(t *testing.T) {
	m := DashboardModel{activeLeaderID: "leader", chatScope: "direct", chatHistory: []hub.ChatMessage{
		{ID: "1", Sender: "orchestrator", AgentID: "scout", Kind: "final", Channel: "direct", Text: "scout reply"},
		{ID: "2", Sender: "orchestrator", AgentID: "scout", Kind: "final", Text: "legacy worker note"},
	}}
	got := m.conversationHistory()
	if countText(got, "scout reply") != 1 || countText(got, "legacy worker note") != 0 {
		t.Fatalf("direct scope lost the worker reply or leaked legacy history: %+v", got)
	}
}

func TestFocusedChatKeepsIdenticalReplies(t *testing.T) {
	now := time.Now()
	m := DashboardModel{focusedChatAgentID: "scout", chatHistory: []hub.ChatMessage{
		{ID: "1", AgentID: "scout", Kind: "final", Text: "ok", CreatedAt: now},
		{ID: "2", AgentID: "scout", Kind: "final", Text: "ok", CreatedAt: now.Add(2 * time.Second)},
	}, tasks: []hub.TaskRecord{
		{ID: "t1", To: "scout", Task: "a", Output: "ok", CreatedAt: now},
		{ID: "t2", To: "scout", Task: "b", Output: "ok", CreatedAt: now.Add(2 * time.Second)},
		{ID: "t3", To: "scout", Task: "c", Output: "ok", CreatedAt: now.Add(4 * time.Second)},
	}}
	if got := countText(m.conversationHistory(), "ok"); got != 3 {
		t.Fatalf("want 3 replies (2 stored, 1 only in its task), got %d", got)
	}
}

func TestLiveTextSurvivesUntilFinalMessageArrives(t *testing.T) {
	m := streamingModel().(DashboardModel)
	m.applyStream(streamEventMsg{TaskID: "t1", AgentID: "codex", Text: "partial"})
	done := status("IDLE", "completed")
	done.Tasks[0].CompletedAt = time.Now()
	next, _ := m.Update(done)
	m = next.(DashboardModel)
	if m.live["codex"].text != "partial" {
		t.Fatal("live text dropped before the final message arrived")
	}
	done.ChatHistory = []hub.ChatMessage{{ID: "m", Kind: "final", AgentID: "codex", CreatedAt: time.Now().Add(time.Second)}}
	next, _ = m.Update(done)
	if _, ok := next.(DashboardModel).live["codex"]; ok {
		t.Fatal("live text kept after the final message arrived")
	}
}

func TestLiveTextOfUnknownTaskIsKeptThenGivenUp(t *testing.T) {
	m := streamingModel().(DashboardModel)
	m.applyStream(streamEventMsg{TaskID: "future", AgentID: "codex", Text: "early"})
	var next tea.Model = m
	for i := 0; i < liveGracePolls-1; i++ {
		next, _ = next.Update(status("WORKING", "running"))
	}
	if next.(DashboardModel).live["codex"].text != "early" {
		t.Fatal("text of a task the poll has not seen yet was blanked")
	}
	next, _ = next.Update(status("WORKING", "running"))
	if _, ok := next.(DashboardModel).live["codex"]; ok {
		t.Fatal("orphan live text never expired")
	}
}

func TestTruncatedLiveTextIsMarked(t *testing.T) {
	m := streamingModel().(DashboardModel)
	m.applyStream(streamEventMsg{TaskID: "t1", AgentID: "codex", Text: strings.Repeat("x", liveTextLimit+1)})
	if !strings.Contains(m.liveLines(), "earlier output truncated") {
		t.Fatal("no marker for the cut start of a long answer")
	}
	short := streamingModel().(DashboardModel)
	short.applyStream(streamEventMsg{TaskID: "t1", AgentID: "codex", Text: "short"})
	if strings.Contains(short.liveLines(), "truncated") {
		t.Fatal("marker shown for an untruncated answer")
	}
}

func TestReplayedStreamEventIsAppliedOnce(t *testing.T) {
	m := streamingModel().(DashboardModel)
	for _, id := range []uint64{5, 6, 6, 5} {
		m.applyStream(streamEventMsg{TaskID: "t1", AgentID: "codex", Text: fmt.Sprint(id), ID: id})
	}
	if got := m.live["codex"].text; got != "56" {
		t.Fatalf("replayed events doubled the text: %q", got)
	}
}

func TestStreamDispatchCarriesEventID(t *testing.T) {
	out := make(chan tea.Msg, 1)
	c := &streamClient{out: out}
	c.dispatch("42", "token", `{"task_id":"t1","agent_id":"a","text":"x"}`)
	if ev := (<-out).(streamEventMsg); ev.ID != 42 {
		t.Fatalf("event id lost: %d", ev.ID)
	}
}

func TestHungSendFailsAndFreesInput(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	defer srv.Close()
	defer close(release)
	old := requestTimeout
	requestTimeout = 50 * time.Millisecond
	defer func() { requestTimeout = old }()

	m := NewDashboardModel(srv.URL)
	m.sending, m.lastDraft = true, "hello"
	next, _ := m.Update(sendChatMessage(srv.URL, "hello")())
	got := next.(DashboardModel)
	if got.sending || got.err == nil {
		t.Fatalf("send stayed locked or hid the failure: sending=%v err=%v", got.sending, got.err)
	}
	if got.textInput.Value() != "hello" {
		t.Fatal("draft was not restored")
	}
}

func TestConversationMessageHidesOnlyHubTelemetry(t *testing.T) {
	hidden := []string{"task-12345 -> codex · model", "task-9 completed: ok", "{\"steps\":[{\"id\":\"a\"}]}"}
	shown := []string{"task-management tips -> see docs", "task-list completed: nothing", "{\"steps\": 3}", "{\"steps\": \"walk\"}"}
	for _, text := range hidden {
		if conversationMessage(hub.ChatMessage{Text: text}) {
			t.Fatalf("telemetry shown: %q", text)
		}
	}
	for _, text := range shown {
		if !conversationMessage(hub.ChatMessage{Text: text}) {
			t.Fatalf("legitimate message hidden: %q", text)
		}
	}
}

func TestUnreadMarksOtherChannel(t *testing.T) {
	m := NewDashboardModel("http://hub.test")
	m.activeLeaderID = "leader"
	m.agents = []*hub.AgentState{{ID: "leader"}, {ID: "scout", Title: "Scout"}}
	m.chatHistory = []hub.ChatMessage{{ID: "1", Kind: "flow", Channel: "team", AgentID: "scout", Text: "old"}}
	m.trackUnread()
	if m.unreadSummary() != "" {
		t.Fatal("history that predates the session counted as unread")
	}
	m.chatHistory = append(m.chatHistory, hub.ChatMessage{ID: "2", Kind: "flow", Channel: "team", AgentID: "scout", Text: "new"})
	m.dataVer++
	m.trackUnread()
	if !strings.Contains(m.targetBadge(), "unread: team +1") {
		t.Fatalf("no unread marker in direct scope: %q", m.targetBadge())
	}
	m.chatScope = "team"
	m.trackUnread()
	if m.unreadSummary() != "" {
		t.Fatal("unread not cleared after viewing the team channel")
	}
	m.focusedChatAgentID = "scout"
	m.chatHistory = append(m.chatHistory, hub.ChatMessage{ID: "3", Kind: "final", Channel: "direct", AgentID: "leader", Sender: "orchestrator", Text: "hi"})
	m.dataVer++
	m.trackUnread()
	if !strings.Contains(m.unreadSummary(), "leader +1") {
		t.Fatalf("leader reply not flagged while focused on a worker: %q", m.unreadSummary())
	}
}

func TestTeamResultMessagesAreShownAndCounted(t *testing.T) {
	// A step output can look like telemetry or a plan; the kind alone decides.
	result := hub.ChatMessage{ID: "r", Kind: "result", Channel: "team", Sender: "worker", AgentID: "scout", Text: "step s1 result:\ntask-1 -> done"}
	if !conversationMessage(result) {
		t.Fatal("result message hidden")
	}
	m := NewDashboardModel("http://hub.test")
	m.activeLeaderID = "leader"
	m.trackUnread()
	m.chatHistory = []hub.ChatMessage{result}
	m.dataVer++
	m.trackUnread()
	if !strings.Contains(m.unreadSummary(), "team +1") {
		t.Fatalf("result not counted as unread team activity: %q", m.unreadSummary())
	}
	if len(m.conversationHistory()) != 0 {
		t.Fatal("team result leaked into the direct channel")
	}
	m.chatScope = "team"
	if !strings.Contains(renderChatHistory(m.conversationHistory(), 80, "", -1, nil), "step s1 result") {
		t.Fatal("result not rendered in the team channel")
	}
}
