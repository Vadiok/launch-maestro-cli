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
	log  *slog.Logger
	cfg  *config.Config
	mu   sync.Mutex
	pids map[string]int
}

// New creates a Launcher for the given logger and configuration.
func New(log *slog.Logger, cfg *config.Config) *Launcher {
	return &Launcher{
		log:  log,
		cfg:  cfg,
		pids: make(map[string]int),
	}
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

			// Wait for all dependencies to finish before launching.
			for _, dep := range command.DependsOn {
				select {
				case <-finished[dep]:
					// dependency finished, continue
				case <-ctx.Done():
					return
				}
			}

			if err := l.launchCommand(ctx, command); err != nil {
				errCh <- fmt.Errorf("command %q: %w", command.Name, err)
			}
		}(cmd)
	}

	waitGroup.Wait()
	close(errCh)

	return l.collectLaunchErrors(errCh)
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
		execCmd.SysProcAttr = &syscall.SysProcAttr{
			Setpgid: true,
			Pgid:    0,
		}
	} else {
		//nolint:gosec // Commands are provided by the user through the config file;
		// launching them is the purpose of this tool.
		execCmd = exec.CommandContext(ctx, fullCmd[0], fullCmd[1:]...)
	}
	execCmd.Dir = cmd.CWD
	execCmd.Env = l.buildEnv(cmd.Env)

	if err := execCmd.Start(); err != nil {
		return fmt.Errorf("failed to start: %w", err)
	}

	pid := execCmd.Process.Pid
	l.mu.Lock()
	l.pids[cmd.Name] = pid
	l.mu.Unlock()

	l.log.Info("process started", "name", cmd.Name, "pid", pid)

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
		l.log.Warn("context canceled, terminating process", "name", cmd.Name, "pid", pid)
		_ = execCmd.Process.Kill()

		return ctx.Err()
	case <-timeoutCh:
		l.log.Warn("command timeout, terminating", "name", cmd.Name, "pid", pid, "timeout", cmd.Timeout.Duration)
		_ = execCmd.Process.Kill()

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

// errCommandTimeout is returned when a command execution exceeds its timeout.
var errCommandTimeout = errors.New("command timeout exceeded")
