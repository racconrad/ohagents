package hub

import (
	"fmt"
	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
)

var agentID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,32}$`)

func newAgentState(a config.AgentConfig) *AgentState {
	models := []string{}
	if a.Model != "" {
		models = append(models, a.Model)
	}
	for _, m := range a.Models {
		if m.ID != a.Model {
			models = append(models, m.ID)
		}
	}
	return &AgentState{ID: a.ID, Name: a.Name, Title: a.Title, App: a.App, Role: a.Role, Model: a.Model, Status: "IDLE", Connection: "unchecked", AvailableModels: models, Catalog: a.Models, TokenLimit: a.TokenLimit, UsageKnown: true, Kind: a.Kind, Priority: a.Priority, Icon: a.Icon, Summary: a.Summary, Tasks: a.Tasks}
}

// sortByPriority keeps config order inside equal priorities; unset (0) sorts last.
func sortByPriority(states []AgentState) {
	rank := func(p int) int {
		if p <= 0 {
			return 1 << 30
		}
		return p
	}
	sort.SliceStable(states, func(i, j int) bool { return rank(states[i].Priority) < rank(states[j].Priority) })
}

type AgentConfigureRequest struct {
	AgentID    string    `json:"agent_id"`
	Model      string    `json:"model,omitempty"`
	TokenLimit int64     `json:"token_limit,omitempty"`
	Effort     string    `json:"effort,omitempty"` // "auto" clears the override
	Enabled    *bool     `json:"enabled,omitempty"`
	BasePrompt *string   `json:"base_prompt,omitempty"`
	Rules      *[]string `json:"rules,omitempty"`
	Tools      *[]string `json:"tools,omitempty"`
}

func (s *Server) handleAgentConfigure(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	var req AgentConfigureRequest
	if !decode(w, r, &req) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	id := s.resolveAgentID(req.AgentID)
	st, ok := s.agentStates[id]
	if !ok {
		http.Error(w, "agent not found", http.StatusNotFound)
		return
	}
	persisted := false
	for i := range s.cfg.Agents {
		if s.cfg.Agents[i].ID == id {
			if req.Model != "" {
				s.cfg.Agents[i].Model = req.Model
				st.Model = req.Model
				found := false
				for _, m := range st.AvailableModels {
					if m == req.Model {
						found = true
						break
					}
				}
				if !found {
					st.AvailableModels = append(st.AvailableModels, req.Model)
				}
				persisted = true
			}
			if req.Effort == "auto" {
				delete(s.effortOverride, id)
			} else if req.Effort != "" {
				if !config.ValidEffort(req.Effort) {
					http.Error(w, "invalid effort", http.StatusBadRequest)
					return
				}
				s.effortOverride[id] = req.Effort
			}
			if req.TokenLimit > 0 {
				s.cfg.Agents[i].TokenLimit = req.TokenLimit
				st.TokenLimit = req.TokenLimit
				persisted = true
			}
			if req.Enabled != nil {
				v := *req.Enabled
				s.cfg.Agents[i].Enabled = &v
				persisted = true
			}
			if req.BasePrompt != nil {
				s.cfg.Agents[i].BasePrompt = strings.TrimSpace(*req.BasePrompt)
				persisted = true
			}
			if req.Rules != nil {
				s.cfg.Agents[i].Rules = append([]string(nil), (*req.Rules)...)
				st.Rules = append([]string(nil), s.cfg.Agents[i].Rules...)
				persisted = true
			}
			if req.Tools != nil {
				s.cfg.Agents[i].Tools = append([]string(nil), (*req.Tools)...)
				st.Tools = s.cfg.AssignedToolNames(id)
				persisted = true
			}
			if st.Status == "ERROR" {
				st.Status = "IDLE"
			}
			if persisted && s.cfg.Source != "" {
				_ = config.UpdateAgent(s.cfg.Source, s.cfg.Agents[i])
			}
			break
		}
	}
	s.message("system", id, fmt.Sprintf("Agent %s updated (model: %s, effort: %s)", id, st.Model, effortText(s.effortOverride[id])))
	writeJSON(w, http.StatusOK, st)
}

type AgentAddRequest struct {
	ID           string   `json:"id"`
	Name         string   `json:"name,omitempty"`
	Title        string   `json:"title,omitempty"`
	App          string   `json:"app"`
	Command      string   `json:"command,omitempty"`
	Role         string   `json:"role,omitempty"`
	Kind         string   `json:"kind,omitempty"`
	Priority     int      `json:"priority,omitempty"`
	Icon         string   `json:"icon,omitempty"`
	Summary      string   `json:"summary,omitempty"`
	Profile      string   `json:"profile,omitempty"`
	BasePrompt   string   `json:"base_prompt,omitempty"`
	Instructions string   `json:"instructions,omitempty"`
	Tasks        []string `json:"tasks,omitempty"`
	Rules        []string `json:"rules,omitempty"`
	Tools        []string `json:"tools,omitempty"`
	Model        string   `json:"model,omitempty"`
	TokenLimit   int64    `json:"token_limit,omitempty"`
}

func (s *Server) handleAgentAdd(w http.ResponseWriter, r *http.Request) {
	if !post(w, r) {
		return
	}
	var req AgentAddRequest
	if !decode(w, r, &req) {
		return
	}
	if !agentID.MatchString(req.ID) {
		http.Error(w, "id must be 1-32 letters, digits, - or _", http.StatusBadRequest)
		return
	}
	drv, err := provider.GetDriver(req.App)
	if err != nil {
		http.Error(w, "app must be a supported provider (claude, codex, agy, acp, opencode, http)", http.StatusBadRequest)
		return
	}
	cmd := strings.TrimSpace(req.Command)
	if cmd == "" {
		cmd = drv.DefaultCommand()
	}
	if cmd == "" && req.App != "http" {
		http.Error(w, "app must be a built-in provider or specify a command", http.StatusBadRequest)
		return
	}
	if req.Role == "" {
		req.Role = "worker"
	}
	if req.Role != "worker" && req.Role != "monitor" {
		http.Error(w, "role must be worker or monitor; use the orchestrator picker for the leader", http.StatusBadRequest)
		return
	}
	if req.Priority < 0 || req.TokenLimit < 0 {
		http.Error(w, "priority and token_limit cannot be negative", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.agentStates[req.ID]; exists {
		http.Error(w, "agent already exists", http.StatusConflict)
		return
	}
	if req.Title == "" {
		req.Title = fmt.Sprintf("Worker: %s (%s)", req.ID, req.App)
	}
	if req.Model == "" {
		req.Model = "default"
	}
	agentCfg := config.AgentConfig{
		ID: req.ID, Name: strings.TrimSpace(req.Name), Title: req.Title, Role: req.Role, App: req.App, Command: cmd, Model: req.Model,
		TokenLimit: req.TokenLimit, Cwd: ".", Kind: strings.TrimSpace(req.Kind), Priority: req.Priority,
		Icon: strings.TrimSpace(req.Icon), Summary: strings.TrimSpace(req.Summary), Tasks: req.Tasks, Profile: strings.TrimSpace(req.Profile),
		BasePrompt: strings.TrimSpace(req.BasePrompt), Instructions: strings.TrimSpace(req.Instructions),
		Rules: req.Rules, Tools: req.Tools,
		Env: map[string]string{"ROLE": req.Role, "AGENT_ID": req.ID},
	}
	s.cfg.Agents = append(s.cfg.Agents, agentCfg)
	st := newAgentState(agentCfg)
	st.Rules = append([]string(nil), agentCfg.Rules...)
	st.Tools = s.cfg.AssignedToolNames(agentCfg.ID)
	st.Connection = "cli_ready"
	if err := s.check(agentCfg); err != nil {
		st.Connection = "unavailable"
	}
	s.agentStates[req.ID] = st
	note := "saved to " + s.cfg.Source
	if s.cfg.Source == "" {
		note = "not saved: no config file"
	} else if err := config.AppendAgent(s.cfg.Source, agentCfg); err != nil {
		note = "not saved: " + err.Error()
	}
	s.message("system", req.ID, fmt.Sprintf("Added agent %s [%s] with model %s (%s)", req.ID, req.App, req.Model, note))
	writeJSON(w, http.StatusCreated, st)
}

func effortText(override string) string {
	if override == "" {
		return "auto"
	}
	return override
}

// ReactivateAgent resets a failed worker agent, clears locks, and checks CLI availability.
func (s *Server) ReactivateAgent(agentID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reactivateAgentLocked(agentID)
}

func (s *Server) reactivateAgentLocked(agentID string) error {
	id := s.resolveAgentID(agentID)
	st, ok := s.agentStates[id]
	if !ok {
		return fmt.Errorf("agent %q not found", agentID)
	}
	st.Status = "IDLE"
	st.Unavailable, st.AvailableAt = "", time.Time{}
	st.Attention = false
	st.ActiveTask = ""
	st.ActiveTaskID = ""
	st.TaskStartTime = time.Time{}
	st.ProcessState = "exited"
	delete(s.agentReserved, id)
	delete(s.agentUnverified, id)

	if a, ok := s.agent(id); ok {
		if err := s.check(a); err != nil {
			st.Connection = "unavailable"
			return fmt.Errorf("agent %s CLI check failed: %w", id, err)
		}
		st.Connection = "checked"
	}
	s.message("orchestrator", s.activeLeaderID, fmt.Sprintf("󰑓 Agent %s reactivated and ready for tasks", id))
	return nil
}

