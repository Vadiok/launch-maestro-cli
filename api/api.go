// Package api provides a public API for managing launch-maestro configuration.
// It is intentionally located outside internal/ so that other Go modules
// (for example, a Wails GUI) can import it.
package api

import (
	"context"
	"io"
	"log/slog"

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

// HealthCheck is an alias for config.HealthCheck, so API consumers can
// configure a readiness probe for a command.
type HealthCheck = config.HealthCheck

// LoadConfig reads and parses a YAML configuration file from the given path.
// Environment variables are expanded and the defaults are applied, so the
// result is ready to be launched.
//
// To edit a configuration, use LoadConfigRaw, add or remove commands and
// save the result: LoadConfig replaces the ${VAR} placeholders of the file
// with the values of the current environment.
func LoadConfig(path string) (*Config, error) {
	return config.Load(path)
}

// LoadConfigRaw reads and parses a YAML configuration file from the given
// path without expanding environment variables and without applying the
// defaults. It is meant for editing a configuration: the ${VAR} placeholders
// of the file are kept, so saving the result does not bake the values of the
// current environment into the file.
func LoadConfigRaw(path string) (*Config, error) {
	return config.LoadRaw(path)
}

// NewConfig creates a new empty configuration.
func NewConfig() *Config {
	return &Config{}
}

// SaveConfig writes the configuration to a YAML file at the given path.
// It is the last step of the load, edit and save flow: load the file with
// LoadConfigRaw, change it with AddCommand or RemoveCommand and save it with
// SaveConfig.
func SaveConfig(cfg *Config, path string) error {
	return cfg.Save(path)
}

// Validate checks the configuration and returns an error if it is invalid
// (for example, a missing command name, a duplicate name, an unknown
// dependency or a dependency cycle). Non-fatal warnings are ignored; use
// config.Load to inspect them.
func Validate(cfg *Config) error {
	_, err := cfg.Validate()

	return err
}

// Order returns the command names in launch order, so that dependencies come
// before the commands that depend on them. It returns an error if a
// dependency cycle is detected. It does not start any process.
func Order(cfg *Config) ([]string, error) {
	ordered, err := cfg.TopologicalOrder()
	if err != nil {
		return nil, err
	}

	names := make([]string, 0, len(ordered))
	for _, cmd := range ordered {
		names = append(names, cmd.Name)
	}

	return names, nil
}

// AddCommand appends a command to the configuration and validates the result.
// It returns an error if the name or cmd is missing, if a command with the
// same name already exists, or if the dependencies are invalid.
func AddCommand(cfg *Config, cmd Command) error {
	return cfg.AddCommand(cmd)
}

// RemoveCommand removes a command by name from the configuration. When
// cascade is true, all commands that depend on the removed command (directly
// or transitively) are removed as well.
func RemoveCommand(cfg *Config, name string, cascade bool) error {
	return cfg.RemoveCommand(name, cascade)
}

// RunnerOption configures a Runner.
type RunnerOption func(*Runner)

// WithLogger sets the logger used by the runner. By default the runner logs
// to io.Discard. Use this to route logs to a GUI or another consumer.
func WithLogger(log *slog.Logger) RunnerOption {
	return func(r *Runner) {
		r.logger = log
	}
}

// WithWriter sets the writer for the runner's logger. It has no effect when
// WithLogger is also given. By default the runner logs to io.Discard.
func WithWriter(w io.Writer) RunnerOption {
	return func(r *Runner) {
		r.withWriter = w
	}
}

// WithPIDStore configures the runner to persist PIDs of detached processes
// to the given file, so they can be stopped after the runner exits. It is
// required for Stop and StopAll.
func WithPIDStore(path string) RunnerOption {
	return func(r *Runner) {
		r.pidStorePath = path
	}
}

// WithStartCallback sets a callback invoked when a command's process has
// been started. It is useful for UI progress.
func WithStartCallback(f func(name string)) RunnerOption {
	return func(r *Runner) {
		r.onStart = f
	}
}

// WithStopCallback sets a callback invoked when a command's process has
// finished. It is useful for UI progress.
func WithStopCallback(f func(name string)) RunnerOption {
	return func(r *Runner) {
		r.onStop = f
	}
}

// ErrCommandsAlreadyRunning re-exports the launcher sentinel of the launch
// guard refusal, so API consumers can match the refusal with
// errors.Is without importing the internal launcher package.
var ErrCommandsAlreadyRunning = launcher.ErrCommandsAlreadyRunning

// RunningCommandsError re-exports the launcher's typed launch refusal, so
// API consumers can match the refusal with errors.As without importing
// the internal launcher package.
type RunningCommandsError = launcher.RunningCommandsError

// Runner runs commands from a configuration.
type Runner struct {
	logger       *slog.Logger
	withWriter   io.Writer
	pidStorePath string
	onStart      func(name string)
	onStop       func(name string)
	launcher     *launcher.Launcher
	// prepareErr holds the error of the preparation of the
	// configuration (defaults and a single env expansion). Run
	// returns it before launching anything.
	prepareErr error
}

// NewRunner creates a new Runner for the given configuration. The runner
// stores a copy of the configuration so that later changes to the caller's
// configuration do not affect a running runner. By default the runner logs
// to io.Discard.
func NewRunner(cfg *Config, opts ...RunnerOption) *Runner {
	runner := &Runner{
		withWriter: io.Discard,
	}
	for _, opt := range opts {
		opt(runner)
	}

	log := runner.logger
	if log == nil {
		log = logger.New(logger.WithWriter(runner.withWriter))
	}

	launcherOpts := []launcher.Option{}
	if runner.pidStorePath != "" {
		launcherOpts = append(launcherOpts, launcher.WithPIDStore(runner.pidStorePath))
	}

	// Copy the configuration so that later changes to the caller's
	// configuration do not affect the runner. The copy preserves
	// envResolved, so a configuration that was already expanded is
	// not expanded again; a raw configuration is expanded exactly
	// once, here, when the runner is created.
	cfgCopy := copyConfig(cfg)
	if err := cfgCopy.PrepareForRun(); err != nil {
		runner.prepareErr = err
	}

	runner.launcher = launcher.New(log, cfgCopy, launcherOpts...)
	if runner.onStart != nil {
		runner.launcher.OnStart(runner.onStart)
	}
	if runner.onStop != nil {
		runner.launcher.OnStop(runner.onStop)
	}

	return runner
}

// Run launches all commands from the configuration.
// The context can be used to cancel the operation.
// The launcher owns the shared launch guard: the store lock, the store
// reload, the running-command check (typed refusal, re-exported as
// ErrCommandsAlreadyRunning/RunningCommandsError) and the restart
// stop+recheck when the launcher was created with restart support.
func (r *Runner) Run(ctx context.Context) error {
	if r.prepareErr != nil {
		return r.prepareErr
	}

	return r.launcher.LaunchAll(ctx)
}

// GetPIDs returns the PIDs of the started processes.
func (r *Runner) GetPIDs() map[string]int {
	return r.launcher.GetPIDs()
}

// Stop stops the detached process tracked under name.
//
// A process whose identity cannot be verified is not stopped. Use
// StopUnverified to stop such a process on purpose.
func (r *Runner) Stop(ctx context.Context, name string) error {
	_, err := r.launcher.Stop(ctx, name, launcher.StopOptions{})

	return err
}

// StopUnverified stops the detached process tracked under name even when its
// identity cannot be verified, for example when the entry was written by an
// older version of the tool. The tool warns loudly before it signals the
// process, because the process may not be the one that was launched.
func (r *Runner) StopUnverified(ctx context.Context, name string) error {
	_, err := r.launcher.Stop(ctx, name, launcher.StopOptions{AllowUnverified: true})

	return err
}

// StopAll stops all detached processes tracked by the runner.
func (r *Runner) StopAll(ctx context.Context) error {
	_, err := r.launcher.StopAll(ctx, launcher.StopOptions{})

	return err
}

// copyConfig returns a deep copy of cfg so the runner is not affected by
// changes to the caller's configuration after NewRunner returns. Slices,
// maps and pointers reachable from the commands are copied as well.
func copyConfig(cfg *Config) *Config {
	cfgCopy := *cfg
	cfgCopy.Commands = make([]config.Command, len(cfg.Commands))
	for idx, cmd := range cfg.Commands {
		cfgCopy.Commands[idx] = cmd
		if cmd.Env != nil {
			cfgCopy.Commands[idx].Env = make(map[string]string, len(cmd.Env))
			for k, v := range cmd.Env {
				cfgCopy.Commands[idx].Env[k] = v
			}
		}
		cfgCopy.Commands[idx].Args = append([]string(nil), cmd.Args...)
		cfgCopy.Commands[idx].DependsOn = append([]string(nil), cmd.DependsOn...)
		if cmd.Detach != nil {
			detach := *cmd.Detach
			cfgCopy.Commands[idx].Detach = &detach
		}
		if cmd.HealthCheck != nil {
			healthCheck := *cmd.HealthCheck
			healthCheck.Command = append([]string(nil), cmd.HealthCheck.Command...)
			cfgCopy.Commands[idx].HealthCheck = &healthCheck
		}
	}
	cfgCopy.Warnings = append([]string(nil), cfg.Warnings...)

	return &cfgCopy
}
