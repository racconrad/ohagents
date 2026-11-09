package hub

// reactivateOrWarn resets an agent and tells the user when it cannot. reactivateAgentLocked puts the agent
// back to IDLE before it checks the CLI, so a failed check leaves it unavailable but never stuck.
// Caller must hold s.mu.
func (s *Server) reactivateOrWarn(id string) {
	if err := s.reactivateAgentLocked(id); err != nil {
		s.message("system", s.activeLeaderID, "Could not reactivate "+id+": "+err.Error())
	}
}

// lockedMessage posts a chat message from a goroutine that does not hold s.mu.
func (s *Server) lockedMessage(sender, id, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.message(sender, id, text)
}
