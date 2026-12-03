// Package api provides a public API for managing launch-maestro configuration.
// It is intentionally located outside internal/ so that other Go modules
// (for example, a Wails GUI) can import it.
package api

import (
	"context"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/launcher"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

// Config is an alias for config.Config so API consumers do not need to import
// the internal config package directly.
type Config = config.Config

// Command is an alias for config.Command.
type Command = config.Command

// StringOrList is an alias for config.StringOrList.
type StringOrList = config.StringOrList

// DelaySeconds is an alias for config.DelaySeconds.
type DelaySeconds = config.DelaySeconds

// TimeoutSeconds is an alias for config.TimeoutSeconds.
type TimeoutSeconds = config.TimeoutSeconds

// LoadConfig reads and parses a YAML configuration file from the given path.
func LoadConfig(path string) (*Config, error) {
	return config.Load(path)
}

// NewConfig creates a new empty configuration.
func NewConfig() *Config {
	return &Config{}
}

// SaveConfig writes the configuration to a YAML file at the given path.
func SaveConfig(cfg *Config, path string) error {
	return cfg.Save(path)
}

// AddCommand appends a command to the configuration and validates the result.
// It returns an error if the name or cmd is missing, if a command with the
// same name already exists, or if the dependencies are invalid.
func AddCommand(cfg *Config, cmd Command) error {
	return cfg.AddCommand(cmd)
}

// RemoveCommand removes a command by name from the configuration.
// It returns an error if no command with the given name exists.
func RemoveCommand(cfg *Config, name string) error {
	return cfg.RemoveCommand(name)
}

// Runner runs commands from a configuration.
type Runner struct {
	launcher *launcher.Launcher
}

// NewRunner creates a new Runner for the given configuration.
func NewRunner(cfg *Config) *Runner {
	return &Runner{
		launcher: launcher.New(logger.New(), cfg),
	}
}

// Run launches all commands from the configuration.
// The context can be used to cancel the operation.
func (r *Runner) Run(ctx context.Context) error {
	return r.launcher.LaunchAll(ctx)
}

// GetPIDs returns the PIDs of the started processes.
func (r *Runner) GetPIDs() map[string]int {
	return r.launcher.GetPIDs()
}
