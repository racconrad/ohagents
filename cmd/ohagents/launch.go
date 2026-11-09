package main

import (
	"context"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"time"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/hub"
	"github.com/racconrad/ohagents/internal/ui"
)

func cmdLaunch(args []string) {
	fs := flag.NewFlagSet("launch", flag.ExitOnError)
	confPath := fs.String("config", "", "Path to agents.yaml (optional, uses global if omitted)")
	standalone := fs.Bool("standalone", false, "Disable pane control when starting a new hub")
	_ = fs.Parse(args)

	runUnifiedApp(*confPath, *standalone)
}

func runUnifiedApp(confPath string, standalone bool) {
	_, hubURL, stop, err := startHub(confPath, standalone)
	if err != nil {
		fmt.Fprintf(os.Stderr, "%v\n", err)
		os.Exit(1)
	}
	stop = once(stop)
	stopOnSignal(stop)
	uiErr := ui.RunDashboard(hubURL)
	stop()
	if uiErr != nil {
		fmt.Fprintf(os.Stderr, "Dashboard error: %v\n", uiErr)
		os.Exit(1)
	}
}

// startHub reuses a running hub or starts one in this process. stop shuts down only a hub it started.
// cfg is nil when a hub was already running and the config could not be loaded.
func startHub(confPath string, standalone bool) (cfg *config.Config, hubURL string, stop func(), err error) {
	cfg, loadErr := config.Load(confPath)
	if loadErr == nil && standalone {
		cfg.Kitty.Socket = ""
	}
	hubAddr := "127.0.0.1:9099"
	if loadErr == nil && cfg.Hub.Listen != "" {
		hubAddr = cfg.Hub.Listen
	}
	hubURL = "http://" + hubAddr
	healthy := func() bool {
		resp, err := (&http.Client{Timeout: 300 * time.Millisecond}).Get(hubURL + "/health")
		if resp != nil {
			_ = resp.Body.Close()
		}
		return err == nil && resp.StatusCode == 200
	}
	if healthy() {
		return cfg, hubURL, func() {}, nil
	}
	if loadErr != nil {
		return nil, "", nil, fmt.Errorf("Error loading configuration: %w", loadErr)
	}
	listener, err := net.Listen("tcp", hubAddr)
	if err != nil {
		return nil, "", nil, fmt.Errorf("Cannot start hub on %s: %w", hubAddr, err)
	}
	server := hub.NewServer(cfg)
	go func() {
		if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
			fmt.Fprintf(os.Stderr, "[hub error] %v\n", err)
		}
	}()
	for i := 0; i < 20; i++ {
		time.Sleep(25 * time.Millisecond)
		if healthy() {
			stop = func() {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				_ = server.Shutdown(ctx)
				_ = listener.Close()
			}
			return cfg, hubURL, stop, nil
		}
	}
	_ = listener.Close()
	return nil, "", nil, fmt.Errorf("Hub started but not responding on %s", hubURL)
}
