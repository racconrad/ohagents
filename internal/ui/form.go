package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

// FormatPathBadge formats a target file/image path into [imagen: <path>] or [archivo: <path>].
func FormatPathBadge(target string) string {
	clean := strings.TrimSpace(target)
	if strings.HasPrefix(clean, "[imagen:") || strings.HasPrefix(clean, "[archivo:") ||
		strings.HasPrefix(clean, "[image:") || strings.HasPrefix(clean, "[file:") {
		return clean
	}
	if IsImagePath(clean) {
		return fmt.Sprintf("[imagen: %s]", clean)
	}
	return fmt.Sprintf("[archivo: %s]", clean)
}

// IsImagePath checks if a path points to an image file.
func IsImagePath(path string) bool {
	clean := strings.Trim(strings.TrimSpace(path), `"'`)
	ext := strings.ToLower(filepath.Ext(strings.TrimSuffix(clean, "/")))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico", ".tiff", ".avif":
		return true
	}
	return false
}

// LooksLikeFilePath checks if a token or path string has a file extension or path separators.
func LooksLikeFilePath(path string) bool {
	clean := strings.Trim(strings.TrimSpace(path), `"'`)
	if clean == "" {
		return false
	}
	if strings.HasPrefix(clean, "./") || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "~/") {
		return true
	}
	ext := filepath.Ext(clean)
	if ext == "" {
		return false
	}
	switch strings.ToLower(ext) {
	case ".go", ".md", ".txt", ".yaml", ".yml", ".json", ".toml", ".sh", ".py", ".rs", ".js", ".ts", ".tsx", ".jsx", ".css", ".html",
		".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg", ".bmp", ".ico", ".tiff", ".avif",
		".c", ".cpp", ".h", ".hpp", ".sql", ".env", ".log", ".xml", ".csv":
		return true
	}
	return false
}

// FileExists checks whether the given path exists on the filesystem (as either relative or absolute).
func FileExists(path string) bool {
	clean := strings.Trim(strings.TrimSpace(path), `"'`)
	if clean == "" {
		return false
	}
	if strings.HasPrefix(clean, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			clean = filepath.Join(home, strings.TrimPrefix(clean, "~/"))
		}
	}
	_, err := os.Stat(clean)
	return err == nil
}

// DetectAndFormatPath inspects a potential path string; if it exists on disk or clearly represents a file,
// it formats it explicitly into a bracketed badge [imagen: ...] or [archivo: ...].
func DetectAndFormatPath(target string) (string, bool) {
	clean := strings.Trim(strings.TrimSpace(target), `"'`)
	if clean == "" {
		return target, false
	}
	if strings.HasPrefix(clean, "[imagen:") || strings.HasPrefix(clean, "[archivo:") ||
		strings.HasPrefix(clean, "[image:") || strings.HasPrefix(clean, "[file:") {
		return clean, true
	}
	if FileExists(clean) || LooksLikeFilePath(clean) {
		return FormatPathBadge(clean), true
	}
	return target, false
}

type formField struct {
	key, label, hint string
	input            textinput.Model
	options          []string
	choice           int
}

// agentForm collects the full definition of a new worker.
type agentForm struct {
	fields     []*formField
	cursor     int
	submitting bool
}

func newAgentForm() *agentForm {
	text := func(key, label, hint string) *formField {
		in := textinput.New()
		in.Placeholder, in.Width, in.CharLimit = hint, 40, 200
		return &formField{key: key, label: label, hint: hint, input: in}
	}
	choice := func(key, label string, options ...string) *formField {
		return &formField{key: key, label: label, input: textinput.New(), options: options}
	}
	f := &agentForm{fields: []*formField{
		text("id", "ID", "reviewer"),
		text("name", "Name", "Scout"),
		text("title", "Title", "Worker: Reviewer"),
		choice("app", "Provider", "codex", "claude", "agy"),
		text("kind", "Type", "coder, reviewer, researcher"),
		choice("role", "Role", "worker", "monitor"),
		text("priority", "Order", "1 = first"),
		text("icon", "Icon", "one glyph, e.g. 󰈸"),
		text("model", "Model", "default"),
		text("profile", "Profile", "provider preset, e.g. reviewer"),
		text("instructions", "Role", "how this agent should work"),
		text("summary", "Summary", "what this agent is good at"),
		text("tasks", "Tasks", "comma separated"),
	}}
	f.fields[0].input.Focus()
	return f
}

func (f *agentForm) move(delta int) {
	f.fields[f.cursor].input.Blur()
	f.cursor = (f.cursor + delta + len(f.fields)) % len(f.fields)
	f.fields[f.cursor].input.Focus()
}

// key returns done=true when the form must close (cancelled) or submit is requested.
func (f *agentForm) key(msg tea.KeyMsg) (cancel, submit bool) {
	field := f.fields[f.cursor]
	switch msg.Type {
	case tea.KeyEsc, tea.KeyCtrlC:
		return true, false
	case tea.KeyTab, tea.KeyDown:
		f.move(1)
	case tea.KeyShiftTab, tea.KeyUp:
		f.move(-1)
	case tea.KeyEnter:
		if f.cursor == len(f.fields)-1 {
			return false, true
		}
		f.move(1)
	case tea.KeyLeft, tea.KeyRight:
		if len(field.options) > 0 {
			step := 1
			if msg.Type == tea.KeyLeft {
				step = -1
			}
			field.choice = (field.choice + step + len(field.options)) % len(field.options)
		} else {
			field.input, _ = field.input.Update(msg)
		}
	default:
		if len(field.options) == 0 {
			field.input, _ = field.input.Update(msg)
		}
	}
	return false, false
}

func (f *agentForm) value(key string) string {
	for _, field := range f.fields {
		if field.key == key {
			if len(field.options) > 0 {
				return field.options[field.choice]
			}
			return strings.TrimSpace(field.input.Value())
		}
	}
	return ""
}

func (f *agentForm) payload() (map[string]any, error) {
	if f.value("id") == "" {
		return nil, fmt.Errorf("id is required")
	}
	priority := 0
	if v := f.value("priority"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			return nil, fmt.Errorf("order must be a positive number")
		}
		priority = n
	}
	var tasks []string
	for _, t := range strings.Split(f.value("tasks"), ",") {
		if t = strings.TrimSpace(t); t != "" {
			tasks = append(tasks, t)
		}
	}
	return map[string]any{"id": f.value("id"), "name": f.value("name"), "title": f.value("title"), "app": f.value("app"), "kind": f.value("kind"), "role": f.value("role"), "priority": priority, "icon": f.value("icon"), "model": f.value("model"), "profile": f.value("profile"), "instructions": f.value("instructions"), "summary": f.value("summary"), "tasks": tasks}, nil
}

func (f *agentForm) view(width, height int) string {
	height = min(height, len(f.fields)+5)
	rows := max(1, height-5)
	start := max(0, min(f.cursor-rows+1, len(f.fields)-rows))
	var lines []string
	for i := start; i < min(len(f.fields), start+rows); i++ {
		field := f.fields[i]
		value := field.input.View()
		if len(field.options) > 0 {
			value = "◀ " + field.options[field.choice] + " ▶"
		}
		label := fmt.Sprintf("%-10s", field.label)
		if i == f.cursor {
			label = active.Bold(true).Render(label)
		} else {
			label = muted.Render(label)
		}
		lines = append(lines, label+" "+value)
	}
	status := "Enter next │ last field Enter creates │ Left/Right change choice │ Esc cancel"
	if f.submitting {
		status = "Creating agent..."
	}
	lines = append(lines, "", muted.Render(status))
	return renderPanel("New agent", strings.Join(lines, "\n"), width, height, true)
}
