package ui

import (
	"net/url"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
)

// pollStatus asks the hub only for what changed since the lists the model already holds.
func (m DashboardModel) pollStatus() tea.Cmd {
	return fetchStatusQuery(m.hubURL, m.pollQuery().Encode())
}

func (m DashboardModel) pollQuery() url.Values {
	if m.needFull {
		return hub.StatusQueryValues(nil, nil)
	}
	return hub.StatusQueryValues(m.chatHistory, m.tasks)
}

// mergeStatusLists applies the chat and task lists of a status response. A full response replaces the
// lists; a delta replaces items by id and appends new ones. A count mismatch asks for a full reload.
func (m *DashboardModel) mergeStatusLists(msg statusResponseMsg) {
	chat, chatOK, chatChanged := mergeByID(m.chatHistory, msg.ChatHistory, msg.ChatDelta, msg.ChatTotal, func(c hub.ChatMessage) string { return c.ID })
	tasks, tasksOK, tasksChanged := mergeByID(m.tasks, msg.Tasks, msg.TasksDelta, msg.TasksTotal, func(t hub.TaskRecord) string { return t.ID })
	m.chatHistory, m.tasks = chat, tasks
	m.needFull = !chatOK || !tasksOK
	if chatChanged || tasksChanged {
		m.dataVer++
	}
}

func mergeByID[T any](have, got []T, delta bool, total int, id func(T) string) (merged []T, ok, changed bool) {
	if !delta {
		return got, true, true
	}
	if len(got) == 0 {
		return have, len(have) == total, false
	}
	at := make(map[string]int, len(have))
	for i, item := range have {
		at[id(item)] = i
	}
	merged = have
	for _, item := range got {
		if i, found := at[id(item)]; found {
			merged[i] = item
		} else {
			at[id(item)] = len(merged)
			merged = append(merged, item)
		}
	}
	return merged, len(merged) == total, true
}
