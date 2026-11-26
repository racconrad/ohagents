package main

import (
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"

	"github.com/racconrad/ohagents/internal/config"
	"github.com/racconrad/ohagents/internal/safefile"
)

func cmdProviders(args []string) {
	sub := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		sub, args = args[0], args[1:]
	}
	fset := flag.NewFlagSet("providers "+sub, flag.ExitOnError)
	confPath := fset.String("config", config.GlobalConfigPath(), "Path to agents.yaml")
	plain := fset.Bool("plain", false, "list: tab-separated output for scripts")
	dryRun := fset.Bool("dry-run", false, "Print the files that would change without writing them")
	_ = fset.Parse(args)
	// Accept flags after the positional id list too: `providers set codex --dry-run`.
	ids := fset.Arg(0)
	if fset.NArg() > 0 {
		_ = fset.Parse(fset.Args()[1:])
	}
	safefile.SetDryRun(*dryRun)

	if sub == "list" {
		listProviders(*confPath, *plain)
		return
	}
	selected, err := parseProviderIDs(ids)
	exitOn(err)
	if len(selected) == 0 {
		exitOn(fmt.Errorf("usage: ohagents providers %s <ids> (ids: %s)", sub, providerIDList()))
	}
	in := setOf(selected)
	var want func(string, bool) bool
	var add []string
	switch sub {
	case "enable":
		want, add = func(app string, cur bool) bool { return cur || in[app] }, selected
	case "disable":
		want = func(app string, cur bool) bool { return cur && !in[app] }
	case "set":
		want, add = func(app string, _ bool) bool { return in[app] }, selected
	default:
		exitOn(fmt.Errorf("unknown providers subcommand %q (list | enable | disable | set)", sub))
	}
	notes, err := config.UpdateProviders(*confPath, want, add)
	printNotes(notes)
	exitOn(err)
	printFileChanges()
}

func listProviders(path string, plain bool) {
	states, err := config.ProviderStates(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		exitOn(err)
	}
	detected := detectedProviders(exec.LookPath)
	if !plain {
		if states == nil {
			fmt.Printf("No config at %s yet; run 'ohagents init --global'.\n", path)
		}
		fmt.Printf("%-10s %-10s %s\n", "PROVIDER", "CLI", "STATE")
	}
	for _, p := range config.Providers {
		cli := "missing"
		if p.Binary == "" {
			cli = "n/a"
		} else if detected[p.ID] {
			cli = "detected"
		}
		state := "absent"
		if on, ok := states[p.ID]; ok {
			state = map[bool]string{true: "enabled", false: "disabled"}[on]
		}
		if plain {
			fmt.Printf("%s\t%s\t%s\n", p.ID, cli, state)
		} else {
			fmt.Printf("%-10s %-10s %s\n", p.ID, cli, state)
		}
	}
}

func parseProviderIDs(raw string) ([]string, error) {
	ids := splitIDs(raw)
	for _, id := range ids {
		if !config.IsProvider(id) {
			return nil, fmt.Errorf("unknown provider %q (valid: %s)", id, providerIDList())
		}
	}
	return ids, nil
}

func splitIDs(raw string) []string {
	var ids []string
	for _, part := range strings.Split(raw, ",") {
		if p := strings.ToLower(strings.TrimSpace(part)); p != "" {
			ids = append(ids, p)
		}
	}
	return ids
}

func providerIDList() string {
	ids := make([]string, len(config.Providers))
	for i, p := range config.Providers {
		ids[i] = p.ID
	}
	return strings.Join(ids, ",")
}

func setOf(ids []string) map[string]bool {
	m := map[string]bool{}
	for _, id := range ids {
		m[id] = true
	}
	return m
}

func printNotes(notes []string) {
	for _, n := range notes {
		fmt.Printf("note: %s\n", n)
	}
}

// printFileChanges emits one "[file] <action>\t<path>" line per touched file; install.sh parses it.
func printFileChanges() {
	for _, c := range safefile.Journal() {
		fmt.Printf("[file] %s\t%s\n", c.Action, c.Path)
	}
}

func exitOn(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
