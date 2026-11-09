package hub

import (
	"encoding/json"
	"fmt"
	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/obsidian"
	"net/http"
	"strings"
)

func post(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return false
	}
	return true
}
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return false
	}
	return true
}
func (s *Server) handleTokenReset(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.reservedTokens > 0 || s.planning {
		http.Error(w, "cannot reset while tasks are active", http.StatusConflict)
		return
	}
	s.totalTokens = 0
	s.unverifiedTokens = 0
	s.circuitTripped = false
	for id, st := range s.agentStates {
		st.TokensUsed = 0
		st.UsageKnown = true
		if st.Status == "ERROR" {
			st.Status = "IDLE"
		}
		s.agentUnverified[id] = 0
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "tokens_reset"})
}
func (s *Server) handlePanic(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	s.panicStop()
	writeJSON(w, http.StatusOK, map[string]string{"status": "panic_halted", "message": "All running tasks and agents stopped"})
}
func (s *Server) handleQueueCancel(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	var req struct {
		Index int `json:"index"`
	}
	if !decode(w, r, &req) {
		return
	}
	s.mu.Lock()
	ok := s.cancelQueued(req.Index)
	s.mu.Unlock()
	if !ok {
		http.Error(w, "no such queued task", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "queue_canceled"})
}
func (s *Server) handleSessionClear(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	s.clearSession()
	writeJSON(w, http.StatusOK, map[string]string{"status": "session_cleared", "message": "Cache and history cleared"})
}
func (s *Server) handleObsidianTasks(w http.ResponseWriter, r *http.Request) {
	if !s.cfg.Obsidian.Enabled {
		http.Error(w, "Obsidian integration disabled", http.StatusForbidden)
		return
	}
	tasks, err := obsidian.ParseTasks(s.cfg.Obsidian.TasksFile)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, tasks)
}
func (s *Server) handleObsidianSync(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost && r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req ObsidianSyncRequest
	if r.Method == http.MethodPost && r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	if req.Project == "" {
		req.Project = r.URL.Query().Get("project")
	}

	vaultPath := ""
	tasksFile := ""
	if s.cfg != nil {
		vaultPath = s.cfg.Obsidian.VaultPath
		tasksFile = s.cfg.Obsidian.TasksFile
	}

	result, err := obsidian.RunSync(r.Context(), vaultPath, tasksFile, req.Project)
	if err != nil {
		http.Error(w, fmt.Sprintf("Obsidian sync failed: %v", err), http.StatusInternalServerError)
		return
	}

	s.mu.Lock()
	summary := strings.TrimSpace(result.Output)
	if firstLine := strings.Split(summary, "\n")[0]; firstLine != "" {
		summary = firstLine
	}
	msg := fmt.Sprintf("Obsidian synchronized: %s", summary)
	if len(result.Tasks) > 0 {
		msg = fmt.Sprintf("Obsidian synchronized (%d tasks): %s", len(result.Tasks), summary)
	}
	s.message("obsidian", s.activeLeaderID, msg)
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{
		"status":      "ok",
		"message":     "Obsidian synchronized",
		"output":      result.Output,
		"tasks":       result.Tasks,
		"script_path": result.ScriptPath,
	})
}
func (s *Server) handleLeaderSwitch(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	var req LeaderSwitchRequest
	if !decode(w, r, &req) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.agent(req.LeaderID)
	if !ok {
		http.Error(w, "agent not found", http.StatusNotFound)
		return
	}
	if s.planning || s.agentStates[a.ID].Status == "WORKING" {
		http.Error(w, "orchestrator or target is busy", http.StatusConflict)
		return
	}
	if !a.IsEnabled() {
		http.Error(w, "agent disabled", http.StatusBadRequest)
		return
	}
	model := req.Model
	if model == "" {
		model = a.Model
	}
	if !a.SupportsModel(model) {
		http.Error(w, "model not configured for this agent", http.StatusBadRequest)
		return
	}
	for _, st := range s.agentStates {
		st.Role = "worker"
	}
	st := s.agentStates[a.ID]
	st.Role = "leader"
	st.Model = model
	s.activeLeaderID = a.ID
	s.activeLeaderModel = model
	note := "saved to " + s.cfg.Source
	if s.cfg.Source == "" {
		note = "not saved: no config file"
	} else if err := config.SaveOrchestrator(s.cfg.Source, a.ID, model); err != nil {
		note = "not saved: " + err.Error()
	}
	s.message("system", a.ID, fmt.Sprintf("Orchestrator set to %s (%s); %s", a.ID, model, note))
	writeJSON(w, http.StatusOK, map[string]string{"active_leader_id": a.ID, "active_leader_model": model})
}
func (s *Server) handleDelegate(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	var req DelegateRequest
	if !decode(w, r, &req) {
		return
	}
	if s.isWorkerRequest(req) {
		record, err := s.askOrchestrator(req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		writeJSON(w, http.StatusAccepted, record)
		return
	}
	record, err := s.Dispatch(r.Context(), req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	writeJSON(w, http.StatusAccepted, record)
}
func (s *Server) handleChat(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	var req ChatRequest
	if !decode(w, r, &req) {
		return
	}
	prompt := strings.TrimSpace(req.Message)
	if prompt == "" {
		http.Error(w, "message cannot be empty", http.StatusBadRequest)
		return
	}
	if err := s.startChat(prompt); err != nil {
		s.mu.Lock()
		alreadyAdded := false
		if len(s.chatHistory) > 0 && s.chatHistory[len(s.chatHistory)-1].Text == prompt && s.chatHistory[len(s.chatHistory)-1].Sender == "user" {
			alreadyAdded = true
		}
		if !alreadyAdded {
			s.conversation("user", "", prompt, "user")
		}
		sol := s.errorSolutions(s.activeLeaderID, err.Error())
		msg := fmt.Sprintf("󰀦 %s\n\n%s", err.Error(), sol)
		s.conversation("orchestrator", s.activeLeaderID, msg, "final")
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]string{"status": "error_handled", "reply": msg})
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"reply": "Accepted. Execution and results appear in task history."})
}
func (s *Server) handleChatSummary(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	summary := s.generateChatSummary()
	s.mu.Lock()
	s.conversation("orchestrator", s.activeLeaderID, summary, "final")
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{"summary": summary})
}
func (s *Server) handleAgentReset(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	var req struct {
		AgentID string `json:"agent_id"`
	}
	if !decode(w, r, &req) {
		return
	}
	id := s.resolveAgentID(req.AgentID)
	if err := s.ReactivateAgent(id); err != nil {
		s.mu.Lock()
		s.conversation("orchestrator", s.activeLeaderID, fmt.Sprintf("󰀦 No se pudo reiniciar el agente %s: %s", req.AgentID, err.Error()), "final")
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]string{"status": "error_handled", "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "agent_id": id})
}

func (s *Server) handleAgentReactivate(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	var req struct {
		AgentID string `json:"agent_id"`
	}
	if !decode(w, r, &req) {
		return
	}
	if err := s.ReactivateAgent(req.AgentID); err != nil {
		s.mu.Lock()
		s.conversation("orchestrator", s.activeLeaderID, fmt.Sprintf("󰀦 No se pudo reactivar el agente %s: %s", req.AgentID, err.Error()), "final")
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]string{"status": "error_handled", "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "reactivated", "agent_id": req.AgentID})
}

func (s *Server) handleTaskSolve(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	var req struct {
		Solution string `json:"solution"`
	}
	if !decode(w, r, &req) {
		return
	}
	sol := strings.TrimSpace(req.Solution)
	if sol == "" {
		http.Error(w, "solution cannot be empty", http.StatusBadRequest)
		return
	}
	if err := s.SolveFailedTask(sol); err != nil {
		s.mu.Lock()
		recovery := s.errorSolutions(s.activeLeaderID, err.Error())
		msg := fmt.Sprintf("󰀦 No se pudo aplicar la solución: %s\n\n%s", err.Error(), recovery)
		s.conversation("orchestrator", s.activeLeaderID, msg, "final")
		s.mu.Unlock()
		writeJSON(w, http.StatusOK, map[string]string{"status": "error_handled", "reply": msg})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "solution_applied"})
}

func (s *Server) handleWorktreeDiff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	path := r.URL.Query().Get("path")
	diff, err := s.worktreeDiff(path)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": path, "diff": diff})
}


