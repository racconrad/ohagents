package provider

// Resumer is implemented by drivers whose CLI can continue a stored provider session.
type Resumer interface {
	// Resume returns the invocation args extended to continue the given session.
	Resume(args []string, sessionID string) []string
}

// beforePrompt inserts flags ahead of the "--" that precedes the prompt.
func beforePrompt(args []string, extra ...string) []string {
	i := len(args)
	if i >= 2 && args[i-2] == "--" {
		i -= 2
	}
	out := append([]string(nil), args[:i]...)
	out = append(out, extra...)
	return append(out, args[i:]...)
}

func (claudeDriver) Resume(args []string, id string) []string {
	return beforePrompt(args, "--resume", id)
}

// Codex takes exec-level flags before the resume subcommand, which has its own smaller flag set.
func (codexDriver) Resume(args []string, id string) []string {
	return beforePrompt(args, "resume", id)
}

func (agyDriver) Resume(args []string, id string) []string {
	return append(append([]string(nil), args...), "--conversation", id)
}

// CanResume reports whether the app's driver can continue a provider session.
func CanResume(app string) bool {
	driver, err := GetDriver(app)
	if err != nil {
		return false
	}
	_, ok := driver.(Resumer)
	return ok
}
