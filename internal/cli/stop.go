package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/vadiok/launch-maestro-cli/internal/launcher"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

// StopCmd stops a single tracked command of the configuration.
func StopCmd(ctx context.Context, args []string, globalConfigPath string) error {
	stopFlags := flag.NewFlagSet("stop", flag.ContinueOnError)
	configPath := configFlag(stopFlags, globalConfigPath, "Path to YAML configuration file")
	name := stopFlags.String("name", "", "Command name to stop")
	forceUnverified := stopFlags.Bool("force-unverified", false,
		"Stop the process even when its identity cannot be verified")
	helpRequested, err := parseSubcommandFlags(stopFlags, args)
	if helpRequested || err != nil {
		return err
	}
	if *configPath == "" {
		*configPath = defaultConfigPath
	}

	if *name == "" {
		return NewUsageError(ErrNameFlagRequired)
	}

	log := logger.New()

	pidFile, err := pidStorePath(*configPath)
	if err != nil {
		return err
	}

	store := launcher.NewPIDStore(pidFile, log)
	if loadErr := store.Load(); loadErr != nil {
		return fmt.Errorf("failed to load pid store: %w", loadErr)
	}

	stopOptions := launcher.StopOptions{AllowUnverified: *forceUnverified}
	result, err := store.Stop(ctx, *name, stopOptions)
	if err != nil {
		// A command that is not tracked is a routine situation, not an
		// operator error: it is reported as a warning and the invocation
		// ends successfully.
		if errors.Is(err, launcher.ErrCommandNotTracked) {
			log.Warn("command is not tracked", "name", *name)

			return nil
		}

		return err
	}

	// Only a process that was actually signaled and stopped is reported on
	// standard output: a process left untouched already warned and stays
	// tracked, while an already-gone process was logged as already stopped.
	if result != launcher.StopResultStopped {
		return nil
	}

	_, _ = fmt.Fprintf(os.Stdout, "command %q stopped\n", *name)

	return nil
}
