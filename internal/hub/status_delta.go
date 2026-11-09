package hub

import (
	"fmt"
	"hash/fnv"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// statusTailWindow is how many trailing items are always re-checked, because the newest ones are still being edited.
const statusTailWindow = 8

// statusQuery is what a client already holds. A request without delta=1 gets the full lists, as before.
type statusQuery struct {
	delta                bool
	chatLen, tasksLen    int
	chatTail, tasksTail  string // id of the last item the client holds; proves the lists still line up
	chatKnown, taskKnown map[string]string
}

func parseStatusQuery(r *http.Request) statusQuery {
	v := r.URL.Query()
	q := statusQuery{delta: v.Get("delta") == "1", chatKnown: map[string]string{}, taskKnown: map[string]string{}}
	q.chatLen, _ = strconv.Atoi(v.Get("chat_len"))
	q.tasksLen, _ = strconv.Atoi(v.Get("tasks_len"))
	q.chatTail, q.tasksTail = v.Get("chat_tail"), v.Get("tasks_tail")
	addKnown(q.chatKnown, v["chat_known"])
	addKnown(q.taskKnown, v["task_known"])
	return q
}

func addKnown(dst map[string]string, entries []string) {
	for _, e := range entries {
		if id, rev, ok := strings.Cut(e, "~"); ok {
			dst[id] = rev
		}
	}
}

// TaskRev fingerprints the parts of a task that change after it is created, without hashing whole outputs.
func TaskRev(t TaskRecord) string {
	return fingerprint(t.Status, t.ProcessState, t.Duration, strconv.Itoa(len(t.Error)), strconv.Itoa(len(t.Output)), strconv.Itoa(len(t.Stdout)),
		strconv.Itoa(len(t.Stderr)), strconv.Itoa(len(t.LiveOutput)), strconv.FormatInt(t.OutputBytes, 10), strconv.FormatInt(t.InputTokens+t.OutputTokens, 10),
		strconv.FormatBool(t.UsageKnown), strconv.FormatBool(t.Canceled), strconv.FormatInt(t.CompletedAt.UnixNano(), 10), strconv.FormatInt(t.LastActivityAt.UnixNano(), 10))
}

func ChatRev(m ChatMessage) string {
	return fingerprint(m.Kind, m.Channel, m.Sender, m.AgentID, strconv.Itoa(len(m.Text)))
}

// TaskOpen reports whether a task may still change.
func TaskOpen(t TaskRecord) bool {
	switch t.Status {
	case "completed", "failed", "canceled":
		return false
	}
	return true
}

func fingerprint(parts ...string) string {
	h := fnv.New64a()
	h.Write([]byte(strings.Join(parts, "\x1f")))
	return fmt.Sprintf("%x", h.Sum64())
}

// deltaItems returns the items a client must merge by id. It returns the whole list (delta=false) when the
// client holds nothing or its last item no longer matches, e.g. after a clear, archive or hub restart.
func deltaItems[T any](items []T, have int, tail string, known map[string]string, id, rev func(T) string, open func(T) bool) ([]T, bool) {
	if have <= 0 || have > len(items) || tail == "" || id(items[have-1]) != tail {
		return append([]T(nil), items...), false
	}
	var out []T
	for i := range items {
		it := items[i]
		switch r, ok := known[id(it)]; {
		case i >= have:
			out = append(out, it)
		case ok:
			if r != rev(it) {
				out = append(out, it)
			}
		case open(it) || i >= have-statusTailWindow:
			out = append(out, it)
		}
	}
	return out, true
}

// addStatusLists adds the chat and task parts of /status to payload. Callers hold s.mu.
func (s *Server) addStatusLists(payload map[string]any, q statusQuery) {
	if !q.delta {
		payload["tasks"], payload["chat_history"] = append([]TaskRecord(nil), s.tasks...), append([]ChatMessage(nil), s.chatHistory...)
		return
	}
	tasks, tasksDelta := deltaItems(s.tasks, q.tasksLen, q.tasksTail, q.taskKnown, func(t TaskRecord) string { return t.ID }, TaskRev, TaskOpen)
	chat, chatDelta := deltaItems(s.chatHistory, q.chatLen, q.chatTail, q.chatKnown, func(m ChatMessage) string { return m.ID }, ChatRev, func(ChatMessage) bool { return false })
	payload["tasks"], payload["chat_history"], payload["tasks_delta"], payload["chat_delta"] = tasks, chat, tasksDelta, chatDelta
	payload["tasks_total"], payload["chat_total"] = len(s.tasks), len(s.chatHistory)
}

// StatusQueryValues is the client-side counterpart of parseStatusQuery.
func StatusQueryValues(chat []ChatMessage, tasks []TaskRecord) url.Values {
	v := url.Values{"delta": {"1"}}
	if len(chat) > 0 {
		v.Set("chat_len", strconv.Itoa(len(chat)))
		v.Set("chat_tail", chat[len(chat)-1].ID)
		for _, m := range chat[max(0, len(chat)-statusTailWindow):] {
			v.Add("chat_known", m.ID+"~"+ChatRev(m))
		}
	}
	if len(tasks) > 0 {
		v.Set("tasks_len", strconv.Itoa(len(tasks)))
		v.Set("tasks_tail", tasks[len(tasks)-1].ID)
		known := 0
		for i, t := range tasks {
			if (i >= len(tasks)-statusTailWindow || TaskOpen(t)) && known < 64 {
				v.Add("task_known", t.ID+"~"+TaskRev(t))
				known++
			}
		}
	}
	return v
}
