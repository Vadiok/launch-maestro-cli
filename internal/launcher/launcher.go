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

type Launcher struct {
	log  *slog.Logger
	cfg  *config.Config
	mu   sync.Mutex
	pids map[string]int
}

func New(log *slog.Logger, cfg *config.Config) *Launcher {
	return &Launcher{
		log:  log,
		cfg:  cfg,
		pids: make(map[string]int),
	}
}

func (l *Launcher) LaunchAll(ctx context.Context) error {
	ordered, err := l.cfg.TopologicalOrder()
	if err != nil {
		return fmt.Errorf("topological sort error: %w", err)
	}

	l.log.Info("starting commands", "count", len(ordered))

	var wg sync.WaitGroup
	errCh := make(chan error, len(ordered))

	// finished[name] is closed when the command finishes launching (successfully or not).
	// This lets dependent commands wait for their dependencies to complete.
	finished := make(map[string]chan struct{}, len(ordered))
	for _, c := range ordered {
		finished[c.Name] = make(chan struct{})
	}

	for _, cmd := range ordered {
		wg.Add(1)
		go func(c *config.Command) {
			defer wg.Done()
			defer close(finished[c.Name])

			// Wait for all dependencies to finish before launching.
			for _, dep := range c.DependsOn {
				select {
				case <-finished[dep]:
					// dependency finished, continue
				case <-ctx.Done():
					return
				}
			}

			if err := l.launchCommand(ctx, c); err != nil {
				errCh <- fmt.Errorf("command %q: %w", c.Name, err)
			}
		}(cmd)
	}

	wg.Wait()
	close(errCh)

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

func (l *Launcher) launchCommand(ctx context.Context, cmd *config.Command) error {
	l.log.Info("preparing command", "name", cmd.Name, "cmd", cmd.Cmd, "args", cmd.Args)

	if cmd.Delay.Duration > 0 {
		l.log.Info("waiting before launch", "name", cmd.Name, "delay", cmd.Delay.Duration)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(cmd.Delay.Duration):
		}
	}

	fullCmd := cmd.FullCommand()
	l.log.Info("launching", "name", cmd.Name, "full_cmd", fullCmd, "cwd", cmd.CWD, "detach", cmd.Detach)

	var c *exec.Cmd
	if cmd.Detach != nil && *cmd.Detach {
		// For detached processes we intentionally avoid exec.CommandContext:
		// its watchdog goroutine would stay alive until ctx is cancelled
		// and would try to kill a process that must stay independent.
		c = exec.Command(fullCmd[0], fullCmd[1:]...)
		c.SysProcAttr = &syscall.SysProcAttr{
			Setpgid: true,
			Pgid:    0,
		}
	} else {
		c = exec.CommandContext(ctx, fullCmd[0], fullCmd[1:]...)
	}
	c.Dir = cmd.CWD
	c.Env = l.buildEnv(cmd.Env)

	if err := c.Start(); err != nil {
		return fmt.Errorf("failed to start: %w", err)
	}

	pid := c.Process.Pid
	l.mu.Lock()
	l.pids[cmd.Name] = pid
	l.mu.Unlock()

	l.log.Info("process started", "name", cmd.Name, "pid", pid)

	if cmd.Detach != nil && *cmd.Detach {
		if err := c.Process.Release(); err != nil {
			l.log.Warn("failed to detach process", "name", cmd.Name, "pid", pid, "error", err)
		}
		l.log.Info("command started in background", "name", cmd.Name, "pid", pid)
		return nil
	}

	done := make(chan error, 1)
	go func() {
		done <- c.Wait()
	}()

	var timeoutCh <-chan time.Time
	if cmd.Timeout.Duration > 0 {
		timeoutCh = time.After(cmd.Timeout.Duration)
	}

	select {
	case <-ctx.Done():
		l.log.Warn("context cancelled, terminating process", "name", cmd.Name, "pid", pid)
		_ = c.Process.Kill()
		return ctx.Err()
	case <-timeoutCh:
		l.log.Warn("command timeout, terminating", "name", cmd.Name, "pid", pid, "timeout", cmd.Timeout.Duration)
		_ = c.Process.Kill()
		return fmt.Errorf("timeout %v exceeded", cmd.Timeout.Duration)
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

func (l *Launcher) GetPIDs() map[string]int {
	l.mu.Lock()
	defer l.mu.Unlock()
	result := make(map[string]int, len(l.pids))
	for k, v := range l.pids {
		result[k] = v
	}
	return result
}
