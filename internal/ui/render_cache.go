package ui

import (
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/racconrad/ohagents/internal/hub"
)

const maxCachedBodies = 4096

// visKey and histKey list everything a cached result depends on, so a stale entry can never be returned.
type visKey struct {
	chats, tasks int
	ver          uint64
	focus, scope string
	leader       string
}
type histKey struct {
	vis    visKey
	width  int
	root   string
	cursor int
	labels string
}
type bodyKey struct {
	text  string
	width int
	root  string
}
type inputRowsKey struct {
	value  string
	width  int
	prompt string
}

// viewCache keeps rendered conversation output between refreshes. The model is copied by value on every
// update, so the cache is shared through a pointer; a nil cache disables caching.
type viewCache struct {
	visKey  visKey
	vis     []hub.ChatMessage
	visOK   bool
	histKey histKey
	hist    string
	histOK  bool
	bodies  map[bodyKey]string
	renders int // markdown renders done, for tests

	lastAt    time.Time
	lastCost  time.Duration
	refreshes int // refreshViews calls, for tests

	shown      string // content last given to the viewport
	shownLines int

	detailsShown string
	detailsLines int

	wrapIn, wrapOut string // last wrapped details text; selected task output can be hundreds of KB
	wrapWidth       int

	rowsKey inputRowsKey
	rows    int
	rowsOK  bool
}

func newViewCache() *viewCache { return &viewCache{bodies: map[bodyKey]string{}} }

// body is the indented markdown of one message, rendered once per (text, width, root).
func (c *viewCache) body(text string, width int, root string) string {
	render := func() string { return indentText(renderMarkdown(safeText(text), max(10, width-6), root), "  ") }
	if c == nil {
		return render()
	}
	key := bodyKey{text, width, root}
	if out, ok := c.bodies[key]; ok {
		return out
	}
	if len(c.bodies) >= maxCachedBodies {
		clear(c.bodies)
	}
	c.renders++
	out := render()
	c.bodies[key] = out
	return out
}

func (m DashboardModel) visKey() visKey {
	return visKey{len(m.chatHistory), len(m.tasks), m.dataVer, m.focusedChatAgentID, m.chatScope, m.activeLeaderID}
}

// visible returns the conversation messages, recomputed only when the underlying data changes.
func (m DashboardModel) visible() []hub.ChatMessage {
	c, key := m.cache, m.visKey()
	if c == nil {
		return visibleMessages(m.conversationHistory())
	}
	if !c.visOK || c.visKey != key {
		c.vis, c.visKey, c.visOK = visibleMessages(m.conversationHistory()), key, true
	}
	return c.vis
}

func (m DashboardModel) labelsKey(labels map[string]string) string {
	var b strings.Builder
	for _, agent := range m.agents {
		b.WriteString(agent.ID + "\x1f" + labels[agent.ID] + "\x1e")
	}
	return b.String()
}

// setHistoryContent skips the viewport's O(content) relayout when nothing visible changed.
func (m *DashboardModel) setHistoryContent(content string) {
	c := m.cache
	if c != nil && content == c.shown && m.viewport.TotalLineCount() == c.shownLines {
		return
	}
	m.viewport.SetContent(content)
	if c != nil {
		c.shown, c.shownLines = content, m.viewport.TotalLineCount()
	}
}

func (m *DashboardModel) setDetailsContent(content string) {
	c := m.cache
	if c != nil && content == c.detailsShown && m.details.TotalLineCount() == c.detailsLines {
		return
	}
	m.details.SetContent(content)
	if c != nil {
		c.detailsShown, c.detailsLines = content, m.details.TotalLineCount()
	}
}

func (c *viewCache) wrap(text string, width int) string {
	if c == nil {
		return ansi.Wrap(text, width, "")
	}
	if text != c.wrapIn || width != c.wrapWidth {
		c.wrapIn, c.wrapWidth, c.wrapOut = text, width, ansi.Wrap(text, width, "")
	}
	return c.wrapOut
}
