// Package launcher launches commands from a configuration, handling
// dependencies, delays, timeouts and detached execution.
package launcher

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/config"
)

// Launcher launches the commands from a configuration.
type Launcher struct {
	log      *slog.Logger
	cfg      *config.Config
	mu       sync.Mutex
	pids     map[string]int
	failed   map[string]bool
	pidStore *PIDStore
	// onStart is invoked when a command's process has been started.
	onStart func(name string)
	// onStop is invoked when a command's process has finished.
	onStop func(name string)
}

// Option configures a Launcher.
type Option func(*Launcher)

// WithPIDStore configures the launcher to persist PIDs of detached
// processes to the given file, so they can be stopped after the CLI exits.
func WithPIDStore(path string) Option {
	return func(l *Launcher) {
		l.pidStore = NewPIDStore(path, l.log)
		if err := l.pidStore.Load(); err != nil {
			l.log.Warn("failed to load pid store", "path", path, "error", err)
		}
	}
}

// New creates a Launcher for the given logger and configuration.
func New(log *slog.Logger, cfg *config.Config, opts ...Option) *Launcher {
	launcher := &Launcher{
		log:    log,
		cfg:    cfg,
		pids:   make(map[string]int),
		failed: make(map[string]bool),
	}
	for _, opt := range opts {
		opt(launcher)
	}

	return launcher
}

// OnStart sets the callback invoked when a command's process has been
// started. It is invoked for both detached and non-detached commands.
func (l *Launcher) OnStart(f func(name string)) {
	l.onStart = f
}

// OnStop sets the callback invoked when a command's non-detached process
// has finished (successfully, by error, by timeout or by context
// cancellation). Detached commands outlive the launcher, so they never
// invoke this callback.
func (l *Launcher) OnStop(f func(name string)) {
	l.onStop = f
}

// LaunchAll launches all commands from the configuration, respecting
// dependencies, delays and timeouts.
func (l *Launcher) LaunchAll(ctx context.Context) error {
	ordered, err := l.cfg.TopologicalOrder()
	if err != nil {
		return fmt.Errorf("topological sort error: %w", err)
	}

	l.log.Info("starting commands", "count", len(ordered))

	var waitGroup sync.WaitGroup
	errCh := make(chan error, len(ordered))

	// finished[name] is closed when the command finishes launching (successfully or not).
	// This lets dependent commands wait for their dependencies to complete.
	finished := make(map[string]chan struct{}, len(ordered))
	for _, c := range ordered {
		finished[c.Name] = make(chan struct{})
	}

	for _, cmd := range ordered {
		waitGroup.Add(1)
		go func(command *config.Command) {
			defer waitGroup.Done()
			defer close(finished[command.Name])

			if !waitForDependencies(ctx, command, finished) {
				return
			}

			// Fail-fast policy: if a dependency failed, skip this command as
			// well. Commands that never run because of a failed dependency are
			// treated as failed too, so their own dependents are skipped.
			if l.dependenciesFailed(command.DependsOn) {
				l.log.Warn("skipping command: dependency failed", "name", command.Name, "dependencies", command.DependsOn)
				l.markFailed(command.Name)

				return
			}

			if err := l.launchCommand(ctx, command); err != nil {
				l.markFailed(command.Name)
				errCh <- fmt.Errorf("command %q: %w", command.Name, err)

				return
			}

			// Health check: the command is considered ready only when its
			// health check probe exits with code 0. finished[command.Name] is
			// closed below, so dependent commands start only after readiness.
			if command.HealthCheck != nil {
				if err := l.waitForHealthCheck(ctx, command); err != nil {
					l.markFailed(command.Name)
					errCh <- fmt.Errorf("command %q health check failed: %w", command.Name, err)

					return
				}
			}
		}(cmd)
	}

	waitGroup.Wait()
	close(errCh)

	return l.collectLaunchErrors(errCh)
}

// waitForDependencies waits for all of the command's dependencies to finish
// launching. It returns false if the context is canceled before all
// dependencies have finished.
func waitForDependencies(ctx context.Context, command *config.Command, finished map[string]chan struct{}) bool {
	for _, dep := range command.DependsOn {
		select {
		case <-finished[dep]:
			// dependency finished, continue
		case <-ctx.Done():
			return false
		}
	}

	return true
}

// collectLaunchErrors collects errors reported by launched commands and
// combines them into a single error.
func (l *Launcher) collectLaunchErrors(errCh <-chan error) error {
	var errs []error
	for err := range errCh {
		if err != nil {
			errs = append(errs, err)
		}
	}

	if len(errs) > 0 {
		return fmt.Errorf("%w", errors.Join(errs...))
	}

	return nil
}

// launchCommand launches a single command, waiting for its delay and
// enforcing its timeout unless the command is detached.
func (l *Launcher) launchCommand(ctx context.Context, cmd *config.Command) error {
	l.log.Info("preparing command", "name", cmd.Name, "cmd", cmd.Cmd, "args", cmd.Args)

	if err := l.waitForDelay(ctx, cmd.Name, cmd.Delay.Duration); err != nil {
		return err
	}

	fullCmd := cmd.FullCommand()
	l.log.Info("launching", "name", cmd.Name, "full_cmd", fullCmd, "cwd", cmd.CWD, "detach", cmd.Detach)

	var execCmd *exec.Cmd
	if cmd.Detach != nil && *cmd.Detach {
		//nolint:gosec,noctx // Commands are provided by the user through the config file;
		// launching them is the purpose of this tool. Detached processes must
		// outlive the context, so CommandContext's watchdog is not used.
		execCmd = exec.Command(fullCmd[0], fullCmd[1:]...)
		execCmd.SysProcAttr = sysProcAttr(true)
		// Stdin/Stdout/Stderr are nil, so exec connects them to /dev/null.
		// A detached process must not keep the CLI's stdio open after exit.
	} else {
		//nolint:gosec // Commands are provided by the user through the config file;
		// launching them is the purpose of this tool.
		execCmd = exec.CommandContext(ctx, fullCmd[0], fullCmd[1:]...)
		execCmd.SysProcAttr = sysProcAttr(false)
	}
	execCmd.Dir = cmd.CWD
	execCmd.Env = l.buildEnv(cmd.Env)

	if err := execCmd.Start(); err != nil {
		return fmt.Errorf("failed to start: %w", err)
	}

	pid := execCmd.Process.Pid
	l.mu.Lock()
	l.pids[cmd.Name] = pid
	if l.pidStore != nil {
		l.pidStore.Put(cmd.Name, pid)
	}
	l.mu.Unlock()

	l.log.Info("process started", "name", cmd.Name, "pid", pid)

	if l.onStart != nil {
		l.onStart(cmd.Name)
	}

	if cmd.Detach != nil && *cmd.Detach {
		if err := execCmd.Process.Release(); err != nil {
			l.log.Warn("failed to detach process", "name", cmd.Name, "pid", pid, "error", err)
		}
		l.log.Info("command started in background", "name", cmd.Name, "pid", pid)

		return nil
	}

	return l.waitForCommand(ctx, execCmd, cmd, pid)
}

// waitForDelay waits for the launch delay, returning early on context cancellation.
func (l *Launcher) waitForDelay(ctx context.Context, name string, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}

	l.log.Info("waiting before launch", "name", name, "delay", delay)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(delay):
	}

	return nil
}

// waitForCommand waits for a non-detached command to finish, enforcing its
// timeout and context cancellation.
func (l *Launcher) waitForCommand(ctx context.Context, execCmd *exec.Cmd, cmd *config.Command, pid int) error {
	if l.onStop != nil {
		defer l.onStop(cmd.Name)
	}

	done := make(chan error, 1)
	go func() {
		done <- execCmd.Wait()
	}()

	var timeoutCh <-chan time.Time
	if cmd.Timeout.Duration > 0 {
		timeoutCh = time.After(cmd.Timeout.Duration)
	}

	select {
	case <-ctx.Done():
		l.log.Warn("context canceled, terminating process group", "name", cmd.Name, "pid", pid)
		_ = killProcessGroup(pid, syscall.SIGTERM)

		return ctx.Err()
	case <-timeoutCh:
		l.log.Warn("command timeout, terminating process group", "name", cmd.Name, "pid", pid, "timeout", cmd.Timeout.Duration)
		_ = killProcessGroup(pid, syscall.SIGTERM)

		return errCommandTimeout
	case err := <-done:
		if err != nil {
			l.log.Error("command finished with error", "name", cmd.Name, "pid", pid, "error", err)

			return fmt.Errorf("exit code: %w", err)
		}
		l.log.Info("command completed successfully", "name", cmd.Name, "pid", pid)

		return nil
	}
}

// errHealthCheckTimeout is returned when a command does not become ready
// within its health check timeout.
var errHealthCheckTimeout = errors.New("health check timeout exceeded")

// errHealthCheckCommandRequired is returned when a command configures a
// health check without a probe command.
var errHealthCheckCommandRequired = errors.New("health check command is required")

// waitForHealthCheck runs the command's health check probe repeatedly until
// it exits with code 0 or the timeout expires or the context is canceled.
func (l *Launcher) waitForHealthCheck(ctx context.Context, cmd *config.Command) error {
	healthCheck := cmd.HealthCheck
	if len(healthCheck.Command) == 0 {
		return fmt.Errorf("health check command is required for %q: %w", cmd.Name, errHealthCheckCommandRequired)
	}

	interval := healthCheck.Interval.Duration
	if interval <= 0 {
		interval = time.Second
	}

	var deadline time.Time
	if healthCheck.Timeout.Duration > 0 {
		deadline = time.Now().Add(healthCheck.Timeout.Duration)
	}

	for {
		if err := l.runHealthCheck(ctx, cmd, healthCheck.Command); err == nil {
			l.log.Info("health check passed", "name", cmd.Name)

			return nil
		}

		if !deadline.IsZero() && time.Now().After(deadline) {
			return errHealthCheckTimeout
		}

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
	}
}

// runHealthCheck runs a single health check probe. The probe passes when it
// exits with code 0.
func (l *Launcher) runHealthCheck(ctx context.Context, cmd *config.Command, probe config.StringOrList) error {
	if len(probe) == 0 {
		return fmt.Errorf("health check command is required for %q: %w", cmd.Name, errHealthCheckCommandRequired)
	}

	//nolint:gosec // The health check command is provided by the user through the config file.
	execCmd := exec.CommandContext(ctx, probe[0], probe[1:]...)
	execCmd.Dir = cmd.CWD
	execCmd.Env = l.buildEnv(cmd.Env)

	if err := execCmd.Start(); err != nil {
		return fmt.Errorf("failed to start health check: %w", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- execCmd.Wait()
	}()

	select {
	case <-ctx.Done():
		_ = execCmd.Process.Kill()
		_ = execCmd.Wait()

		return ctx.Err()
	case err := <-done:
		if err != nil {
			return fmt.Errorf("health check exited with error: %w", err)
		}

		return nil
	}
}

func (l *Launcher) buildEnv(customEnv map[string]string) []string {
	env := os.Environ()
	result := make([]string, 0, len(env)+len(customEnv))
	for _, e := range env {
		key := strings.SplitN(e, "=", 2)[0]
		if _, exists := customEnv[key]; !exists {
			result = append(result, e)
		}
	}
	for k, v := range customEnv {
		result = append(result, k+"="+v)
	}

	return result
}

// GetPIDs returns the PIDs of the started processes.
func (l *Launcher) GetPIDs() map[string]int {
	l.mu.Lock()
	defer l.mu.Unlock()
	result := make(map[string]int, len(l.pids))
	for k, v := range l.pids {
		result[k] = v
	}

	return result
}

// Stop stops the detached process tracked under name. It sends SIGTERM,
// waits for the process to exit, and escalates to SIGKILL if it does not
// exit within the grace period.
func (l *Launcher) Stop(ctx context.Context, name string) error {
	if l.pidStore == nil {
		return errPIDStoreNotConfigured
	}
	if err := l.pidStore.Stop(ctx, name); err != nil {
		return err
	}

	l.mu.Lock()
	delete(l.pids, name)
	l.mu.Unlock()

	return nil
}

// StopAll stops all detached processes tracked by the launcher.
func (l *Launcher) StopAll(ctx context.Context) error {
	if l.pidStore == nil {
		return errPIDStoreNotConfigured
	}
	if err := l.pidStore.StopAll(ctx); err != nil {
		return err
	}

	l.mu.Lock()
	l.pids = make(map[string]int)
	l.mu.Unlock()

	return nil
}

// markFailed records that the command under name failed to launch or run.
func (l *Launcher) markFailed(name string) {
	l.mu.Lock()
	l.failed[name] = true
	l.mu.Unlock()
}

// dependenciesFailed returns true if any of the given dependencies failed.
func (l *Launcher) dependenciesFailed(deps []string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	for _, dep := range deps {
		if l.failed[dep] {
			return true
		}
	}

	return false
}

// errPIDStoreNotConfigured is returned when Stop is called on a Launcher
// created without a PID store.
var errPIDStoreNotConfigured = errors.New("pid store is not configured")

// errCommandTimeout is returned when a command execution exceeds its timeout.
var errCommandTimeout = errors.New("command timeout exceeded")
