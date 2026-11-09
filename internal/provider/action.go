package provider

import (
	"path/filepath"
	"strings"
	"time"
)

// Action kinds a driver can report. The hub adds waiting, idle and error itself.
const (
	ActionThinking = "thinking"
	ActionTool     = "tool"
	ActionEdit     = "edit"
	ActionCommand  = "command"
	ActionWorking  = "working"
)

// Action is what a CLI is doing right now. Label is short and bounded (a tool name with one argument).
type Action struct{ Kind, Label string }

// ActionFilter is implemented by drivers whose JSON event stream names the tool a run is using.
type ActionFilter interface {
	Action(line []byte) (Action, bool)
}

const labelLimit = 60

func (r *progressReporter) action(a Action) {
	if r == nil {
		return
	}
	<-r.ready
	r.mu.Lock()
	defer r.mu.Unlock()
	r.callback(Progress{PID: r.pid, At: time.Now(), State: "action", Kind: a.Kind, Label: a.Label})
}

// shortPath keeps the last two path elements, enough to recognize a file without the full directory.
func shortPath(path string) string {
	dir, file := filepath.Split(filepath.Clean(path))
	if dir = filepath.Base(filepath.Clean(dir)); dir == "." || dir == string(filepath.Separator) {
		return file
	}
	return dir + "/" + file
}

// firstArg returns the first present argument, so one list of keys serves every tool of a CLI.
func firstArg(args map[string]any, keys ...string) string {
	for _, key := range keys {
		if s, ok := args[key].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}

// unwrapShell drops the `shell -lc '...'` wrapper Codex puts around every command.
func unwrapShell(command string) string {
	for _, flag := range []string{" -lc ", " -c "} {
		if _, rest, ok := strings.Cut(command, flag); ok {
			rest = strings.TrimSpace(rest)
			if n := len(rest); n >= 2 && (rest[0] == '\'' || rest[0] == '"') && rest[n-1] == rest[0] {
				rest = rest[1 : n-1]
			}
			return rest
		}
	}
	return command
}
