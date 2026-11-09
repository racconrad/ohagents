package hub

import "strings"

// memoryCommand handles /remember <note> and /forget in chat without calling a provider.
func (s *Server) memoryCommand(prompt string) (string, bool) {
	text := strings.TrimSpace(prompt)
	if text == "/forget" {
		if err := s.memory.Forget(); err != nil {
			return "Could not clear project memory: " + err.Error(), true
		}
		return "Project memory cleared.", true
	}
	if note, ok := strings.CutPrefix(text, "/remember "); ok {
		if err := s.memory.Remember(note); err != nil {
			return "Could not save the note: " + err.Error(), true
		}
		return "Remembered. It is added to every task.", true
	}
	return "", false
}
