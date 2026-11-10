package ui

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/hub"
	"github.com/racconrad/ohagents/internal/obsidian"
)

func press(m DashboardModel, msg tea.KeyMsg) (DashboardModel, tea.Cmd) {
	next, cmd := m.Update(msg)
	return next.(DashboardModel), cmd
}

func typeText(m DashboardModel, text string) DashboardModel {
	for _, r := range text {
		m, _ = press(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	return m
}

func TestMarkdownTableCodeAndLinks(t *testing.T) {
	text := "# Title\n**bold** and `code`\n- item\n\n| name | role |\n|---|---|\n| codex | worker |\n\n```\nx := 1\n```\nsee internal/ui/render.go:12 and https://example.com/a/b.go"
	out := ansi.Strip(renderMarkdown(text, 60, "/repo"))
	for _, want := range []string{"Title", "bold and code", "• item", "┌", "│ codex", "└", "x := 1", "internal/ui/render.go:12"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if strings.Contains(out, "|---") || strings.Contains(out, "```") {
		t.Errorf("markdown syntax leaked:\n%s", out)
	}
	for _, line := range strings.Split(out, "\n") {
		if lipgloss.Width(line) > 60 {
			t.Errorf("line wider than the pane: %q", line)
		}
	}
}

func TestFileLinksAreHyperlinksOnlyWithColor(t *testing.T) {
	previous := lipgloss.ColorProfile()
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })
	lipgloss.SetColorProfile(termenv.TrueColor)
	out := renderMarkdown("edit internal/ui/render.go:12 or https://x.io/a/b.go", 80, "/repo")
	if !strings.Contains(out, "file:///repo/internal/ui/render.go") {
		t.Fatalf("file link missing: %q", out)
	}
	if strings.Contains(out, "file:///repo/a/b.go") || strings.Count(out, "file://") != 1 {
		t.Fatalf("URL fragment was linked as a file: %q", out)
	}
	if wrapped := ansi.Wrap(out, 20, ""); !strings.Contains(wrapped, "file:///repo/internal/ui/render.go") {
		t.Fatalf("wrapping broke the link: %q", wrapped)
	}
	lipgloss.SetColorProfile(termenv.Ascii)
	if strings.Contains(renderMarkdown("internal/ui/render.go", 80, "/repo"), "\x1b") {
		t.Fatal("plain output must carry no escape sequences")
	}
}

func TestMarkdownLinksFormattedCleanly(t *testing.T) {
	previous := lipgloss.ColorProfile()
	t.Cleanup(func() { lipgloss.SetColorProfile(previous) })
	lipgloss.SetColorProfile(termenv.TrueColor)

	text := "Please review [entrypoint](cmd/kagents/main.go#L1-L25) and [reference](https://example.com/doc)."
	rendered := renderMarkdown(text, 80, "/project")

	if strings.Contains(rendered, "[entrypoint](") || strings.Contains(rendered, "[reference](") {
		t.Fatalf("markdown link brackets leaked unformatted: %q", rendered)
	}
	if !strings.Contains(rendered, "file:///project/cmd/kagents/main.go#L1-L25") {
		t.Fatalf("file hyperlink missing in output: %q", rendered)
	}
	if !strings.Contains(rendered, "https://example.com/doc") {
		t.Fatalf("web hyperlink missing in output: %q", rendered)
	}
}

func TestMarkdownTablePreservation(t *testing.T) {
	text := "| Icon | Meaning | Target |\n|---|---|---|\n| 󰄬 | Success | [render.go](internal/ui/render.go) |\n| 󰀦 | Warning | [warn.go](internal/ui/warn.go) |"
	rendered := renderMarkdown(text, 60, "/project")

	if strings.Contains(rendered, "[render.go](") {
		t.Fatalf("table cell contained raw markdown link syntax: %s", rendered)
	}
	for _, want := range []string{"┌", "┬", "┐", "├", "┼", "┤", "└", "┴", "┘"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("table missing border character %q:\n%s", want, rendered)
		}
	}
}

func TestLeaderPickerBlocksUnavailableProviders(t *testing.T) {
	m := operationalDashboard()
	m.agents[2].Connection = "unavailable"
	m.agents[2].Priority = 1
	m.leaderPicker()
	var blocked, fine int
	for _, item := range m.picker.items {
		if item.disabled {
			blocked++
		} else {
			fine++
		}
	}
	if blocked != 1 || fine != 2 || !strings.Contains(m.picker.items[2].detail, "unavailable") {
		t.Fatalf("availability not reflected: %+v", m.picker.items)
	}
	m.picker.cursor = 2
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.picker == nil {
		t.Fatal("picked an unavailable provider")
	}
}

func TestModelPickerSwitchesLeaderModel(t *testing.T) {
	m := operationalDashboard()
	m.agents[0].AvailableModels = []string{"haiku", "sonnet", "opus"}
	m.agents[0].Model = "sonnet"
	m.agents[0].Catalog = []config.ModelConfig{{ID: "opus", Tier: "high", InputCostPerMillion: 15, OutputCostPerMillion: 75}}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyF3})
	m = next.(DashboardModel)
	if m.picker == nil || m.picker.cursor != 1 || !strings.Contains(m.picker.frame(70, 20).panel, "$15.00 in") {
		t.Fatalf("model picker not showing current model and price: %+v", m.picker)
	}
	var payload map[string]string
	var endpoint string
	installActionTransport(t, func(r *http.Request) { endpoint = r.URL.Path; _ = json.NewDecoder(r.Body).Decode(&payload) })
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyDown})
	m, cmd := press(m, tea.KeyMsg{Type: tea.KeyEnter})
	_ = cmd()
	if endpoint != "/leader/switch" || payload["model"] != "opus" || m.picker != nil {
		t.Fatalf("wrong switch: %s %v", endpoint, payload)
	}
}

func TestAddAgentFormSubmitsFullDefinition(t *testing.T) {
	m := operationalDashboard()
	m.sidebarFocused = true
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if m.form == nil {
		t.Fatal("form did not open")
	}
	m = typeText(m, "rev")                          // id
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter}) // name
	m = typeText(m, "Scout")
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter}) // title
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter}) // provider
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyRight}) // claude
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter}) // type
	m = typeText(m, "reviewer")
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter}) // role
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter}) // order
	m = typeText(m, "2")
	for i := 0; i < 6; i++ { // icon, model, profile, role, summary, tasks
		m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	}
	var payload map[string]any
	installActionTransport(t, func(r *http.Request) { _ = json.NewDecoder(r.Body).Decode(&payload) })
	m, cmd := press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || !m.form.submitting {
		t.Fatalf("form did not submit: err=%v", m.err)
	}
	_ = cmd()
	if payload["id"] != "rev" || payload["name"] != "Scout" || payload["app"] != "claude" || payload["kind"] != "reviewer" || payload["priority"] != float64(2) {
		t.Fatalf("definition lost: %v", payload)
	}
	next, _ := m.Update(actionSuccessMsg{})
	if next.(DashboardModel).form != nil {
		t.Fatal("form stayed open after success")
	}
}

func TestFormRejectsMissingNameAndBadOrder(t *testing.T) {
	f := newAgentForm()
	if _, err := f.payload(); err == nil {
		t.Fatal("empty name accepted")
	}
	f.fields[0].input.SetValue("x")
	f.fields[6].input.SetValue("first")
	if _, err := f.payload(); err == nil {
		t.Fatal("non-numeric order accepted")
	}
}

func TestSidebarViewsListTasksAndUsage(t *testing.T) {
	m := operationalDashboard()
	m.sidebarFocused = true
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'2'}})
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "Fix the auth parser") || !strings.Contains(view, "→ codex") {
		t.Fatalf("task list missing:\n%s", view)
	}
	if !strings.Contains(m.detailsContent(), "Checking parser inputs") {
		t.Fatal("task details missing live output")
	}
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'3'}})
	usage := m.usageDetails()
	for _, want := range []string{"codex", "ready", "120/75000", "Session"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage missing %q:\n%s", want, usage)
		}
	}
}

func TestActiveFolderIsAlwaysVisible(t *testing.T) {
	m := operationalDashboard()
	m.projectRoot, m.localRoot = "/work/project", "/work/project"
	if !strings.Contains(m.View(), "/work/project") {
		t.Fatal("active folder hidden")
	}
	m.localRoot = "/elsewhere"
	if !strings.Contains(ansi.Strip(m.View()), "hub runs here") {
		t.Fatal("folder mismatch not flagged")
	}
}

func TestCopyUsesSelectedMessageAndTranscript(t *testing.T) {
	var copied string
	previous := writeClipboard
	writeClipboard = func(text string) error { copied = text; return nil }
	t.Cleanup(func() { writeClipboard = previous })
	m := operationalDashboard()
	m, cmd := press(m, tea.KeyMsg{Type: tea.KeyCtrlY})
	if msg := cmd(); msg != (copiedMsg{"message"}) || copied != "I will inspect the parser and its tests." {
		t.Fatalf("last reply not copied: %q", copied)
	}
	m.moveMessage(-1)
	m.moveMessage(-1)
	m, cmd = press(m, tea.KeyMsg{Type: tea.KeyCtrlY})
	cmd()
	if copied != "Fix the auth parser" {
		t.Fatalf("selected message not copied: %q", copied)
	}
	_, cmd = press(m, tea.KeyMsg{Type: tea.KeyCtrlT})
	cmd()
	if !strings.Contains(copied, "**You**") || !strings.Contains(copied, "I will inspect") {
		t.Fatalf("transcript incomplete: %q", copied)
	}
}

func TestTypingIndicatorShowsWhileWorking(t *testing.T) {
	m := operationalDashboard()
	if !strings.Contains(ansi.Strip(m.historyContent()), "codex is typing") {
		t.Fatal("working agent has no typing indicator")
	}
	m.agents[1].Status = "IDLE"
	if strings.Contains(ansi.Strip(m.historyContent()), "is typing") {
		t.Fatal("idle agents must not type")
	}
}

func TestSlashDoesNotOpenSkillsAndCommandOpensPalette(t *testing.T) {
	m := operationalDashboard()
	installActionTransport(t, func(*http.Request) {})

	// Pressing '/' should type '/' in input and NOT trigger skills
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'/'}})
	if m.picker != nil {
		t.Fatal("pressing slash must not open skills palette")
	}
	if m.textInput.Value() != "/" {
		t.Fatalf("slash should be typed into input, got %q", m.textInput.Value())
	}

	// Executing command '/skills' opens the skill palette
	m.textInput.SetValue("/skills")
	var cmd tea.Cmd
	m, cmd = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("/skills did not request skills")
	}
	next, _ := m.Update(skillsMsg{{Name: "brainstorming", Kind: "skill", Description: "ideas"}, {Name: "caveman", Kind: "plugin"}})
	m = next.(DashboardModel)
	m = typeText(m, "brain")
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.textInput.Value() != "/brainstorming " || m.picker != nil {
		t.Fatalf("skill not inserted: %q", m.textInput.Value())
	}

	// Executing single-word command 'skills' also opens the skill palette
	m = operationalDashboard()
	m.textInput.SetValue("skills")
	m, cmd = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("single word 'skills' did not request skills")
	}
}

func TestLettersTypedInChatDoNotScrollConversation(t *testing.T) {
	m := operationalDashboard()
	for i := 0; i < 80; i++ {
		m.chatHistory = append(m.chatHistory, hub.ChatMessage{Kind: "chat", Text: "line"})
	}
	m.refreshViews()
	m.viewport.GotoBottom()
	offset := m.viewport.YOffset
	m = typeText(m, "ubfd jk")
	if m.viewport.YOffset != offset {
		t.Fatal("typing moved the conversation")
	}
}

func TestSingleWordCommandsAndNormalChat(t *testing.T) {
	m := operationalDashboard()
	installActionTransport(t, func(*http.Request) {})

	// "help" as single word executes command (shows notice)
	m.textInput.SetValue("help")
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if !strings.Contains(m.notice, "Commands:") {
		t.Fatalf("single word 'help' did not show commands notice: %q", m.notice)
	}

	// "tasks" as single word switches sidebar view to 1
	m.textInput.SetValue("tasks")
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.sidebarView != 1 {
		t.Fatalf("single word 'tasks' did not switch view to 1, got %d", m.sidebarView)
	}

	// "hola" as single word is not a command, so it gets sent as a chat message
	m.textInput.SetValue("hola")
	m, cmd := press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil || !m.sending {
		t.Fatal("normal word 'hola' should be sent as chat message")
	}
}

func assertQuit(t *testing.T, cmd tea.Cmd) {
	t.Helper()
	if cmd == nil {
		t.Fatal("expected quit command, got nil")
	}
	msg := cmd()
	if _, ok := msg.(tea.QuitMsg); !ok {
		t.Fatalf("expected tea.QuitMsg, got %T (%v)", msg, msg)
	}
}

func TestInitAndPreloadDoNotOpenSkillsPicker(t *testing.T) {
	m := NewDashboardModel("http://hub.test")
	if m.picker != nil {
		t.Fatal("new dashboard must not open picker")
	}

	// Preload messages must populate cache without opening any picker
	next, _ := m.Update(cachedSkillsMsg{{Name: "test-skill", Kind: "skill"}})
	m = next.(DashboardModel)
	if m.picker != nil {
		t.Fatal("cachedSkillsMsg must not open skills picker")
	}
	if len(m.cachedSkills) != 1 || m.cachedSkills[0].Name != "test-skill" {
		t.Fatalf("cachedSkills not populated: %+v", m.cachedSkills)
	}

	next, _ = m.Update(cachedMCPMsg{{Name: "test-tool"}})
	m = next.(DashboardModel)
	if m.picker != nil {
		t.Fatal("cachedMCPMsg must not open picker")
	}
	if len(m.cachedMCP) != 1 || m.cachedMCP[0].Name != "test-tool" {
		t.Fatalf("cachedMCP not populated: %+v", m.cachedMCP)
	}
}

func TestCtrlCQuitsFromAnyState(t *testing.T) {
	ctrlC := tea.KeyMsg{Type: tea.KeyCtrlC}

	// 1. Normal state with empty text
	m := operationalDashboard()
	_, cmd := press(m, ctrlC)
	assertQuit(t, cmd)

	// 2. Normal state with text typed
	m = operationalDashboard()
	m.textInput.SetValue("some draft text")
	_, cmd = press(m, ctrlC)
	assertQuit(t, cmd)

	// 3. Sidebar focused
	m = operationalDashboard()
	m.sidebarFocused = true
	_, cmd = press(m, ctrlC)
	assertQuit(t, cmd)

	// 4. Modal picker open
	m = operationalDashboard()
	m.picker = skillPicker([]hub.Skill{{Name: "s1"}})
	_, cmd = press(m, ctrlC)
	assertQuit(t, cmd)

	// 5. Form open
	m = operationalDashboard()
	m.form = newAgentForm()
	_, cmd = press(m, ctrlC)
	assertQuit(t, cmd)

	// 6. Confirmation prompt active
	m = operationalDashboard()
	m.cancelTaskID = "task-123"
	_, cmd = press(m, ctrlC)
	assertQuit(t, cmd)

	// 7. Input mode active
	m = operationalDashboard()
	m.inputMode = "model"
	_, cmd = press(m, ctrlC)
	assertQuit(t, cmd)
}

func TestSkillsAndMCPCommandsOpenPalettes(t *testing.T) {
	installActionTransport(t, func(*http.Request) {})

	// /skills command
	m := operationalDashboard()
	m.textInput.SetValue("/skills")
	m, cmd := press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("/skills did not produce command")
	}
	next, _ := m.Update(skillsMsg{{Name: "skill-a", Kind: "skill", Description: "desc"}})
	m = next.(DashboardModel)
	if m.picker == nil || m.picker.kind != "skill" {
		t.Fatalf("skillsMsg did not open skill picker: %+v", m.picker)
	}

	// /mcp command
	m = operationalDashboard()
	m.textInput.SetValue("/mcp")
	m, cmd = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("/mcp did not produce command")
	}
	next, _ = m.Update(mcpMsg{{Name: "mcp-server-1"}})
	m = next.(DashboardModel)
	if m.picker == nil || m.picker.kind != "complete-mcp" {
		t.Fatalf("mcpMsg did not open mcp picker: %+v", m.picker)
	}
}

func TestObsidianSyncCommandAndFeedback(t *testing.T) {
	installActionTransport(t, func(r *http.Request) {})

	// 1. /obsidian sync executes sync command and updates notice/state
	m := operationalDashboard()
	m.textInput.SetValue("/obsidian sync")
	m, cmd := press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("/obsidian sync did not produce a command")
	}
	if !strings.Contains(m.notice, "Synchronizing Obsidian") {
		t.Errorf("expected synchronizing notice, got: %q", m.notice)
	}

	// 2. obsidianSyncMsg updates session notice with task count and output
	syncMsg := obsidianSyncMsg{
		Output: "synced kitty-agents -> Projects/Kitty Agents (documentos editables y tabla de memorias)",
		Tasks:  []obsidian.TaskItem{{ID: "WP-01", Title: "Test task"}},
	}
	next, followCmd := m.Update(syncMsg)
	m = next.(DashboardModel)
	if !strings.Contains(m.notice, "Obsidian synced (1 tasks)") || !strings.Contains(m.notice, "synced kitty-agents") {
		t.Errorf("unexpected notice after syncMsg: %q", m.notice)
	}
	if followCmd == nil {
		t.Error("expected follow-up status refresh command after obsidian sync")
	}

	// 3. /obsidian tasks switches sidebar view
	m.textInput.SetValue("/obsidian tasks")
	m, _ = press(m, tea.KeyMsg{Type: tea.KeyEnter})
	if m.sidebarView != viewTasks {
		t.Errorf("expected viewTasks (%d), got %d", viewTasks, m.sidebarView)
	}

	// 4. Autocomplete suggests /obsidian
	suggestions := commandSuggestions("/obs")
	found := false
	for _, s := range suggestions {
		if s == "/obsidian" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected /obsidian in command suggestions, got: %v", suggestions)
	}
}
