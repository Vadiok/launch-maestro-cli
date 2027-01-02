package cli

import (
	"context"
	"errors"
	"fmt"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/launcher"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

// RunConfig launches the commands of the configuration. The context carries
// the interruption of the tool: an interrupted run reports the commands it
// did not start and ends with an error, even when the interruption arrived
// after the last command was started.
func RunConfig(ctx context.Context, configPath string, restart bool) error {
	log := logger.New()

	cfg, err := config.Load(configPath)
	if err != nil {
		return fmt.Errorf("failed to load config: %w", err)
	}
	for _, warning := range cfg.Warnings {
		log.Warn(warning)
	}

	pidFile, err := pidStorePath(configPath)
	if err != nil {
		return err
	}

	runner := launcher.New(log, cfg, launcher.WithPIDStore(pidFile))

	// The launcher owns the launch guard: the store lock, the store
	// reload and the running-command check are performed by
	// LaunchAllWithOptions. The restart choice is passed to the launcher,
	// which stops the active commands and rechecks.
	if err := runner.LaunchAllWithOptions(ctx, launcher.LaunchOptions{Restart: restart}); err != nil {
		if errors.Is(err, launcher.ErrPIDStoreLoad) {
			return fmt.Errorf("refusing to launch: %w", err)
		}

		return fmt.Errorf("error running commands: %w", err)
	}

	log.Info("all commands started, shutting down")

	return nil
}
