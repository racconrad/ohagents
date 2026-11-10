package ui

import (
	"net/http"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
)

func TestCleanUIFileFeedback(t *testing.T) {
	// 1. File formatting for images and files
	msgImage := formatSentFiles("assets/logo.png")
	if !strings.HasPrefix(msgImage, "[imagen: assets/logo.png]") {
		t.Fatalf("expected [imagen: ...], got: %s", msgImage)
	}

	msgFile := formatSentFiles("main.go and some notes")
	if !strings.HasPrefix(msgFile, "[archivo: main.go]") {
		t.Fatalf("expected [archivo: ...], got: %s", msgFile)
	}

	// Existing badges remain untouched
	msgPreserved := formatSentFiles("[imagen: test.png]")
	if msgPreserved != "[imagen: test.png]" {
		t.Fatalf("existing tag altered: %s", msgPreserved)
	}

	// Markdown rendering formats badges with icons
	rendered := renderMarkdown("Here is [imagen: cat.png] and [archivo: config.yaml]", 80, "")
	if !strings.Contains(rendered, "󰋩 [imagen:") || !strings.Contains(rendered, "󰈔 [archivo:") {
		t.Fatalf("markdown missing file/image icons: %s", rendered)
	}
}

func TestCleanUICommandSuggestionsAndAutocomplete(t *testing.T) {
	// 2. Command suggestions
	suggestions := commandSuggestions("/h")
	foundHelp, foundHistory := false, false
	for _, s := range suggestions {
		if s == "/help" {
			foundHelp = true
		}
		if s == "/history" {
			foundHistory = true
		}
	}
	if !foundHelp || !foundHistory {
		t.Fatalf("commandSuggestions(/h) missing expected commands: %+v", suggestions)
	}

	// Autocomplete single match directly completes
	m := operationalDashboard()
	m.textInput.SetValue("/transc")
	m.textInput.CursorEnd()
	m.triggerAutocomplete()
	if !strings.HasPrefix(m.textInput.Value(), "/transcript") {
		t.Fatalf("expected /transcript completed, got: %s", m.textInput.Value())
	}
}

func TestCleanUIBottomIndicatorsClean(t *testing.T) {
	// 3. Removed bottom cluttered bar in chatPanel
	m := operationalDashboard()
	panel := m.chatPanel(m.layout())
	if strings.Contains(panel, "Enter send │ Esc clear │ @agent") {
		t.Fatalf("cluttered bottom indicator bar found in chat panel: %s", panel)
	}

	// Dynamic suggestions appear when typing /
	m.textInput.SetValue("/he")
	m.refreshViews()
	panelWithSug := m.chatPanel(m.layout())
	if !strings.Contains(panelWithSug, "/help") {
		t.Fatalf("expected inline /help suggestion when typing /he: %s", panelWithSug)
	}
}

func TestCleanUIMascotCompanion(t *testing.T) {
	// 4. Companion mascot reacts to idle, working, and offline states with 2D ASCII cat
	idle := companionBadge(0, false, true, false)
	if !strings.Contains(idle, `/\_/\`) || !strings.Contains(idle, "purring") {
		t.Fatalf("unexpected idle mascot: %s", idle)
	}

	working := companionBadge(0, true, true, false)
	if !strings.Contains(working, `/\_/\`) || !strings.Contains(working, "hacking") {
		t.Fatalf("unexpected working mascot: %s", working)
	}

	offline := companionBadge(0, false, false, false)
	if !strings.Contains(offline, `/\_/\`) || !strings.Contains(offline, "napping") {
		t.Fatalf("unexpected offline mascot: %s", offline)
	}
}

func TestCleanUIHelpOverlay(t *testing.T) {
	// 5. /help opens overlay modal with commands and shortcuts
	m := operationalDashboard()
	installActionTransport(t, func(*http.Request) {})

	m.textInput.SetValue("/help")
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.picker == nil || m.picker.kind != "help" {
		t.Fatalf("expected help picker overlay opened, got: %+v", m.picker)
	}

	foundTab, foundPanic := false, false
	for _, item := range m.picker.items {
		if strings.Contains(item.label, "Tab") {
			foundTab = true
		}
		if item.label == "/panic" {
			foundPanic = true
		}
	}
	if !foundTab || !foundPanic {
		t.Fatalf("help overlay missing expected items: %+v", m.picker.items)
	}
}

func TestCleanUICopyPicker(t *testing.T) {
	// 6. /copy select opens picker modal for message selection
	m := operationalDashboard()
	m.chatHistory = []hub.ChatMessage{
		{Sender: "user", Text: "Hello assistant"},
		{AgentID: "lead", Text: "Here is the plan"},
	}

	m.textInput.SetValue("/copy select")
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.picker == nil || m.picker.kind != "copy" {
		t.Fatalf("expected copy picker opened, got: %+v", m.picker)
	}

	view := m.picker.frame(70, 20).panel
	if !strings.Contains(view, "Here is the plan") || !strings.Contains(view, "[Full Transcript]") {
		t.Fatalf("copy picker missing message preview or transcript: %s", view)
	}
}

func TestCleanUIClearScreen(t *testing.T) {
	m := operationalDashboard()
	installActionTransport(t, func(*http.Request) {})
	m.chatHistory = []hub.ChatMessage{
		{Sender: "user", Text: "Hello assistant"},
		{AgentID: "lead", Text: "Old conversation"},
	}
	m.viewport.SetContent("Old conversation")

	// 1. /clear-ui slash command
	m.textInput.SetValue("/clear-ui")
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.chatHistory) != 0 || strings.Contains(m.viewport.View(), "Old conversation") || m.notice != "UI and session cleared" {
		t.Fatalf("expected cleared history on /clear-ui: chatLen=%d view=%q notice=%q", len(m.chatHistory), m.viewport.View(), m.notice)
	}

	// 2. Ctrl+L keyboard shortcut
	m.chatHistory = []hub.ChatMessage{{Sender: "user", Text: "Another msg"}}
	m.viewport.SetContent("Another msg")
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyCtrlL})
	if len(m.chatHistory) != 0 || strings.Contains(m.viewport.View(), "Another msg") || m.notice != "UI and session cleared" {
		t.Fatalf("expected cleared history on Ctrl+L: chatLen=%d view=%q notice=%q", len(m.chatHistory), m.viewport.View(), m.notice)
	}
}

func TestCleanUISkillTagAutocomplete(t *testing.T) {
	m := operationalDashboard()
	m.cachedSkills = []hub.Skill{
		{Name: "archify", Description: "Architecture diagrams", Kind: "skill"},
		{Name: "codegraph", Description: "Code graph explorer", Kind: "skill"},
	}

	m.textInput.SetValue("#arch")
	m.textInput.CursorEnd()
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyTab})

	if !strings.HasPrefix(m.textInput.Value(), "#archify ") {
		t.Fatalf("expected #archify completed with space, got: %q", m.textInput.Value())
	}
}

func TestSidebarWorktreesAndFasesViews(t *testing.T) {
	m := operationalDashboard()
	installActionTransport(t, func(*http.Request) {})

	m.worktrees = []hub.WorktreeInfo{
		{Path: "/home/randly/projects/kitty-agents", Branch: "main", Active: false},
		{Path: "/home/randly/projects/kitty-agents/wt-feature", Branch: "feature-ui", Active: true, Agents: []string{"Pixel"}},
	}
	m.flow = []hub.FlowStep{
		{ID: "step-1", Status: "completed", Agent: "Scout", Task: "Inspect repository"},
		{ID: "step-2", Status: "running", Agent: "Pixel", Task: "Refactor UI"},
	}

	// 1. Switch to /worktrees
	m.textInput.SetValue("/worktrees")
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.sidebarView != viewWorktrees {
		t.Fatalf("expected sidebarView == viewWorktrees, got %v", m.sidebarView)
	}
	lines := m.worktreeLines(120)
	worktreeText := strings.Join(lines, "\n")
	if !strings.Contains(worktreeText, "main") || !strings.Contains(worktreeText, "feature-ui") {
		t.Fatalf("worktree lines missing branches: %s", worktreeText)
	}

	// 2. Switch to /fases
	m.textInput.SetValue("/fases")
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.sidebarView != viewFlow {
		t.Fatalf("expected sidebarView == viewFlow, got %v", m.sidebarView)
	}
	flowText := strings.Join(m.flowLines(120), "\n")
	if !strings.Contains(flowText, "Inspect repository") || !strings.Contains(flowText, "Refactor UI") {
		t.Fatalf("flow lines missing steps: %s", flowText)
	}
}

func TestTypingIndicatorDisappearsWhenPlanProposed(t *testing.T) {
	m := NewDashboardModel("")
	m.connected = true
	m.activeLeaderID = "codex"
	m.planning = true
	m.pendingPlan = true
	m.agents = []*hub.AgentState{
		{ID: "codex", Name: "Forge", Status: "WORKING"},
	}
	lines := m.typingLines()
	if lines != "" {
		t.Fatalf("expected typingLines to be empty when pendingPlan is true even if agent is working, got: %q", lines)
	}
}

func TestDropdownAppearsOnTypingPrefixAndTabSelects(t *testing.T) {
	m := NewDashboardModel("")
	m.connected = true
	m.agents = []*hub.AgentState{
		{ID: "scout", Name: "Scout"},
		{ID: "forge", Name: "Forge"},
	}
	m.cachedSkills = []hub.Skill{
		{Name: "codegraph", Description: "code graph"},
	}

	// Type @ -> dropdown appears
	m.textInput.SetValue("@")
	m.maybeShowDropdown()
	if m.dropdown == nil || !m.dropdown.active {
		t.Fatal("expected active dropdown when typing @")
	}

	// Press Tab -> dropdown selects the first agent
	next, _ := m.handleKey(tea.KeyMsg{Type: tea.KeyTab})
	if !next {
		t.Fatal("expected Tab to be handled by dropdown")
	}
	if !strings.HasPrefix(m.textInput.Value(), "@scout") {
		t.Fatalf("expected @scout inserted, got: %q", m.textInput.Value())
	}
	if m.dropdown != nil {
		t.Fatal("expected dropdown dismissed after Tab completion")
	}
}

func TestUsageTabDisplaysTokenBreakdownByModelAndSkill(t *testing.T) {
	m := NewDashboardModel("")
	m.connected = true
	m.sidebarView = viewUsage
	m.totalTokens = 1500000
	m.tokenBreakdown = TokenBreakdown{
		ByModel:          map[string]int64{"gemini-3.8-flash-high": 1000000, "claude-3-7-sonnet": 500000},
		BySkill:          map[string]int64{"codegraph": 300000},
		PromptTokens:     1200000,
		CompletionTokens: 300000,
	}

	lines := m.usageLines(60)
	text := strings.Join(lines, "\n")
	if !strings.Contains(text, "gemini-3.8-flash") || !strings.Contains(text, "1M") {
		t.Fatalf("expected gemini model tokens in usage view, got: %s", text)
	}
	if !strings.Contains(text, "#codegraph") || !strings.Contains(text, "300k") {
		t.Fatalf("expected skill tokens in usage view, got: %s", text)
	}
	if !strings.Contains(text, "Prompt Base / Entrada") || !strings.Contains(text, "Salida / Respuestas") {
		t.Fatalf("expected prompt vs completion breakdown, got: %s", text)
	}
}

func TestExecutionTimeIndicatorInHeader(t *testing.T) {
	m := NewDashboardModel("")
	m.connected = true
	m.isLoaded = true
	m.width = 100
	m.height = 30
	m.planDuration = "1m 15s"

	view := m.View()
	if !strings.Contains(view, "1m 15s") {
		t.Fatalf("expected execution duration in view header, got: %s", view)
	}
}



