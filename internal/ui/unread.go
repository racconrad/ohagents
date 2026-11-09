package ui

import (
	"fmt"
	"sort"
	"strings"
)

const teamKey = "team"

// unreadState counts conversation messages per place (the team channel or an agent id) and how many of
// them the user has already had on screen.
type unreadState struct {
	ready        bool
	chats        int
	ver          uint64
	counts, seen map[string]int
}

// viewing reports whether the current view shows the conversation of key.
func (m DashboardModel) viewing(key string) bool {
	switch {
	case m.focusedChatAgentID != "":
		return key == m.focusedChatAgentID
	case m.chatScope == "team":
		return true
	}
	return key != teamKey
}

// trackUnread recounts when the data changed and marks everything on screen as seen.
func (m *DashboardModel) trackUnread() {
	u := m.unread
	if u == nil {
		return
	}
	if u.counts == nil || u.chats != len(m.chatHistory) || u.ver != m.dataVer {
		counts := map[string]int{}
		for _, msg := range m.chatHistory {
			if isUserMessage(msg) || !conversationMessage(msg) {
				continue
			}
			if msg.Channel == "team" {
				counts[teamKey]++
			} else if msg.AgentID != "" {
				counts[msg.AgentID]++
			}
		}
		u.counts, u.chats, u.ver = counts, len(m.chatHistory), m.dataVer
	}
	if u.seen == nil {
		u.seen = map[string]int{}
	}
	for key, n := range u.counts {
		// The first count is the baseline, so history that predates this session is not "unread".
		if !u.ready || m.viewing(key) || u.seen[key] > n {
			u.seen[key] = n
		}
	}
	u.ready = true
}

// unreadSummary names where new messages arrived that the current view does not show.
func (m DashboardModel) unreadSummary() string {
	u := m.unread
	if u == nil || !u.ready {
		return ""
	}
	var parts []string
	for key, n := range u.counts {
		if m.viewing(key) || n <= u.seen[key] {
			continue
		}
		name := key
		if agent := m.agentByID(key); agent != nil {
			name = agentName(agent)
		}
		parts = append(parts, fmt.Sprintf("%s +%d", safeText(name), n-u.seen[key]))
	}
	if len(parts) == 0 {
		return ""
	}
	sort.Strings(parts)
	if len(parts) > 3 {
		parts = append(parts[:3], fmt.Sprintf("+%d more", len(parts)-3))
	}
	return "● unread: " + strings.Join(parts, " · ")
}
