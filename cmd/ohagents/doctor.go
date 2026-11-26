package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/mcp"
	"github.com/racconrad/ohagents/internal/provider"
)

type doctorAgentStatus struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Model    string `json:"model"`
	Status   string `json:"status"` // ready | disabled | unavailable
	Error    string `json:"error,omitempty"`
}

type doctorToolStatus struct {
	Name        string `json:"name"`
	Status      string `json:"status"` // ready | missing
	Required    bool   `json:"required,omitempty"`
	Description string `json:"description,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

type doctorReport struct {
	Version      string              `json:"version"`
	BinaryInPath bool                `json:"binary_in_path"`
	ConfigSource string              `json:"config_source"`
	Orchestrator string              `json:"orchestrator"`
	HubAddress   string              `json:"hub_address"`
	HubStatus    string              `json:"hub_status"` // running | available | conflict
	MCPTools     int                 `json:"mcp_tools"`
	MCPReady     bool                `json:"mcp_ready"`
	Clients      []mcp.ClientStatus  `json:"clients"`
	Agents       []doctorAgentStatus `json:"agents"`
	GeneralRules int                 `json:"general_rules"`
	Tools        []doctorToolStatus  `json:"tools,omitempty"`
	Healthy      bool                `json:"healthy"`
}

type doctorEnv struct {
	checkAgent func(config.AgentConfig) error
	lookPath   func(string) (string, error)
	homeDir    string
	checkHub   func(addr string) (status string, detail string, err error)
	checkMCP   func() (int, error)
}

func defaultDoctorEnv() doctorEnv {
	home, _ := os.UserHomeDir()
	return doctorEnv{
		checkAgent: provider.Check,
		lookPath:   exec.LookPath,
		homeDir:    home,
		checkHub:   probeHubAddress,
		checkMCP:   func() (int, error) { return mcp.SelfCheck(version) },
	}
}

func cmdDoctor(args []string) {
	fs := flag.NewFlagSet("doctor", flag.ExitOnError)
	confPath := fs.String("config", "", "Path to agents.yaml (optional, uses local or global config)")
	jsonOut := fs.Bool("json", false, "Output diagnostic report as JSON")
	_ = fs.Parse(args)
	cfg, err := loadConfigOrExit(*confPath)
	if err != nil {
		os.Exit(1)
	}
	if err := diagnoseWithEnv(cfg, os.Stdout, *jsonOut, defaultDoctorEnv()); err != nil {
		os.Exit(1)
	}
}

// diagnose keeps backwards compatibility for existing unit tests.
func diagnose(cfg *config.Config, out io.Writer, check func(config.AgentConfig) error) error {
	env := defaultDoctorEnv()
	env.checkAgent = check
	env.checkHub = func(string) (string, string, error) { return "available", "port free", nil }
	return diagnoseWithEnv(cfg, out, false, env)
}

func diagnoseWithEnv(cfg *config.Config, out io.Writer, asJSON bool, env doctorEnv) error {
	if env.lookPath == nil {
		env.lookPath = exec.LookPath
	}
	if env.checkMCP == nil {
		env.checkMCP = func() (int, error) { return mcp.SelfCheck(version) }
	}
	if env.checkHub == nil {
		env.checkHub = probeHubAddress
	}

	var failures []error

	model := cfg.Orchestrator.Model
	if model == "" {
		for _, a := range cfg.Agents {
			if a.ID == cfg.Orchestrator.AgentID {
				model = a.Model
			}
		}
	}
	if model == "" {
		model = "default"
	}

	hubAddr := cfg.Hub.Listen
	if hubAddr == "" {
		hubAddr = "127.0.0.1:9099"
	}
	hubStatus, hubDetail, hubErr := env.checkHub(hubAddr)
	if hubErr != nil {
		failures = append(failures, hubErr)
	}

	mcpTools, mcpErr := env.checkMCP()
	if mcpErr != nil {
		failures = append(failures, fmt.Errorf("mcp self-check failed: %w", mcpErr))
	}

	_, binErr := env.lookPath("ohagents")
	binInPath := binErr == nil

	var clients []mcp.ClientStatus
	if env.homeDir != "" {
		clients = mcp.DetectClients(env.homeDir, env.lookPath)
	}

	agentStatuses := make([]doctorAgentStatus, 0, len(cfg.Agents))
	for _, a := range cfg.Agents {
		if !a.IsEnabled() {
			agentStatuses = append(agentStatuses, doctorAgentStatus{ID: a.ID, Provider: a.App, Model: a.Model, Status: "disabled"})
			continue
		}
		if err := env.checkAgent(a); err != nil {
			agentStatuses = append(agentStatuses, doctorAgentStatus{ID: a.ID, Provider: a.App, Model: a.Model, Status: "unavailable", Error: terminalText(err.Error())})
			failures = append(failures, err)
			continue
		}
		agentStatuses = append(agentStatuses, doctorAgentStatus{ID: a.ID, Provider: a.App, Model: a.Model, Status: "ready"})
	}

	toolStatuses := make([]doctorToolStatus, 0, len(cfg.Rules.Tools))
	for _, tool := range cfg.Rules.Tools {
		st := doctorToolStatus{Name: tool.Name, Status: "ready", Required: tool.Required, Description: tool.Description}
		if st.Description == "" {
			st.Description = tool.Rule
		}
		if tool.Command != "" {
			if _, err := env.lookPath(tool.Command); err != nil {
				st.Status = "missing"
				st.Reason = "command not in PATH"
				if tool.Required {
					failures = append(failures, fmt.Errorf("required tool %s missing: %s", tool.Name, err))
				}
			}
		}
		if st.Status == "ready" && tool.File != "" && cfg.Project.Root != "" {
			if _, err := os.Stat(filepath.Join(cfg.Project.Root, tool.File)); err != nil {
				st.Status = "missing"
				st.Reason = tool.File + " not found in project"
				if tool.Required {
					failures = append(failures, fmt.Errorf("required tool %s file missing: %s", tool.Name, tool.File))
				}
			}
		}
		toolStatuses = append(toolStatuses, st)
	}

	configSource := cfg.Source
	if configSource == "" {
		configSource = "in-memory defaults"
	}

	report := doctorReport{
		Version:      version,
		BinaryInPath: binInPath,
		ConfigSource: configSource,
		Orchestrator: fmt.Sprintf("%s (%s)", cfg.Orchestrator.AgentID, model),
		HubAddress:   hubAddr,
		HubStatus:    hubStatus,
		MCPTools:     mcpTools,
		MCPReady:     mcpErr == nil,
		Clients:      clients,
		Agents:       agentStatuses,
		GeneralRules: len(cfg.Rules.General),
		Tools:        toolStatuses,
		Healthy:      len(failures) == 0,
	}

	if asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
		return errors.Join(failures...)
	}

	fmt.Fprintln(out, "Executable/protocol readiness only; authentication is not checked.")
	fmt.Fprintln(out, "No provider prompts are sent and no model usage is requested.")
	fmt.Fprintf(out, "Binary: ohagents %s | in PATH: %t | config: %s\n", version, binInPath, configSource)
	fmt.Fprintf(out, "Orchestrator: %s | model: %s | enabled: %t | parallel: %d | steps: %d\n", cfg.Orchestrator.AgentID, model, cfg.Orchestrator.Enabled, cfg.Orchestrator.MaxParallel, cfg.Orchestrator.MaxSteps)
	fmt.Fprintf(out, "Hub: [%s] %s (%s)\n", hubStatus, hubAddr, hubDetail)
	if mcpErr != nil {
		fmt.Fprintf(out, "MCP: [error] %v\n", mcpErr)
	} else {
		fmt.Fprintf(out, "MCP: [ready] stdio JSON-RPC 2.0 (%d tools)\n", mcpTools)
	}

	fmt.Fprintln(out, "\nAgents:")
	for _, a := range agentStatuses {
		switch a.Status {
		case "disabled":
			fmt.Fprintf(out, "  [disabled] %s\n", a.ID)
		case "unavailable":
			fmt.Fprintf(out, "  [unavailable] %s: %s\n", a.ID, a.Error)
		default:
			fmt.Fprintf(out, "  [ready] %s | provider: %s | model: %s\n", a.ID, a.Provider, a.Model)
		}
	}

	var unregistered []string
	if len(clients) > 0 {
		fmt.Fprintln(out, "\nNative AI Clients (MCP):")
		for _, c := range clients {
			if !c.Detected {
				continue
			}
			switch {
			case c.Error != "":
				fmt.Fprintf(out, "  [error] %s (%s): %s\n", c.Name, c.ConfigPath, c.Error)
			case c.Registered:
				fmt.Fprintf(out, "  [registered] %s (%s)\n", c.Name, c.ConfigPath)
			default:
				fmt.Fprintf(out, "  [not registered] %s (%s)\n", c.Name, c.ConfigPath)
				unregistered = append(unregistered, c.ID)
			}
		}
		if len(unregistered) > 0 {
			fmt.Fprintln(out, "  Hint: run 'ohagents mcp install' to register ohagents automatically.")
		}
	}

	if len(cfg.Rules.General) > 0 || len(toolStatuses) > 0 {
		fmt.Fprintf(out, "\nConfigured Rules & Tools (%d general rules):\n", len(cfg.Rules.General))
		for _, t := range toolStatuses {
			if t.Reason != "" {
				fmt.Fprintf(out, "  [%s] %s - %s (%s)\n", t.Status, t.Name, t.Description, t.Reason)
			} else {
				fmt.Fprintf(out, "  [%s] %s - %s\n", t.Status, t.Name, t.Description)
			}
		}
	}

	return errors.Join(failures...)
}

func probeHubAddress(addr string) (string, string, error) {
	client := &http.Client{Timeout: 300 * time.Millisecond}
	resp, err := client.Get("http://" + addr + "/health")
	if err == nil {
		defer resp.Body.Close()
		var health struct {
			Status       string `json:"status"`
			ActiveLeader string `json:"active_leader"`
		}
		if resp.StatusCode == http.StatusOK && json.NewDecoder(resp.Body).Decode(&health) == nil && health.Status == "ok" {
			return "running", "active leader: " + health.ActiveLeader, nil
		}
		return "conflict", fmt.Sprintf("HTTP %d from non-ohagents service", resp.StatusCode), fmt.Errorf("hub port %s occupied by another service", addr)
	}
	ln, lerr := net.Listen("tcp", addr)
	if lerr != nil {
		return "conflict", lerr.Error(), fmt.Errorf("hub port %s unavailable: %w", addr, lerr)
	}
	_ = ln.Close()
	return "available", "port free", nil
}
