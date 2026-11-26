package hub

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/racconrad/ohagents/internal/config"
)

// RulesRequest mutates general rules, tool rules, or per-agent rule/tool assignments.
type RulesRequest struct {
	Action   string           `json:"action"` // set_general | upsert_tool | remove_tool | set_agent
	General  []string         `json:"general,omitempty"`
	Tool     *config.ToolRule `json:"tool,omitempty"`
	ToolName string           `json:"tool_name,omitempty"`
	AgentID  string           `json:"agent_id,omitempty"`
	Rules    *[]string        `json:"rules,omitempty"`
	Tools    *[]string        `json:"tools,omitempty"`
}

func (s *Server) handleRules(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.mu.RLock()
		agents := make(map[string]map[string]any, len(s.cfg.Agents))
		for _, a := range s.cfg.Agents {
			agents[a.ID] = map[string]any{
				"rules":          a.Rules,
				"tools":          a.Tools,
				"assigned_tools": s.cfg.AssignedToolNames(a.ID),
			}
		}
		resp := map[string]any{
			"general": s.cfg.Rules.General,
			"tools":   s.cfg.Rules.Tools,
			"agents":  agents,
		}
		s.mu.RUnlock()
		writeJSON(w, http.StatusOK, resp)
	case http.MethodPost:
		var req RulesRequest
		if !decode(w, r, &req) {
			return
		}
		if err := s.applyRulesMutation(req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		s.mu.RLock()
		resp := map[string]any{
			"status":  "ok",
			"general": s.cfg.Rules.General,
			"tools":   s.cfg.Rules.Tools,
		}
		s.mu.RUnlock()
		writeJSON(w, http.StatusOK, resp)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (s *Server) applyRulesMutation(req RulesRequest) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	switch strings.ToLower(strings.TrimSpace(req.Action)) {
	case "set_general":
		clean := make([]string, 0, len(req.General))
		for _, r := range req.General {
			if t := strings.TrimSpace(r); t != "" {
				clean = append(clean, t)
			}
		}
		s.cfg.Rules.General = clean
		if s.cfg.Source != "" {
			if err := config.SaveRules(s.cfg.Source, s.cfg.Rules); err != nil {
				return err
			}
		}
		return nil
	case "upsert_tool":
		if req.Tool == nil || strings.TrimSpace(req.Tool.Name) == "" {
			return fmt.Errorf("tool.name is required")
		}
		tool := *req.Tool
		tool.Name = strings.TrimSpace(tool.Name)
		replaced := false
		for i := range s.cfg.Rules.Tools {
			if strings.EqualFold(s.cfg.Rules.Tools[i].Name, tool.Name) {
				s.cfg.Rules.Tools[i] = tool
				replaced = true
				break
			}
		}
		if !replaced {
			s.cfg.Rules.Tools = append(s.cfg.Rules.Tools, tool)
		}
		if s.cfg.Source != "" {
			if err := config.SaveRules(s.cfg.Source, s.cfg.Rules); err != nil {
				return err
			}
		}
		return nil
	case "remove_tool":
		name := strings.TrimSpace(req.ToolName)
		if name == "" && req.Tool != nil {
			name = strings.TrimSpace(req.Tool.Name)
		}
		if name == "" {
			return fmt.Errorf("tool_name is required")
		}
		kept := make([]config.ToolRule, 0, len(s.cfg.Rules.Tools))
		removed := false
		for _, t := range s.cfg.Rules.Tools {
			if strings.EqualFold(t.Name, name) {
				removed = true
				continue
			}
			kept = append(kept, t)
		}
		if !removed {
			return fmt.Errorf("tool rule %q not found", name)
		}
		s.cfg.Rules.Tools = kept
		if s.cfg.Source != "" {
			if err := config.SaveRules(s.cfg.Source, s.cfg.Rules); err != nil {
				return err
			}
		}
		return nil
	case "set_agent":
		id := s.resolveAgentID(req.AgentID)
		for i := range s.cfg.Agents {
			if s.cfg.Agents[i].ID == id {
				if req.Rules != nil {
					s.cfg.Agents[i].Rules = append([]string(nil), (*req.Rules)...)
				}
				if req.Tools != nil {
					s.cfg.Agents[i].Tools = append([]string(nil), (*req.Tools)...)
				}
				if st := s.agentStates[id]; st != nil {
					st.Rules = append([]string(nil), s.cfg.Agents[i].Rules...)
					st.Tools = s.cfg.AssignedToolNames(id)
				}
				if s.cfg.Source != "" {
					if err := config.UpdateAgent(s.cfg.Source, s.cfg.Agents[i]); err != nil {
						return err
					}
				}
				return nil
			}
		}
		return fmt.Errorf("agent %q not found", req.AgentID)
	default:
		return fmt.Errorf("unknown rules action %q (use set_general, upsert_tool, remove_tool, or set_agent)", req.Action)
	}
}

// handleTasksList returns a single task (?id=...) or filtered recent tasks (?status=...&agent=...&limit=...).
func (s *Server) handleTasksList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id != "" {
		rec, _ := s.task(id)
		if rec.ID == "" {
			http.Error(w, "task not found", http.StatusNotFound)
			return
		}
		if r.URL.Query().Get("full") != "1" { // full=1 lets the MCP server truncate and count what it drops
			rec.Output, rec.Stdout, rec.Stderr = clipOutput(rec.Output), "", ""
		}
		rec.LiveOutput = clipOutput(rec.LiveOutput)
		writeJSON(w, http.StatusOK, rec)
		return
	}
	statusFilter := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	agentFilter := strings.TrimSpace(r.URL.Query().Get("agent"))
	limit := 20
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 200 {
			limit = n
		}
	}
	s.mu.RLock()
	if agentFilter != "" {
		agentFilter = s.resolveAgentID(agentFilter)
	}
	out := make([]TaskRecord, 0, min(limit, len(s.tasks)))
	for i := len(s.tasks) - 1; i >= 0 && len(out) < limit; i-- {
		t := s.tasks[i]
		if statusFilter != "" && strings.ToLower(t.Status) != statusFilter {
			continue
		}
		if agentFilter != "" && t.To != agentFilter {
			continue
		}
		t.Output, t.Stdout, t.Stderr, t.LiveOutput = clipOutput(t.Output), "", "", ""
		out = append(out, t)
	}
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, out)
}
