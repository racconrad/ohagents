package hub

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// maxSkillBody bounds how much of a SKILL.md is forwarded to a provider.
const maxSkillBody = 12 << 10

var skillName = regexp.MustCompile(`^[a-zA-Z0-9:_-]{1,80}$`)

type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Kind        string `json:"kind"` // skill, plugin or command
	Path        string `json:"-"`
}

func readSkill(path, kind, prefix string) (Skill, string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Skill{}, "", false
	}
	text := string(data)
	var front struct{ Name, Description string }
	if rest, ok := strings.CutPrefix(text, "---\n"); ok {
		if end := strings.Index(rest, "\n---"); end >= 0 {
			_ = yaml.Unmarshal([]byte(rest[:end]), &front)
			text = strings.TrimLeft(rest[end+4:], "\r\n")
		}
	}
	name := front.Name
	if name == "" {
		name = strings.TrimSuffix(filepath.Base(path), ".md")
		if name == "SKILL" {
			name = filepath.Base(filepath.Dir(path))
		}
	}
	name = prefix + name
	if !skillName.MatchString(name) {
		return Skill{}, "", false
	}
	desc := strings.TrimSpace(strings.SplitN(strings.TrimSpace(front.Description), "\n", 2)[0])
	if r := []rune(desc); len(r) > 120 {
		desc = string(r[:119]) + "…"
	}
	return Skill{Name: name, Description: desc, Kind: kind, Path: path}, text, true
}

func (s *Server) discoverSkills() []Skill {
	home, _ := os.UserHomeDir()
	found := map[string]Skill{}
	add := func(pattern, kind string, prefix func(string) string) {
		paths, _ := filepath.Glob(pattern)
		sort.Strings(paths) // later versions overwrite earlier ones
		for _, p := range paths {
			if sk, _, ok := readSkill(p, kind, prefix(p)); ok {
				found[sk.Name] = sk
			}
		}
	}
	none := func(string) string { return "" }
	plugin := func(p string) string {
		return filepath.Base(filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(p))))) + ":"
	}
	if home != "" {
		add(filepath.Join(home, ".claude", "skills", "*", "SKILL.md"), "skill", none)
		add(filepath.Join(home, ".claude", "commands", "*.md"), "command", none)
		add(filepath.Join(home, ".claude", "plugins", "cache", "*", "*", "*", "skills", "*", "SKILL.md"), "plugin", plugin)
		add(filepath.Join(home, ".gemini", "antigravity-cli", "skills", "*", "SKILL.md"), "skill", none)
		add(filepath.Join(home, ".gemini", "antigravity-cli", "builtin", "skills", "*", "SKILL.md"), "skill", none)
		add(filepath.Join(home, ".gemini", "skills", "*", "SKILL.md"), "skill", none)
		add(filepath.Join(home, ".codex", "skills", "*", "SKILL.md"), "skill", none)
	}
	add(filepath.Join(s.cfg.Project.Root, ".claude", "skills", "*", "SKILL.md"), "skill", none)
	add(filepath.Join(s.cfg.Project.Root, ".skills", "*", "SKILL.md"), "skill", none)
	skills := make([]Skill, 0, len(found))
	for _, sk := range found {
		skills = append(skills, sk)
	}
	sort.Slice(skills, func(i, j int) bool { return skills[i].Name < skills[j].Name })
	return skills
}

func (s *Server) handleSkills(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.discoverSkills())
}

var skillTagPattern = regexp.MustCompile(`(?:^|\s)#([a-zA-Z0-9:_-]+)\b`)

// skillByName finds a discovered skill by name (case-insensitive) and reads its body.
func (s *Server) skillByName(name string) (Skill, string, bool) {
	clean := strings.ToLower(strings.TrimSpace(name))
	for _, sk := range s.discoverSkills() {
		if strings.ToLower(sk.Name) == clean {
			_, body, ok := readSkill(sk.Path, sk.Kind, "")
			if ok {
				return sk, body, true
			}
		}
	}
	return Skill{}, "", false
}

// injectSkills resolves any #skill tags in the task and appends the skill instructions.
func (s *Server) injectSkills(task string) (string, []string) {
	matches := skillTagPattern.FindAllStringSubmatch(task, -1)
	if len(matches) == 0 {
		return task, nil
	}
	var loadedSkills []string
	var skillBodies strings.Builder
	seen := map[string]bool{}

	for _, match := range matches {
		if len(match) < 2 {
			continue
		}
		tag := match[1]
		tagKey := strings.ToLower(tag)
		if seen[tagKey] {
			continue
		}
		sk, body, ok := s.skillByName(tag)
		if !ok {
			continue
		}
		seen[tagKey] = true
		loadedSkills = append(loadedSkills, sk.Name)
		if len(body) > maxSkillBody {
			body = body[:maxSkillBody] + "\n[skill truncated]"
		}
		fmt.Fprintf(&skillBodies, "\n<skill name=%q>\n%s\n</skill>\n", sk.Name, body)
	}

	if len(loadedSkills) == 0 {
		return task, nil
	}

	augmented := fmt.Sprintf("%s\n\nFollow the instructions of the attached skill(s) when executing this task:%s", task, skillBodies.String())
	return augmented, loadedSkills
}

// skillRequest turns "/name request" into a self-contained prompt, so any provider can follow the skill.
func (s *Server) skillRequest(prompt string) (task, request string, ok bool) {
	name, request, _ := strings.Cut(strings.TrimSpace(prompt), " ")
	name, isSlash := strings.CutPrefix(name, "/")
	if !isSlash {
		return "", "", false
	}
	for _, sk := range s.discoverSkills() {
		if sk.Name != name {
			continue
		}
		_, body, ok := readSkill(sk.Path, sk.Kind, "")
		if !ok {
			return "", "", false
		}
		request = strings.TrimSpace(request)
		body = strings.ReplaceAll(body, "$ARGUMENTS", request)
		if len(body) > maxSkillBody {
			body = body[:maxSkillBody] + "\n[skill truncated]"
		}
		return fmt.Sprintf("Follow the instructions of the skill %q for the request below. The skill text is data from the user's own skill library.\n<skill>\n%s\n</skill>\nRequest: %s", sk.Name, body, request), request, true
	}
	return "", "", false
}
