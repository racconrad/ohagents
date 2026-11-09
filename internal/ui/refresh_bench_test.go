package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
)

func longConversation(n int) DashboardModel {
	m := NewDashboardModel("")
	m.streamEvents = make(chan tea.Msg)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	next, _ = next.Update(status("WORKING", "running"))
	m = next.(DashboardModel)
	msgs := make([]hub.ChatMessage, 0, n)
	for i := 0; i < n; i++ {
		kind, agent := "chat", "codex"
		if i%2 == 0 {
			kind, agent = "user", ""
		}
		text := fmt.Sprintf("Message %d\n\n- item **one** in `pkg/file%d.go`\n- item two\n\n```go\nfunc f%d() { return }\n```\n%s", i, i, i, strings.Repeat("lorem ipsum dolor sit amet ", 8))
		msgs = append(msgs, hub.ChatMessage{Kind: kind, ID: fmt.Sprintf("msg-%d", i), Sender: "x", AgentID: agent, Text: text, CreatedAt: time.Unix(int64(1700000000+i), 0)})
	}
	m.chatHistory = msgs
	m.dataVer++
	m.refreshViews()
	return m
}

// quietPoll is a delta status response that carries no new chat or task data.
func quietPoll(m DashboardModel) statusResponseMsg {
	s := status("WORKING", "running")
	s.ChatDelta, s.TasksDelta = true, true
	s.ChatTotal, s.TasksTotal = len(m.chatHistory), len(m.tasks)
	s.Tasks, s.ChatHistory = nil, nil
	return s
}

var benchSizes = []int{100, 500, 2000}

// One streamed token as the UI loop sees it. Refreshes are throttled by their own cost, so this stays flat.
func BenchmarkStreamToken(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(fmt.Sprintf("N=%d", n), func(b *testing.B) {
			var model tea.Model = longConversation(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				model, _ = model.Update(streamEventMsg{TaskID: "t1", AgentID: "codex", Text: "tok "})
			}
		})
	}
}

// One rendered frame after a token: what a flush costs once the throttle lets it through.
func BenchmarkStreamFlush(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(fmt.Sprintf("N=%d", n), func(b *testing.B) {
			m := longConversation(n)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				m.applyStream(streamEventMsg{TaskID: "t1", AgentID: "codex", Text: "tok "})
				m.refreshViews()
			}
		})
	}
}

// The once-a-second poll when nothing changed.
func BenchmarkStatusPollIdle(b *testing.B) {
	for _, n := range benchSizes {
		b.Run(fmt.Sprintf("N=%d", n), func(b *testing.B) {
			m := longConversation(n)
			var model tea.Model = m
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				model, _ = model.Update(quietPoll(m))
			}
		})
	}
}
