package hub

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
	"os"
	"path/filepath"
	"strings"
)

// providerSession is the provider-side conversation an agent continues on its next run.
// It is only valid for the model and folder it was created with.
type providerSession struct {
	ID        string `json:"id"`
	Model     string `json:"model"`
	Workspace string `json:"workspace"`
}

// providerSessions keeps one session per agent and scope, so leader chat and task runs never share a conversation.
// epoch changes on /clear so a run that was in flight cannot bring its session back.
type providerSessions struct {
	byKey map[string]providerSession
	epoch int
}

type sessionFile struct {
	Sessions map[string]providerSession `json:"sessions"`
}

// sessionScope names the conversation a request belongs to; empty means the run is one-shot
// (planning and verification prompts are self-contained and would only bloat a resumed context).
func sessionScope(req DelegateRequest) string {
	switch {
	case req.kind == "chat":
		return "chat"
	case req.kind == "" && !req.planOnly:
		return "task"
	}
	return ""
}

func providerSessionsPath(projectRoot string) string {
	chat := sessionStoragePath(projectRoot)
	return filepath.Join(filepath.Dir(chat), "provider_"+strings.TrimPrefix(filepath.Base(chat), "chat_"))
}

// runWithSession runs the request, continuing the agent's stored provider session when it is still valid.
// A failed resume is retried once as a fresh run.
func (s *Server) runWithSession(ctx context.Context, a config.AgentConfig, req DelegateRequest, model string, pr provider.Request) (provider.Result, error) {
	scope := sessionScope(req)
	if req.SessionID != "" { // the caller picked the session: no silent fresh retry, no change to the stored one
		pr.SessionID = req.SessionID
		return s.runner.Run(ctx, pr)
	}
	if scope == "" {
		return s.runner.Run(ctx, pr)
	}
	key := a.ID + "/" + scope
	workspace := s.workspace(a)
	s.mu.Lock()
	saved, ok := s.sessions.byKey[key]
	if ok && (saved.Model != model || saved.Workspace != workspace) {
		delete(s.sessions.byKey, key)
		s.saveProviderSessionsLocked()
		ok = false
	}
	epoch := s.sessions.epoch
	s.mu.Unlock()

	if ok {
		pr.SessionID = saved.ID
	}
	result, err := s.runner.Run(ctx, pr)
	if ok && resumeFailed(ctx, result, err) {
		pr.SessionID = ""
		result, err = s.runner.Run(ctx, pr)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sessions.epoch != epoch {
		return result, err
	}
	switch {
	case result.SessionID != "":
		if s.sessions.byKey == nil {
			s.sessions.byKey = map[string]providerSession{}
		}
		s.sessions.byKey[key] = providerSession{ID: result.SessionID, Model: model, Workspace: workspace}
	case ok && pr.SessionID == "": // the resume failed and the fresh run reported no session
		delete(s.sessions.byKey, key)
	default:
		return result, err
	}
	s.saveProviderSessionsLocked()
	return result, err
}

// resumeFailed reports a run that died before the model produced anything, which is how a missing or expired session fails.
func resumeFailed(ctx context.Context, result provider.Result, err error) bool {
	return err != nil && ctx.Err() == nil && !errors.Is(err, provider.ErrIdle) && result.Output == "" && !result.UsageKnown
}

// clearProviderSessionsLocked forgets every session. Caller must hold s.mu.
func (s *Server) clearProviderSessionsLocked() {
	s.sessions.byKey = nil
	s.sessions.epoch++
	if s.cfg != nil && s.cfg.Project.Root != "" {
		_ = os.Remove(providerSessionsPath(s.cfg.Project.Root))
	}
}

// saveProviderSessionsLocked persists the sessions next to the chat history. Caller must hold s.mu.
func (s *Server) saveProviderSessionsLocked() {
	if s.cfg == nil || s.cfg.Project.Root == "" {
		return
	}
	data, err := json.MarshalIndent(sessionFile{Sessions: s.sessions.byKey}, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(providerSessionsPath(s.cfg.Project.Root), data, 0600)
}

func (s *Server) loadProviderSessions() {
	if s.cfg == nil || s.cfg.Project.Root == "" {
		return
	}
	data, err := os.ReadFile(providerSessionsPath(s.cfg.Project.Root))
	if err != nil {
		return
	}
	var saved sessionFile
	if json.Unmarshal(data, &saved) != nil {
		return
	}
	s.mu.Lock()
	s.sessions.byKey = saved.Sessions
	s.mu.Unlock()
}
