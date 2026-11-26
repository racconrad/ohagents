package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/provider"
)

func cmdModels(args []string) {
	fs := flag.NewFlagSet("models", flag.ExitOnError)
	confPath := fs.String("config", "", "Path to agents.yaml (optional, uses global if omitted)")
	_ = fs.Parse(args)
	cfg, err := loadConfigOrExit(*confPath)
	if err != nil {
		os.Exit(1)
	}
	printModels(os.Stdout, cfg, provider.AvailableModels)
}

type modelLister func(config.AgentConfig) ([]provider.ModelInfo, bool, error)

// printModels shows, per provider, what the CLI offers and whether each configured model is one of them.
func printModels(out io.Writer, cfg *config.Config, list modelLister) {
	done := map[string]bool{}
	for _, agent := range cfg.Agents {
		if !agent.IsEnabled() || done[agent.App] {
			continue
		}
		done[agent.App] = true
		fmt.Fprintf(out, "%s\n", terminalText(agent.App))
		available, ok, err := list(agent)
		switch {
		case err != nil:
			fmt.Fprintf(out, "  cannot list models: %s\n", terminalText(err.Error()))
		case !ok:
			fmt.Fprintln(out, "  this provider cannot list its models")
		default:
			for _, m := range available {
				fmt.Fprintf(out, "  %-28s %s\n", terminalText(m.ID), effortText(m))
			}
		}
		for _, other := range cfg.Agents {
			if other.App == agent.App && other.IsEnabled() {
				printConfigured(out, other, available, ok && err == nil)
			}
		}
		fmt.Fprintln(out)
	}
}

func effortText(m provider.ModelInfo) string {
	if len(m.Efforts) == 0 {
		return ""
	}
	text := "effort: " + strings.Join(m.Efforts, ", ")
	if m.DefaultEffort != "" {
		text += " (default " + m.DefaultEffort + ")"
	}
	return text
}

func printConfigured(out io.Writer, agent config.AgentConfig, available []provider.ModelInfo, known bool) {
	fmt.Fprintf(out, "  configured for %s:\n", terminalText(agent.ID))
	for _, m := range agent.Models {
		note := modelNote(m, available, known)
		if note != "" {
			note = "  <- " + note
		}
		fmt.Fprintf(out, "    %-26s tier %-6s effort %-7s%s\n", terminalText(m.ID), m.Tier, orDash(m.Effort), note)
	}
}

// modelNote says what is wrong with a configured model against what the CLI offers, or "".
func modelNote(m config.ModelConfig, available []provider.ModelInfo, known bool) string {
	info := findModel(available, m.ID)
	switch {
	case m.ID == "default":
	case known && info == nil:
		return "not offered by this CLI"
	case m.Effort != "" && info != nil && len(info.Efforts) > 0 && !slices.Contains(info.Efforts, m.Effort):
		return "effort not supported"
	}
	return ""
}

func findModel(models []provider.ModelInfo, id string) *provider.ModelInfo {
	for i := range models {
		if models[i].ID == id {
			return &models[i]
		}
	}
	return nil
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
