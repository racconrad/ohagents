package router

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/racconrad/ohagents/internal/config"
)

var mentionPattern = regexp.MustCompile(`(?:^|\s)@([a-zA-Z0-9_-]+)\b`)

type candidate struct {
	agent  config.AgentConfig
	model  config.ModelConfig
	priced bool
}

func tierRank(tier string) int {
	switch tier {
	case "low":
		return 1
	case "medium":
		return 2
	case "high":
		return 3
	}
	return 0
}

func modelsFor(a config.AgentConfig, comp Complexity) []config.ModelConfig {
	if len(a.Models) == 0 {
		model := a.Model
		if model == "" {
			model = "default"
		}
		return []config.ModelConfig{{ID: model}}
	}
	var models []config.ModelConfig
	for _, m := range a.Models {
		if tierRank(m.Tier) >= tierRank(string(comp)) {
			models = append(models, m)
		}
	}
	return models
}

func sortCandidates(cs []candidate) {
	sort.SliceStable(cs, func(i, j int) bool {
		a, b := cs[i], cs[j]
		if a.priced != b.priced {
			return a.priced
		}
		costA, costB := a.model.InputCostPerMillion+a.model.OutputCostPerMillion, b.model.InputCostPerMillion+b.model.OutputCostPerMillion
		if costA != costB {
			return costA < costB
		}
		if tierRank(a.model.Tier) != tierRank(b.model.Tier) {
			return tierRank(a.model.Tier) < tierRank(b.model.Tier)
		}
		if a.model.Quality != b.model.Quality {
			return a.model.Quality > b.model.Quality
		}
		if a.agent.ID != b.agent.ID {
			return a.agent.ID < b.agent.ID
		}
		return a.model.ID < b.model.ID
	})
}

func SelectWorker(cfg *config.Config, prompt string, eligible func(config.AgentConfig) bool) (config.AgentConfig, string, string, error) {
	return SelectWorkerFor(cfg, prompt, ClassifyComplexity(prompt), "", eligible)
}

func SelectWorkerFor(cfg *config.Config, prompt string, comp Complexity, modelOverride string, eligible func(config.AgentConfig) bool) (config.AgentConfig, string, string, error) {
	if comp == "" {
		comp = ClassifyComplexity(prompt)
	}
	if tierRank(string(comp)) == 0 {
		return config.AgentConfig{}, "", "", fmt.Errorf("invalid task complexity %q", comp)
	}
	target := ""
	trimmed := strings.TrimSpace(prompt)
	if strings.HasPrefix(trimmed, "@") {
		if m := mentionPattern.FindStringSubmatch(trimmed); len(m) > 1 {
			target = m[1]
		}
	} else if matches := mentionPattern.FindAllStringSubmatch(prompt, -1); len(matches) > 0 {
		target = matches[0][1]
	}
	var cs []candidate
	for _, a := range cfg.Agents {
		if (target != "" && a.ID != target) || (target == "" && a.Role != "worker") || a.Role == "monitor" || !a.IsEnabled() || (eligible != nil && !eligible(a)) {
			continue
		}
		if modelOverride != "" && !a.SupportsModel(modelOverride) {
			continue
		}
		for _, m := range modelsFor(a, comp) {
			if modelOverride != "" && (m.ID != modelOverride || m.Tier == "") {
				continue
			}
			if modelOverride == "" && !cfg.ModelRouting.Enabled && m.ID != SelectModel(&a, &cfg.ModelRouting, comp) {
				continue
			}
			cs = append(cs, candidate{agent: a, model: m, priced: m.InputCostPerMillion > 0 || m.OutputCostPerMillion > 0})
		}
	}
	if len(cs) == 0 && target != "" && modelOverride == "" {
		for _, a := range cfg.Agents {
			if a.ID == target && a.IsEnabled() && (eligible == nil || eligible(a)) {
				var bestModel config.ModelConfig
				var bestRank int = -1
				for _, m := range a.Models {
					r := tierRank(m.Tier)
					if r > bestRank {
						bestRank = r
						bestModel = m
					}
				}
				if bestRank >= tierRank(string(comp))-1 {
					if bestModel.ID == "" {
						modelID := a.Model
						if modelID == "" {
							modelID = "default"
						}
						bestModel = config.ModelConfig{ID: modelID}
					}
					cs = append(cs, candidate{agent: a, model: bestModel, priced: bestModel.InputCostPerMillion > 0 || bestModel.OutputCostPerMillion > 0})
					break
				}
			}
		}
	}
	if len(cs) == 0 && target == "" && modelOverride == "" {
		fallbackComp := Complexity("")
		if comp == ComplexityHigh {
			fallbackComp = ComplexityMedium
		}
		if fallbackComp != "" {
			for _, a := range cfg.Agents {
				if a.Role != "worker" || a.Role == "monitor" || !a.IsEnabled() || (eligible != nil && !eligible(a)) {
					continue
				}
				for _, m := range modelsFor(a, fallbackComp) {
					cs = append(cs, candidate{agent: a, model: m, priced: m.InputCostPerMillion > 0 || m.OutputCostPerMillion > 0})
				}
			}
		}
	}
	if len(cs) == 0 {
		if modelOverride != "" {
			return config.AgentConfig{}, "", "", fmt.Errorf("no eligible agent has model %q with a sufficient declared tier", modelOverride)
		}
		if target != "" {
			return config.AgentConfig{}, "", "", fmt.Errorf("agent %q is unavailable or has no capable configured model", target)
		}
		return config.AgentConfig{}, "", "", fmt.Errorf("no available worker has a capable configured model")
	}
	sortCandidates(cs)
	chosen := cs[0]
	reason := fmt.Sprintf("%s complexity; configured model", comp)
	if chosen.model.Tier != "" {
		reason += fmt.Sprintf(" tier %s", chosen.model.Tier)
	} else {
		reason += "; capability not declared"
	}
	if modelOverride != "" {
		reason += "; explicit model " + modelOverride
	}
	if chosen.priced {
		reason += "; lowest configured input/output rate sum"
	} else {
		reason += "; price unknown, deterministic tier/quality selection"
	}
	if target != "" {
		reason += "; explicit @" + target
	}
	return chosen.agent, chosen.model.ID, strings.TrimSpace(reason), nil
}
