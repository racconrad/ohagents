package ui

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/key"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/racconrad/ohagents/internal/hub"
	"github.com/racconrad/ohagents/internal/usage"
)

type DashboardModel struct {
	focusedChatAgentID                                                                          string
	hubURL                                                                                      string
	agents                                                                                      []*hub.AgentState
	tasks                                                                                       []hub.TaskRecord
	chatHistory                                                                                 []hub.ChatMessage
	activeLeaderID, activeLeaderModel                                                           string
	totalTokens, maxTokens, reservedTokens, unverifiedTokens                                    int64
	circuitTripped, kittyConnected, planning, pendingPlan, sidebarHidden, connected, usageKnown bool
	err, connectionErr                                                                          error
	width, height, frame                                                                        int
	textInput                                                                                   textarea.Model
	viewport, details                                                                           viewport.Model
	isLoaded, fetching, sending, sidebarFocused                                                 bool
	selectedAgentID, cancelTaskID, inputMode                                                    string
	listStart                                                                                   int
	projectRoot, localRoot, notice, lastDraft, modelTarget                                      string
	picker                                                                                      *picker
	dropdown                                                                                    *autocompleteDropdown
	form                                                                                        *agentForm
	sidebarView, taskCursor, msgCursor                                                          int
	reveal                                                                                      bool
	office                                                                                      bool // the office view replaces the chat and sidebar
	officeFloor                                                                                 bool // true to render 2D animated floor simulation; false for desk grid
	officeTop                                                                                   int  // first visible desk row
	providerUsage                                                                               []usage.Snapshot
	queue                                                                                       []hub.QueuedTask
	inspect                                                                                     bool // show the selected item's output and details instead of the gauges
	cachedSkills                                                                                []hub.Skill
	cachedMCP                                                                                   []hub.MCPItem
	skillsLoaded                                                                                bool
	mcpLoaded                                                                                   bool
	completeStart, completeEnd                                                                  int
	flow                                                                                        []hub.FlowStep
	worktrees                                                                                   []hub.WorktreeInfo
	worktreeDiffs                                                                               map[string]string
	chatScope                                                                                   string // "direct" or "team"
	planStartedAt                                                                               time.Time
	planDuration                                                                                string
	tokenBreakdown                                                                              TokenBreakdown
	live                                                                                        map[string]liveText // agent id -> output streamed while its task runs
	streamEvents                                                                                <-chan tea.Msg
	streamDown                                                                                  bool   // true while the SSE connection is being re-established
	dataVer                                                                                     uint64 // bumped whenever a status update changes chatHistory or tasks
	needFull                                                                                    bool   // ask for the full lists on the next poll
	flushPending                                                                                bool   // a coalesced stream refresh is already scheduled
	cache                                                                                       *viewCache
	unread                                                                                      *unreadState // where messages arrived that the current view does not show
}

type TokenBreakdown struct {
	ByModel          map[string]int64 `json:"by_model"`
	BySkill          map[string]int64 `json:"by_skill"`
	PromptTokens     int64            `json:"prompt_tokens"`
	CompletionTokens int64            `json:"completion_tokens"`
}

type tickMsg time.Time
type animationMsg time.Time
type actionSuccessMsg struct{}
type chatSentMsg struct{ Text string }
type statusError struct{ error }

type statusResponseMsg struct {
	Agents            []*hub.AgentState  `json:"agents"`
	Tasks             []hub.TaskRecord   `json:"tasks"`
	ChatHistory       []hub.ChatMessage  `json:"chat_history"`
	ActiveLeaderID    string             `json:"active_leader_id"`
	ActiveLeaderModel string             `json:"active_leader_model"`
	TotalTokens       int64              `json:"total_tokens"`
	MaxTokens         int64              `json:"max_tokens"`
	ReservedTokens    int64              `json:"reserved_tokens"`
	UnverifiedTokens  int64              `json:"unverified_tokens"`
	UsageKnown        bool               `json:"usage_known"`
	CircuitTripped    bool               `json:"circuit_tripped"`
	KittyConnected    bool               `json:"kitty_connected"`
	Planning          bool               `json:"planning"`
	PendingPlan       bool               `json:"pending_plan"`
	Queue             []hub.QueuedTask   `json:"queue"`
	ProjectRoot       string             `json:"project_root"`
	ProviderUsage     []usage.Snapshot   `json:"provider_usage"`
	Flow              []hub.FlowStep     `json:"flow"`
	Worktrees         []hub.WorktreeInfo `json:"worktrees"`
	PlanStartedAt     string             `json:"plan_started_at"`
	PlanDuration      string             `json:"plan_duration"`
	TokenBreakdown    TokenBreakdown     `json:"token_breakdown"`
	ChatDelta         bool               `json:"chat_delta"`
	TasksDelta        bool               `json:"tasks_delta"`
	ChatTotal         int                `json:"chat_total"`
	TasksTotal        int                `json:"tasks_total"`
}

func NewDashboardModel(hubURL string) DashboardModel {
	if hubURL == "" {
		hubURL = "http://127.0.0.1:9099"
	}
	if !strings.HasPrefix(hubURL, "http://") && !strings.HasPrefix(hubURL, "https://") {
		hubURL = "http://" + hubURL
	}
	input := textarea.New()
	input.Placeholder = "Ask or orchestrate... (/help, @agent, #skill)"
	input.Focus()
	input.CharLimit = 8000
	input.Prompt = "❯ "
	input.ShowLineNumbers = false
	input.SetHeight(1)
	chat := viewport.New(60, 15)
	// Letter keys stay with the input; only paging keys scroll the conversation.
	chat.KeyMap = viewport.KeyMap{PageDown: key.NewBinding(key.WithKeys("pgdown")), PageUp: key.NewBinding(key.WithKeys("pgup"))}
	cwd, _ := os.Getwd()
	return DashboardModel{hubURL: strings.TrimRight(hubURL, "/"), textInput: input, viewport: chat, details: viewport.New(30, 10), fetching: true, localRoot: cwd, msgCursor: -1, worktreeDiffs: make(map[string]string), chatScope: "direct", cache: newViewCache(), unread: &unreadState{}}
}

func (m DashboardModel) Init() tea.Cmd {
	return tea.Batch(m.pollStatus(), preloadSkills(m.hubURL), preloadMCP(m.hubURL), startStream(m.hubURL), textarea.Blink, tick(), animationTick())
}
func tick() tea.Cmd { return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) }) }
func animationTick() tea.Cmd {
	return tea.Tick(150*time.Millisecond, func(t time.Time) tea.Msg { return animationMsg(t) })
}

func (m DashboardModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	var cmds []tea.Cmd
	switch msg := msg.(type) {
	case tea.KeyMsg:
		m.notice = ""
		if handled, cmd := m.handleKey(msg); handled {
			m.refreshViews()
			return m, cmd
		}
	case tea.MouseMsg:
		var cmd tea.Cmd
		if m.picker != nil {
			cmd = m.pickerMouse(msg)
		} else {
			m.handleMouse(msg)
		}
		m.refreshViews()
		return m, cmd
	case tea.WindowSizeMsg:
		m.width, m.height = max(1, msg.Width), max(1, msg.Height)
		m.isLoaded = true
	case tickMsg:
		if m.fetching {
			return m, tick()
		}
		m.fetching = true
		return m, tea.Batch(m.pollStatus(), tick())
	case animationMsg:
		if m.hasActivity() {
			m.frame = (m.frame + 1) % 4
		}
		return m, animationTick()
	case statusResponseMsg:
		m.agents, m.flow, m.worktrees = msg.Agents, msg.Flow, msg.Worktrees
		m.mergeStatusLists(msg)
		m.activeLeaderID, m.activeLeaderModel = msg.ActiveLeaderID, msg.ActiveLeaderModel
		m.totalTokens, m.maxTokens, m.reservedTokens = msg.TotalTokens, msg.MaxTokens, msg.ReservedTokens
		m.unverifiedTokens, m.usageKnown = msg.UnverifiedTokens, msg.UsageKnown
		m.circuitTripped, m.kittyConnected, m.planning, m.pendingPlan = msg.CircuitTripped, msg.KittyConnected, msg.Planning, msg.PendingPlan
		m.projectRoot, m.providerUsage, m.queue = msg.ProjectRoot, msg.ProviderUsage, msg.Queue
		if msg.PlanStartedAt != "" && msg.PlanStartedAt != "0001-01-01T00:00:00Z" {
			if t, err := time.Parse(time.RFC3339, msg.PlanStartedAt); err == nil {
				m.planStartedAt = t
			} else {
				m.planStartedAt = time.Time{}
			}
		} else {
			m.planStartedAt = time.Time{}
		}
		m.planDuration = msg.PlanDuration
		m.tokenBreakdown = msg.TokenBreakdown
		m.taskCursor = min(m.taskCursor, max(0, len(m.tasks)-1))
		if m.msgCursor >= len(m.visible()) {
			m.msgCursor = -1
		}
		m.dropFinishedLive()
		m.connected, m.fetching, m.connectionErr = true, false, nil
		if errors.Is(m.err, errResponseTooLarge) {
			m.err = nil
		}
		if m.selectedAgent() == nil && len(m.agents) > 0 {
			m.selectedAgentID = m.agents[0].ID
		}
		if !m.skillsLoaded {
			cmds = append(cmds, preloadSkills(m.hubURL))
		}
		if !m.mcpLoaded {
			cmds = append(cmds, preloadMCP(m.hubURL))
		}
	case streamStartedMsg:
		m.streamEvents = msg.events
		return m, waitStream(msg.events)
	case streamConnectedMsg, streamResyncMsg:
		// Events may have been missed while disconnected, so refetch to correct stale running state.
		m.streamDown = false
		cmds = append(cmds, waitStream(m.streamEvents), m.pollStatus())
	case streamDownMsg:
		m.streamDown = true
		cmds = append(cmds, waitStream(m.streamEvents))
	case streamEventMsg:
		m.applyStream(msg)
		cmds = append(cmds, waitStream(m.streamEvents))
		if msg.Done && !m.fetching {
			m.fetching = true
			cmds = append(cmds, m.pollStatus())
		}
		if !msg.Done {
			if cmd, deferred := m.deferStreamRefresh(); deferred {
				return m, tea.Batch(append(cmds, cmd)...)
			}
		}
	case streamFlushMsg:
		m.flushPending = false
	case statusError:
		m.fetching = false
		if errors.Is(msg.error, errResponseTooLarge) {
			// The hub answered, so it is not offline; say what is wrong instead.
			m.err = msg.error
			break
		}
		m.connected = false
		m.connectionErr = msg.error
	case chatSentMsg:
		m.sending, m.lastDraft, m.err = false, "", nil
		if !m.fetching {
			m.fetching = true
			cmds = append(cmds, m.pollStatus())
		}
	case cachedSkillsMsg:
		m.skillsLoaded = true
		m.cachedSkills = msg
	case cachedMCPMsg:
		m.mcpLoaded = true
		m.cachedMCP = msg
	case skillsMsg:
		m.skillsLoaded = true
		m.cachedSkills = msg
		m.picker = skillPicker(msg)
	case mcpMsg:
		m.mcpLoaded = true
		m.cachedMCP = msg
		m.picker = mcpPicker(msg, "")
	case copiedMsg:
		m.notice = "Copied " + msg.what
	case obsidianSyncMsg:
		m.err = nil
		summary := strings.TrimSpace(msg.Output)
		if idx := strings.Index(summary, "\n"); idx != -1 {
			summary = summary[:idx]
		}
		if summary == "" {
			summary = "Vault notes and tasks synchronized"
		}
		if len(msg.Tasks) > 0 {
			m.notice = fmt.Sprintf("Obsidian synced (%d tasks): %s", len(msg.Tasks), summary)
		} else {
			m.notice = fmt.Sprintf("Obsidian synced: %s", summary)
		}
		if !m.fetching {
			m.fetching = true
			cmds = append(cmds, m.pollStatus())
		}
	case worktreeDiffMsg:
		m.err = nil
		if m.worktreeDiffs == nil {
			m.worktreeDiffs = make(map[string]string)
		}
		m.worktreeDiffs[msg.Path] = msg.Diff
		m.notice = "Worktree diff loaded"
		m.details.GotoTop()
	case actionSuccessMsg:
		m.err = nil
		if m.form != nil && m.form.submitting {
			m.form = nil
		}
		if !m.fetching {
			m.fetching = true
			cmds = append(cmds, m.pollStatus())
		}
	case error:
		m.err = msg
		if m.sending && m.textInput.Value() == "" {
			m.textInput.SetValue(m.lastDraft)
		}
		m.sending = false
		if m.form != nil {
			m.form.submitting = false
		}
	}
	m.ensureTextInput()
	var cmd tea.Cmd
	m.textInput, cmd = m.textInput.Update(msg)
	cmds = append(cmds, cmd)
	m.maybeShowDropdown()
	if !m.sidebarFocused {
		m.viewport, cmd = m.viewport.Update(msg)
		cmds = append(cmds, cmd)
	}
	m.refreshViews()
	return m, tea.Batch(cmds...)
}

func (m DashboardModel) hasActivity() bool {
	if !m.connected {
		return false
	}
	if m.planning {
		return true
	}
	for _, agent := range m.agents {
		if agent.Status == "WORKING" || agent.Status == "PLANNING" {
			return true
		}
	}
	return false
}

func (m *DashboardModel) refreshViews() {
	m.trackUnread()
	if m.cache != nil {
		m.cache.refreshes++
		defer m.cache.recordRefresh(time.Now())
	}
	atBottom := m.viewport.AtBottom()
	m.resize()
	content := m.historyContent()
	m.setHistoryContent(content)
	if atBottom {
		m.viewport.GotoBottom()
	}
	if m.reveal {
		m.revealSelected(content)
	}
	m.setDetailsContent(m.detailsContent())
}

func (m *DashboardModel) ensureTextInput() {
	if len(m.textInput.KeyMap.CharacterBackward.Keys()) == 0 {
		val := m.textInput.Value()
		in := textarea.New()
		in.Placeholder = "Ask or orchestrate... (/help, @agent, #skill)"
		in.Prompt = "❯ "
		in.ShowLineNumbers = false
		in.CharLimit = 8000
		in.SetHeight(1)
		if val != "" {
			in.SetValue(val)
		}
		m.textInput = in
	}
}

func (m *DashboardModel) resize() {
	m.ensureTextInput()
	layout := m.layout()
	m.viewport.Width = max(1, layout.chatWidth-4)
	oldWidth, oldHeight := m.textInput.Width(), m.textInput.Height()
	m.textInput.SetWidth(max(1, layout.chatWidth-4))
	rows := m.inputRows(max(1, layout.chatWidth-4))
	flowHeight := strings.Count(m.flowHeader(), "\n")
	stateHeight := 0
	if m.chatState() != "" {
		stateHeight = 1
	}
	m.textInput.SetHeight(max(1, min(5, rows, layout.bodyHeight-5-flowHeight-stateHeight)))
	if m.textInput.Width() != oldWidth || m.textInput.Height() != oldHeight {
		row, info := m.textInput.Line(), m.textInput.LineInfo()
		m.textInput.SetValue(m.textInput.Value())
		for m.textInput.Line() > row {
			m.textInput.CursorStart()
			m.textInput.CursorUp()
		}
		m.textInput.SetCursor(info.StartColumn + info.ColumnOffset)
	}
	// Populate the textarea viewport before repositioning its cursor after reflow.
	_ = m.textInput.View()
	m.textInput, _ = m.textInput.Update(nil)
	m.viewport.Height = max(0, layout.bodyHeight-2-flowHeight-lipgloss.Height(m.chatFooter(layout)))
	m.details.Width = max(1, layout.agentWidth-4)
	if top, bottom := m.sidebarHeights(layout); bottom > 0 {
		if m.projectView() {
			layout.bodyHeight = bottom
		} else {
			layout.bodyHeight = top
		}
	}
	m.details.Height = max(1, layout.bodyHeight-2-2*m.visibleRows()-2)
	if layout.compact {
		m.details.Height = 1
	}
	if m.rowCount() == 0 {
		m.listStart = 0
		return
	}
	selected := m.cursorIndex()
	if selected < m.listStart {
		m.listStart = selected
	}
	if selected >= m.listStart+m.visibleRows() {
		m.listStart = selected - m.visibleRows() + 1
	}
	m.listStart = max(0, m.listStart)
}

func RunDashboard(hubURL string) error {
	_, err := tea.NewProgram(NewDashboardModel(hubURL), tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	return err
}
