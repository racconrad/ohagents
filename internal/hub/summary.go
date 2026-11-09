package hub

import (
	"fmt"
	"strings"
)

func isSummaryCommand(text string) bool {
	clean := strings.ToLower(strings.TrimSpace(text))
	clean = strings.Trim(clean, "¿?!¡.,")
	switch clean {
	case "/summary", "/resume", "/resumen", "summary", "resume", "resumen",
		"resume chat", "resumen chat", "resumen del chat", "resumir chat",
		"resumen sesion", "resumen de sesion", "resumen de sesión", "chat summary", "session summary":
		return true
	}
	return false
}

func (s *Server) isLeaderIdentityQuery(text string) bool {
	clean := strings.ToLower(strings.TrimSpace(text))
	clean = strings.Trim(clean, "¿?!¡.,")
	queries := []string{
		"quien es el orquestador", "quién es el orquestador", "quien es orquestador", "quién es orquestador",
		"quien es el lider", "quién es el líder", "quien es lider", "quién es lider",
		"quien es oruqetsador", "quién es oruqetsador", "quien lidera", "quién lidera",
		"como funciona el orquestador", "cómo funciona el orquestador",
		"who is the orchestrator", "who is orchestrator", "who is the leader", "who is leader",
		"who is leading", "who leads",
	}
	for _, q := range queries {
		if clean == q || strings.HasPrefix(clean, q) {
			return true
		}
	}
	return false
}

// orchestratorIdentityResponse clarifies who the leader is and who the workers are.
func (s *Server) orchestratorIdentityResponse() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.orchestratorIdentityResponseLocked()
}

func (s *Server) orchestratorIdentityResponseLocked() string {
	leaderAgent, _ := s.agent(s.activeLeaderID)
	leaderName := leaderAgent.Name
	if leaderName == "" {
		leaderName = s.activeLeaderID
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("󰚩 **Soy %s (%s)**, el **Líder y Orquestador** del equipo (modelo activo: `%s`).\n\n", leaderName, s.activeLeaderID, s.activeLeaderModel))
	sb.WriteString("Tú estás hablando directamente conmigo. Yo recibo tus solicitudes, decido la estrategia de arquitectura y coordino a los agentes trabajadores:\n\n")

	for _, a := range s.cfg.Agents {
		if !a.IsEnabled() || a.Role == "monitor" {
			continue
		}
		roleLabel := a.Role
		if a.Kind != "" {
			roleLabel += " / " + a.Kind
		}
		sb.WriteString(fmt.Sprintf("- **%s** (`@%s` · %s · %s)", a.Name, a.ID, a.App, roleLabel))
		if a.Summary != "" {
			sb.WriteString(": " + a.Summary)
		}
		sb.WriteString("\n")
	}

	sb.WriteString("\n**Cómo interactuar:**\n")
	sb.WriteString("- Escribe tu mensaje y yo lo descompondré y distribuiré entre los agentes sin sobrecargar a uno solo.\n")
	sb.WriteString("- Si deseas encargar una tarea a un trabajador específico, menciona `@<agente>` (ej: `@agy` o `@claude`).\n")
	sb.WriteString("- Usa `/summary` o `/resume` en cualquier momento para obtener un resumen de lo conversado y avanzado.")
	return sb.String()
}

// generateChatSummary builds a structured summary of the conversation and session.
func (s *Server) generateChatSummary() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.generateChatSummaryLocked()
}

func (s *Server) generateChatSummaryLocked() string {
	leaderName := s.activeLeaderID
	if a, ok := s.agent(s.activeLeaderID); ok && a.Name != "" {
		leaderName = fmt.Sprintf("%s (%s)", a.Name, a.ID)
	}

	var sb strings.Builder
	sb.WriteString("### 󰚩 Resumen de Sesión - Kitty Agents\n\n")
	sb.WriteString(fmt.Sprintf("**Líder Orquestador:** %s · Modelo: `%s`\n", leaderName, s.activeLeaderModel))
	sb.WriteString(fmt.Sprintf("**Tokens de sesión:** %d", s.totalTokens))
	if s.cfg.TokenSafeguard.MaxSessionTokens > 0 {
		sb.WriteString(fmt.Sprintf(" / %d (límite)", s.cfg.TokenSafeguard.MaxSessionTokens))
	}
	sb.WriteString("\n\n")

	// Agents status overview
	sb.WriteString("#### 󰒋 Estado del Equipo\n")
	for _, a := range s.cfg.Agents {
		if !a.IsEnabled() || a.Role == "monitor" {
			continue
		}
		st := s.agentStates[a.ID]
		status := "IDLE"
		if st != nil {
			status = st.Status
		}
		glyph := "󰄬"
		if status == "ERROR" {
			glyph = "󰅚"
		} else if status == "WORKING" {
			glyph = "󰑓"
		}
		sb.WriteString(fmt.Sprintf("- %s **%s** (`%s` · %s): %s\n", glyph, a.Name, a.ID, a.App, status))
	}
	sb.WriteString("\n")

	// Key user messages in this session
	var userRequests []string
	for _, msg := range s.chatHistory {
		clean := strings.ToLower(strings.TrimSpace(msg.Text))
		if msg.Kind == "user" && clean != "" && !isClearCommand(clean) && !strings.HasPrefix(clean, "/") {
			userRequests = append(userRequests, msg.Text)
		}
	}

	if len(userRequests) > 0 {
		sb.WriteString(fmt.Sprintf("####  Solicitudes del Usuario (%d registradas)\n", len(userRequests)))
		start := max(0, len(userRequests)-5)
		for i, req := range userRequests[start:] {
			lines := strings.Split(req, "\n")
			first := lines[0]
			if len(first) > 85 {
				first = first[:82] + "..."
			}
			sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, first))
		}
		sb.WriteString("\n")
	}

	// Tasks executed
	if len(s.tasks) > 0 {
		sb.WriteString(fmt.Sprintf("#### 󰄬 Tareas Ejecutadas (%d total)\n", len(s.tasks)))
		start := max(0, len(s.tasks)-6)
		for _, t := range s.tasks[start:] {
			statusGlyph := "󰄬"
			if t.Status == "failed" {
				statusGlyph = "󰅚"
			} else if t.Status == "running" {
				statusGlyph = "󰑓"
			}
			taskText := t.Task
			if lines := strings.Split(taskText, "\n"); len(lines) > 0 {
				taskText = lines[0]
			}
			if len(taskText) > 60 {
				taskText = taskText[:57] + "..."
			}
			sb.WriteString(fmt.Sprintf("- %s `%s` -> **%s** (%s): %s [%s]\n", statusGlyph, t.ID, t.To, t.Model, taskText, t.Status))
		}
		sb.WriteString("\n")
	}

	// Memory context if available
	if mem := s.memory.Context(); mem != "" {
		sb.WriteString("#### 󰋚 Memoria Persistente de Aprendizaje\n")
		memLines := strings.Split(strings.TrimSpace(mem), "\n")
		for _, l := range memLines {
			if strings.HasPrefix(l, "- ") || strings.HasPrefix(l, "• ") {
				sb.WriteString(l + "\n")
			}
		}
		sb.WriteString("\n")
	}

	sb.WriteString("󰋼 _Usa `/help` para ver comandos disponibles, o envía tu siguiente solicitud al orquestador._")
	return sb.String()
}
