package main

import (
	"fmt"
	"os"
)

// cmdPanels is deprecated: legacy multi-panel splits have been removed in favor of the full-screen unified TUI dashboard with SubChat.
func cmdPanels(args []string) {
	fmt.Fprintln(os.Stderr, "󰀦 Note: 'kagents panels' multi-window splits have been removed. Launching unified full-screen TUI...")
	cmdLaunch(args)
}
