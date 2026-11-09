package router

import (
	"strings"

	"github.com/racconrad/ohagents/internal/config"
)

type Complexity string

const (
	ComplexityLow    Complexity = "low"
	ComplexityMedium Complexity = "medium"
	ComplexityHigh   Complexity = "high"
)

// ClassifyComplexity assesses a task description to determine the required reasoning tier.
func ClassifyComplexity(task string) Complexity {
	lower := strings.ToLower(task)

	// High complexity triggers
	highKeywords := []string{
		"architecture", "architect", "refactor", "redesign", "security audit",
		"performance bottleneck", "deadlock", "distributed", "migration", "concurrency",
		"arquitectura", "rediseñ", "migración", "migracion", "concurrencia", "distribuid", "auditoría de seguridad", "auditoria de seguridad",
	}
	for _, kw := range highKeywords {
		if strings.Contains(lower, kw) {
			return ComplexityHigh
		}
	}

	// Low complexity triggers
	lowKeywords := []string{
		"typo", "rename", "lint", "format", "fix comment", "license", "clean import",
		"bump version", "minor",
		"errata", "renombrar", "formatear", "corregir comentario", "limpiar import",
	}
	for _, kw := range lowKeywords {
		if strings.Contains(lower, kw) {
			return ComplexityLow
		}
	}

	return ComplexityMedium
}

// SelectModel never takes a model from another agent's catalog.
func SelectModel(agent *config.AgentConfig, routing *config.ModelRoutingConfig, comp Complexity) string {
	if routing.Enabled {
		desired := routing.Medium
		if comp == ComplexityLow {
			desired = routing.Low
		}
		if comp == ComplexityHigh {
			desired = routing.High
		}
		if desired != "" && agent.SupportsModel(desired) {
			return desired
		}
		var candidates []candidate
		for _, m := range modelsFor(*agent, comp) {
			candidates = append(candidates, candidate{agent: *agent, model: m, priced: m.InputCostPerMillion > 0 || m.OutputCostPerMillion > 0})
		}
		if len(candidates) > 0 {
			sortCandidates(candidates)
			return candidates[0].model.ID
		}
	}
	if agent.Model != "" {
		return agent.Model
	}
	return "default"
}
