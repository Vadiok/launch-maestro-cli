package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"

	"github.com/vadiok/launch-maestro-cli/internal/launcher"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

// StatusCmd prints the tracked running processes of the configuration.
func StatusCmd(_ context.Context, args []string, globalConfigPath string) error {
	statusFlags := flag.NewFlagSet("status", flag.ContinueOnError)
	configPath := configFlag(statusFlags, globalConfigPath, "Path to YAML configuration file")
	helpRequested, err := parseSubcommandFlags(statusFlags, args)
	if helpRequested || err != nil {
		return err
	}
	if *configPath == "" {
		*configPath = defaultConfigPath
	}

	log := logger.New()

	pidFile, err := pidStorePath(*configPath)
	if err != nil {
		return err
	}

	store := launcher.NewPIDStore(pidFile, log)
	if err := store.Load(); err != nil {
		return fmt.Errorf("failed to load pid store: %w", err)
	}

	states := store.States()

	statuses := make([]procStatus, 0, len(states))
	for name, state := range states {
		if state != launcher.LivenessTracked && state != launcher.LivenessUnverifiable {
			continue
		}

		pid, _ := store.Get(name)
		statuses = append(statuses, procStatus{name: name, pid: pid, state: state})
	}
	sort.Slice(statuses, func(i, j int) bool {
		return statuses[i].name < statuses[j].name
	})

	//nolint:contextcheck // The pid store prune chain does not take a context; threading it is tracked separately.
	pruneStopped(store, states)

	if len(statuses) == 0 {
		_, _ = fmt.Fprint(os.Stdout, "no running processes\n")

		return nil
	}

	printStatusTable(os.Stdout, statuses)

	return nil
}

// procStatus is a row of the status table.
type procStatus struct {
	name  string
	pid   int
	state launcher.LivenessState
}

// pruneStopped deletes the entries of the processes that are gone or
// whose identifier was reused, so stale entries do not pile up.
// Unverifiable entries are kept, because their process may still be
// alive.
func pruneStopped(store *launcher.PIDStore, states map[string]launcher.LivenessState) {
	for name, state := range states {
		if state != launcher.LivenessGone && state != launcher.LivenessReused {
			continue
		}

		store.PruneNotRunning(name)
	}
}

// printStatusTable renders the status table for the tracked processes.
func printStatusTable(out io.Writer, statuses []procStatus) {
	headers := []string{"NAME", "PID", "STATUS"}
	rows := make([][]string, 0, len(statuses))
	for _, s := range statuses {
		status := "running"
		if s.state == launcher.LivenessUnverifiable {
			status = "unverifiable"
		}
		rows = append(rows, []string{s.name, strconv.Itoa(s.pid), status})
	}

	renderTable(out, headers, rows)
}
