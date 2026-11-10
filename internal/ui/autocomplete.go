package ui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/racconrad/ohagents/internal/hub"
)

// findCurrentToken extracts the token under or immediately preceding the cursor.
func findCurrentToken(text string, pos int) (token string, start, end int) {
	runes := []rune(text)
	if pos < 0 {
		pos = 0
	}
	if pos > len(runes) {
		pos = len(runes)
	}
	start = pos
	for start > 0 && runes[start-1] != ' ' && runes[start-1] != '\t' {
		start--
	}
	end = pos
	for end < len(runes) && runes[end] != ' ' && runes[end] != '\t' {
		end++
	}
	token = string(runes[start:end])
	return token, start, end
}

func agentItems(agents []*hub.AgentState) []pickItem {
	var items []pickItem
	for _, a := range agents {
		lbl := "@" + a.ID
		if a.Name != "" {
			lbl += " (" + a.Name + ")"
		}
		detail := a.App
		if a.Kind != "" {
			detail += " · " + a.Kind
		}
		if a.Role != "" {
			detail += " · " + a.Role
		}
		if a.Summary != "" {
			detail += " · " + a.Summary
		}
		items = append(items, pickItem{label: lbl, detail: detail, value: "@" + a.ID})
	}
	items = append(items, pickItem{label: "@leader", detail: "Active lead orchestrator", value: "@leader"})
	return items
}

func skillTagItems(skills []hub.Skill) []pickItem {
	var items []pickItem
	for _, sk := range skills {
		items = append(items, pickItem{label: "#" + sk.Name, detail: sk.Description, meta: sk.Kind, value: "#" + sk.Name})
	}
	return items
}

func commandAndSkillItems(skills []hub.Skill) []pickItem {
	var items []pickItem
	for _, cmd := range builtInCommands {
		items = append(items, pickItem{label: cmd.name, detail: cmd.description, meta: commandKeys[cmd.name], value: cmd.name})
	}
	for _, sk := range skills {
		items = append(items, pickItem{label: "/" + sk.Name, detail: sk.Description, meta: sk.Kind, value: "/" + sk.Name})
	}
	return items
}

func mcpItemsList(mcpItems []hub.MCPItem) []pickItem {
	var items []pickItem
	for _, it := range mcpItems {
		items = append(items, pickItem{label: "mcp:" + it.Name, detail: it.Description, meta: it.Source, value: "mcp:" + it.Name})
	}
	return items
}

// commandSuggestions returns up to 5 slash commands starting with the given prefix.
func commandSuggestions(prefix string) []string {
	prefix = strings.ToLower(strings.TrimSpace(prefix))
	var out []string
	for _, cmd := range builtInCommands {
		if strings.HasPrefix(cmd.name, prefix) {
			out = append(out, cmd.name)
			if len(out) >= 5 {
				break
			}
		}
	}
	return out
}

func fileItems(rootDir, query string) []pickItem {
	if rootDir == "" {
		rootDir, _ = os.Getwd()
	}
	cleanQuery := strings.TrimPrefix(query, "./")
	dirPart, filePrefix := filepath.Split(cleanQuery)
	targetDir := filepath.Join(rootDir, dirPart)

	entries, err := os.ReadDir(targetDir)
	if err != nil {
		return nil
	}

	var items []pickItem
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(filePrefix, ".") {
			continue // skip hidden files unless explicitly typed
		}
		if name == "node_modules" || name == ".git" || name == "bin" {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(name), strings.ToLower(filePrefix)) {
			continue
		}
		rel := filepath.Join(dirPart, name)
		if entry.IsDir() {
			rel += "/"
			items = append(items, pickItem{label: rel, detail: "directory", value: rel})
		} else {
			items = append(items, pickItem{label: rel, detail: "file", value: rel})
		}
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].label < items[j].label
	})
	return items
}

// filterItems keeps the items that fuzzy-match query, best first.
func filterItems(items []pickItem, query string) []pickItem {
	if query == "" {
		return items
	}
	return (&picker{items: items, filter: query}).visible()
}

type autocompleteDropdown struct {
	active   bool
	items    []pickItem
	selected int
	token    string
	start    int
	end      int
	kind     string
}

// query is what the user typed after the trigger prefix; files are listed, not searched.
func (d *autocompleteDropdown) query() string {
	if d.kind == "complete-file" {
		return ""
	}
	for _, prefix := range []string{"@", "#", "/", "mcp:"} {
		if strings.HasPrefix(d.token, prefix) {
			return strings.TrimPrefix(d.token, prefix)
		}
	}
	return d.token
}

func (d *autocompleteDropdown) next() {
	if len(d.items) == 0 {
		return
	}
	d.selected = (d.selected + 1) % len(d.items)
}

func (d *autocompleteDropdown) prev() {
	if len(d.items) == 0 {
		return
	}
	d.selected--
	if d.selected < 0 {
		d.selected = len(d.items) - 1
	}
}

func (d *autocompleteDropdown) current() (pickItem, bool) {
	if len(d.items) == 0 || d.selected < 0 || d.selected >= len(d.items) {
		return pickItem{}, false
	}
	return d.items[d.selected], true
}

func (m *DashboardModel) triggerAutocomplete() tea.Cmd {
	text := m.textInput.Value()
	info := m.textInput.LineInfo()
	pos := info.StartColumn + info.CharOffset
	if pos > len([]rune(text)) {
		pos = len([]rune(text))
	}
	token, start, end := findCurrentToken(text, pos)
	if token == "" {
		return nil
	}
	m.completeStart = start
	m.completeEnd = end

	var items []pickItem
	var kind string

	switch {
	case strings.HasPrefix(token, "@"):
		items = filterItems(agentItems(m.agents), strings.TrimPrefix(token, "@"))
		kind = "complete-agent"
	case strings.HasPrefix(token, "#"):
		items = filterItems(skillTagItems(m.cachedSkills), strings.TrimPrefix(token, "#"))
		kind = "complete-skill"
	case strings.HasPrefix(token, "/"):
		items = filterItems(commandAndSkillItems(m.cachedSkills), strings.TrimPrefix(token, "/"))
		kind = "complete-cmd"
	case strings.HasPrefix(token, "mcp:"):
		items = filterItems(mcpItemsList(m.cachedMCP), strings.TrimPrefix(token, "mcp:"))
		kind = "complete-mcp"
	case strings.HasPrefix(token, "./") || strings.Contains(token, "/"):
		items = fileItems(m.projectRoot, token)
		kind = "complete-file"
	default:
		items = filterItems(agentItems(m.agents), token)
		if len(items) == 0 {
			items = filterItems(commandAndSkillItems(m.cachedSkills), token)
		}
		kind = "complete-agent"
	}

	if len(items) == 0 {
		m.completeStart = -1
		m.completeEnd = -1
		m.dropdown = nil
		return nil
	}

	if len(items) == 1 {
		val := items[0].value
		if kind == "complete-file" {
			if !strings.HasSuffix(val, "/") {
				if isImageFile(val) {
					val = "[imagen: " + val + "] "
				} else {
					val = "[archivo: " + val + "] "
				}
			}
		} else if !strings.HasSuffix(val, "/") && !strings.HasSuffix(val, " ") {
			val += " "
		}
		m.applyCompletion(val)
		m.dropdown = nil
		return nil
	}

	m.dropdown = &autocompleteDropdown{
		active:   true,
		items:    items,
		selected: 0,
		token:    token,
		start:    start,
		end:      end,
		kind:     kind,
	}
	return nil
}

func (m *DashboardModel) maybeShowDropdown() {
	if m.sidebarFocused || m.inputMode != "" {
		m.dropdown = nil
		return
	}
	text := m.textInput.Value()
	if text == "" {
		m.dropdown = nil
		m.completeStart = -1
		m.completeEnd = -1
		return
	}
	info := m.textInput.LineInfo()
	pos := info.StartColumn + info.CharOffset
	runes := []rune(text)
	if pos > len(runes) {
		pos = len(runes)
	}
	token, start, end := findCurrentToken(text, pos)
	if token == "" {
		m.dropdown = nil
		m.completeStart = -1
		m.completeEnd = -1
		return
	}
	if !strings.HasPrefix(token, "@") && !strings.HasPrefix(token, "#") &&
		!strings.HasPrefix(token, "/") && !strings.HasPrefix(token, "./") &&
		!strings.HasPrefix(token, "mcp:") {
		m.dropdown = nil
		return
	}
	m.completeStart = start
	m.completeEnd = end

	var items []pickItem
	var kind string
	switch {
	case strings.HasPrefix(token, "@"):
		items = filterItems(agentItems(m.agents), strings.TrimPrefix(token, "@"))
		kind = "complete-agent"
	case strings.HasPrefix(token, "#"):
		items = filterItems(skillTagItems(m.cachedSkills), strings.TrimPrefix(token, "#"))
		kind = "complete-skill"
	case strings.HasPrefix(token, "/"):
		items = filterItems(commandAndSkillItems(m.cachedSkills), strings.TrimPrefix(token, "/"))
		kind = "complete-cmd"
	case strings.HasPrefix(token, "mcp:"):
		items = filterItems(mcpItemsList(m.cachedMCP), strings.TrimPrefix(token, "mcp:"))
		kind = "complete-mcp"
	case strings.HasPrefix(token, "./") || strings.Contains(token, "/"):
		items = fileItems(m.projectRoot, token)
		kind = "complete-file"
	}

	if len(items) == 0 {
		m.dropdown = nil
		return
	}
	selected := 0
	if m.dropdown != nil && m.dropdown.token == token {
		selected = min(m.dropdown.selected, len(items)-1)
	}
	m.dropdown = &autocompleteDropdown{
		active:   true,
		items:    items,
		selected: selected,
		token:    token,
		start:    start,
		end:      end,
		kind:     kind,
	}
}

func (m *DashboardModel) refreshDropdown() {
	if m.dropdown == nil || !m.dropdown.active {
		return
	}
	text := m.textInput.Value()
	info := m.textInput.LineInfo()
	pos := info.StartColumn + info.CharOffset
	if pos > len([]rune(text)) {
		pos = len([]rune(text))
	}
	token, start, end := findCurrentToken(text, pos)
	if token == "" {
		m.dropdown = nil
		m.completeStart = -1
		m.completeEnd = -1
		return
	}
	m.completeStart = start
	m.completeEnd = end

	var items []pickItem
	var kind string
	switch {
	case strings.HasPrefix(token, "@"):
		items = filterItems(agentItems(m.agents), strings.TrimPrefix(token, "@"))
		kind = "complete-agent"
	case strings.HasPrefix(token, "#"):
		items = filterItems(skillTagItems(m.cachedSkills), strings.TrimPrefix(token, "#"))
		kind = "complete-skill"
	case strings.HasPrefix(token, "/"):
		items = filterItems(commandAndSkillItems(m.cachedSkills), strings.TrimPrefix(token, "/"))
		kind = "complete-cmd"
	case strings.HasPrefix(token, "mcp:"):
		items = filterItems(mcpItemsList(m.cachedMCP), strings.TrimPrefix(token, "mcp:"))
		kind = "complete-mcp"
	case strings.HasPrefix(token, "./") || strings.Contains(token, "/"):
		items = fileItems(m.projectRoot, token)
		kind = "complete-file"
	default:
		items = filterItems(agentItems(m.agents), token)
		if len(items) == 0 {
			items = filterItems(commandAndSkillItems(m.cachedSkills), token)
		}
		kind = "complete-agent"
	}

	if len(items) == 0 {
		m.dropdown = nil
		return
	}
	m.dropdown.items = items
	m.dropdown.kind = kind
	m.dropdown.token = token
	m.dropdown.start = start
	m.dropdown.end = end
	if m.dropdown.selected >= len(items) {
		m.dropdown.selected = 0
	}
}
