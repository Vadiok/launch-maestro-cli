package cli

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/launcher"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

// StopAllCmd stops every tracked process of the configuration.
func StopAllCmd(ctx context.Context, args []string, globalConfigPath string) error {
	helpRequested, configPath, err := parseStopAllFlags(args, globalConfigPath)
	if helpRequested || err != nil {
		return err
	}

	log := logger.New()

	pidFile, err := pidStorePath(configPath)
	if err != nil {
		return err
	}

	report, err := stopAllProcesses(ctx, log, configPath, pidFile)
	if err != nil {
		return err
	}

	return StopAllOutput(log, report)
}

func parseStopAllFlags(args []string, globalConfigPath string) (bool, string, error) {
	stopAllFlags := flag.NewFlagSet("stop-all", flag.ContinueOnError)
	configPath := configFlag(stopAllFlags, globalConfigPath, "Path to YAML configuration file")
	helpRequested, err := parseSubcommandFlags(stopAllFlags, args)
	if helpRequested || err != nil {
		return helpRequested, "", err
	}

	if *configPath == "" {
		*configPath = defaultConfigPath
	}

	return false, *configPath, nil
}

func stopAllProcesses(ctx context.Context, log *slog.Logger, configPath, pidFile string) (launcher.StopAllReport, error) {
	cfg, cfgErr := config.Load(configPath)
	if cfgErr != nil {
		log.Warn("failed to load config, stopping the tracked processes without dependency order", "error", cfgErr)

		return stopWithoutConfig(ctx, log, pidFile)
	}

	return stopWithConfig(ctx, log, cfg, pidFile)
}

func stopWithoutConfig(ctx context.Context, log *slog.Logger, pidFile string) (launcher.StopAllReport, error) {
	store := launcher.NewPIDStore(pidFile, log)
	if err := store.Load(); err != nil {
		return launcher.StopAllReport{}, fmt.Errorf("failed to load pid store: %w", err)
	}
	report, err := store.StopAll(ctx, launcher.StopOptions{})
	if err != nil {
		return launcher.StopAllReport{}, err
	}

	return report, nil
}

func stopWithConfig(ctx context.Context, log *slog.Logger, cfg *config.Config, pidFile string) (launcher.StopAllReport, error) {
	runner := launcher.New(log, cfg, launcher.WithPIDStore(pidFile))
	report, err := runner.StopAll(ctx, launcher.StopOptions{})
	if err != nil {
		return launcher.StopAllReport{}, err
	}

	return report, nil
}

// StopAllOutput reports the result of stop-all on standard output. It is
// exported for the cmd package compatibility shim (REF-10, research.md R1).
func StopAllOutput(log *slog.Logger, report launcher.StopAllReport) error {
	tracked := report.Total()
	// Nothing was tracked, so there is nothing to stop: the result line is
	// not printed, because it would claim a success that did not happen.
	if tracked == 0 {
		log.Info("no tracked processes, nothing to stop")

		return nil
	}

	// Processes left untouched (identity unverified) are reported together
	// with any stopped/gone counts so the full picture is visible.
	if report.LeftUntouched > 0 {
		return stopAllOutputWithUntouched(report, tracked)
	}

	// Report accurately: distinguish between processes that were just
	// stopped and processes that were already gone.
	switch {
	case report.Stopped > 0 && report.Gone > 0:
		_, _ = fmt.Fprintf(os.Stdout, "%d commands stopped, %d were already stopped\n", report.Stopped, report.Gone)
	case report.Stopped > 0:
		_, _ = fmt.Fprint(os.Stdout, "all commands stopped\n")
	case report.Gone > 0:
		_, _ = fmt.Fprint(os.Stdout, "nothing to stop, all tracked processes already exited\n")
	}

	return nil
}

// stopAllOutputWithUntouched reports all three counts (Stopped, Gone,
// LeftUntouched) together when some processes were left untouched because
// their identity could not be verified (T060, BUG-08).
func stopAllOutputWithUntouched(report launcher.StopAllReport, tracked int) error {
	var parts []string
	if report.Stopped > 0 {
		parts = append(parts, fmt.Sprintf("%d commands stopped", report.Stopped))
	}
	if report.Gone > 0 {
		parts = append(parts, fmt.Sprintf("%d were already stopped", report.Gone))
	}
	parts = append(parts, fmt.Sprintf("%d of %d commands were not stopped", report.LeftUntouched, tracked))

	_, _ = fmt.Fprint(os.Stdout, strings.Join(parts, ", "), "\n")

	return nil
}
