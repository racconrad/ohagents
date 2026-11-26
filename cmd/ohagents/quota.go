package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/racconrad/ohagents/internal/config"
)

func cmdQuota(args []string) {
	if len(args) == 0 {
		printQuotaHelp()
		return
	}
	sub := args[0]
	switch sub {
	case "approve":
		cmdQuotaApprove(args[1:])
	case "status":
		cmdQuotaStatus(args[1:])
	case "help", "--help", "-h":
		printQuotaHelp()
	default:
		fmt.Fprintf(os.Stderr, "unknown quota subcommand %q\n\n", sub)
		printQuotaHelp()
		os.Exit(1)
	}
}

func printQuotaHelp() {
	fmt.Println(`Usage:
  ohagents quota approve [--hub <url>] <task-id>   Approve a quota-held task via interactive terminal
  ohagents quota status [--config <path>]          Inspect weekly quota reserve settings`)
}

func cmdQuotaApprove(args []string) {
	fs := flag.NewFlagSet("quota approve", flag.ExitOnError)
	hubAddr := fs.String("hub", os.Getenv("OHAGENTS_HUB"), "Hub address (default: http://127.0.0.1:9099)")
	_ = fs.Parse(args)

	taskID := strings.TrimSpace(fs.Arg(0))
	if taskID == "" {
		fmt.Fprintln(os.Stderr, "error: task-id is required: ohagents quota approve [--hub <url>] <task-id>")
		os.Exit(1)
	}

	// Validate hub address before prompting for any secret approval token.
	// Never send secret to remote or redirect. Use 127.0.0.1 for custom ports.
	rawHub := hubAddress(*hubAddr)
	parsedURL, err := url.Parse(rawHub)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: invalid hub address: %v\n", err)
		os.Exit(1)
	}

	if parsedURL.Scheme != "http" && parsedURL.Scheme != "https" {
		fmt.Fprintf(os.Stderr, "error: hub scheme must be http or https, got %q\n", parsedURL.Scheme)
		os.Exit(1)
	}
	if parsedURL.User != nil {
		fmt.Fprintln(os.Stderr, "error: hub address must not contain user credentials")
		os.Exit(1)
	}
	if parsedURL.Path != "" && parsedURL.Path != "/" {
		fmt.Fprintf(os.Stderr, "error: hub address must not contain path, got %q\n", parsedURL.Path)
		os.Exit(1)
	}
	if parsedURL.RawQuery != "" || parsedURL.Fragment != "" {
		fmt.Fprintln(os.Stderr, "error: hub address must not contain query or fragment")
		os.Exit(1)
	}

	host := parsedURL.Hostname()
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		fmt.Fprintf(os.Stderr, "error: hub address must be a literal loopback IP (e.g. 127.0.0.1 for custom ports), got %q\n", host)
		os.Exit(1)
	}

	// Interactive controlling terminal requirement
	if !term.IsTerminal(os.Stdin.Fd()) {
		fmt.Fprintln(os.Stderr, "error: interactive controlling terminal required for quota approval")
		os.Exit(1)
	}

	fmt.Print("Approval token: ")
	tokenBytes, err := term.ReadPassword(os.Stdin.Fd())
	fmt.Println()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error reading token: %v\n", err)
		os.Exit(1)
	}
	defer func() {
		for i := range tokenBytes {
			tokenBytes[i] = 0
		}
	}()

	token := strings.TrimSpace(string(tokenBytes))
	if token == "" {
		fmt.Fprintln(os.Stderr, "error: approval token cannot be empty")
		os.Exit(1)
	}

	// Dedicated HTTP client: 5s timeout, direct Transport (Proxy nil), ErrUseLastResponse on redirect
	client := &http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			Proxy: nil,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	endpoint := fmt.Sprintf("%s://%s/quota/approve", parsedURL.Scheme, parsedURL.Host)
	body, _ := json.Marshal(map[string]string{
		"task_id": taskID,
		"token":   token,
	})

	resp, err := client.Post(endpoint, "application/json", bytes.NewReader(body))
	if err != nil {
		fmt.Fprintf(os.Stderr, "error connecting to hub (%s): %v\n", endpoint, err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	respData, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		msg := strings.TrimSpace(string(respData))
		fmt.Fprintf(os.Stderr, "quota approval failed (%d): %s\n", resp.StatusCode, msg)
		os.Exit(1)
	}

	var out struct {
		Status   string `json:"status"`
		TaskID   string `json:"task_id"`
		Provider string `json:"provider"`
	}
	_ = json.Unmarshal(respData, &out)
	fmt.Printf("Task %s quota override approved for provider %s. Dispatch unblocked.\n", out.TaskID, out.Provider)
}

func cmdQuotaStatus(args []string) {
	fs := flag.NewFlagSet("quota status", flag.ExitOnError)
	confPath := fs.String("config", config.GlobalConfigPath(), "Path to agents.yaml")
	_ = fs.Parse(args)

	cfg, err := config.Load(*confPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "cannot load config (%s): %v\n", *confPath, err)
		os.Exit(1)
	}

	fmt.Println("Weekly Quota Reserve Configuration:")
	fmt.Printf("  Enabled:               %t\n", cfg.WeeklyQuota.Enabled)
	fmt.Printf("  Min Remaining Reserve: %.1f%%\n", cfg.WeeklyQuota.EffectiveMinRemainingPct())
	fmt.Printf("  Protected Providers:   %v\n", cfg.WeeklyQuota.Providers)
	hasToken := cfg.WeeklyQuota.ApprovalTokenHash != ""
	fmt.Printf("  Approval Token Hash:   %t (configured: %t)\n", hasToken, hasToken)
}
