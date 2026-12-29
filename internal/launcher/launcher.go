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
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/config"
)

// defaultCommandTerminationGrace is how long a terminated command may take
// to exit after it received the termination signal, before it is killed.
const defaultCommandTerminationGrace = 5 * time.Second

// Launcher launches the commands from a configuration.
type Launcher struct {
	log    *slog.Logger
	cfg    *config.Config
	mu     sync.Mutex
	pids   map[string]int
	failed map[string]bool
	// terminationGrace is how long a terminated command may take to exit
	// after it received the termination signal, before it is killed.
	terminationGrace time.Duration
	// processStartTime reads the start time of a process. It is injected so
	// that a process identity can be captured at launch and re-checked
	// before every raw process-group signal.
	processStartTime func(pid int) (uint64, bool)
	// skipped holds the names of the commands that were not started because
	// the run was interrupted. They are reported at the end of the run.
	skipped  []string
	pidStore *PIDStore
	// pidStoreErr is the error of a failed load of the PID store. While it
	// is set, the launcher refuses to launch or stop, so that a corrupt
	// store cannot orphan the processes it tracks.
	pidStoreErr error
	// launchMu prevents concurrent launches from interfering with each other.
	launchMu sync.Mutex
	// onStart is invoked when a command's process has been started.
	onStart func(name string)
	// onStop is invoked when a command's process has finished.
	onStop func(name string)
}

// Option configures a Launcher.
type Option func(*Launcher)

// WithCommandTerminationGrace sets how long a terminated command may take to
// exit after it received the termination signal, before it is killed.
func WithCommandTerminationGrace(grace time.Duration) Option {
	return func(l *Launcher) {
		l.terminationGrace = grace
	}
}

// WithProcessStartTime sets the function used to read the start time of a
// process. Tests use it to exercise the identity-verification paths.
func WithProcessStartTime(processStartTime func(pid int) (uint64, bool)) Option {
	return func(l *Launcher) {
		l.processStartTime = processStartTime
	}
}

// ErrPIDStoreLoad is returned when the PID store cannot be loaded. The store
// file is left untouched in that case, so that the processes it tracks are
// not orphaned.
var ErrPIDStoreLoad = errors.New("failed to load pid store")

// errCommandNotStarted is returned when a command was not started because
// the run was interrupted. The command is reported as skipped instead of
// failed, because it never ran.
var errCommandNotStarted = errors.New("the command was not started")

// WithPIDStore configures the launcher to persist PIDs of detached
// processes to the given file, so they can be stopped after the CLI exits.
// A store that cannot be loaded is not overwritten: the launcher remembers
// the error and refuses to launch until the file is fixed.
func WithPIDStore(path string) Option {
	return func(l *Launcher) {
		store := NewPIDStore(path, l.log)
		l.pidStore = store
		if err := store.Load(); err != nil {
			l.pidStoreErr = fmt.Errorf("%w %s: %w; the file is left untouched, so the tracked processes are not orphaned", ErrPIDStoreLoad, path, err)
			l.log.Error("failed to load pid store", "path", path, "error", err)
		}
	}
}

// New creates a Launcher for the given logger and configuration.
func New(log *slog.Logger, cfg *config.Config, opts ...Option) *Launcher {
	launcher := &Launcher{
		log:              log,
		cfg:              cfg,
		pids:             make(map[string]int),
		failed:           make(map[string]bool),
		terminationGrace: defaultCommandTerminationGrace,
		processStartTime: processStartTime,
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
	if l.pidStoreErr != nil {
		return l.pidStoreErr
	}

	l.launchMu.Lock()
	defer l.launchMu.Unlock()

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

			l.runCommand(ctx, command, finished, errCh)
		}(cmd)
	}

	waitGroup.Wait()
	close(errCh)

	return errors.Join(l.collectLaunchErrors(errCh), l.interruptionError(ctx))
}

// runCommand waits for the dependencies of the command, launches it and runs
// its health check. A command that is not started because the run was
// interrupted, or because a dependency failed, is reported through the
// failure and skip markers of the launcher.
func (l *Launcher) runCommand(
	ctx context.Context,
	command *config.Command,
	finished map[string]chan struct{},
	errCh chan<- error,
) {
	if !waitForDependencies(ctx, command, finished) {
		// The run was interrupted while the command was waiting
		// for its dependencies: the command is not started and is
		// reported as skipped.
		l.markSkipped(command.Name)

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
		if errors.Is(err, errCommandNotStarted) {
			// The command was not started because the run was
			// interrupted: it is reported as skipped.
			l.markSkipped(command.Name)

			return
		}

		l.markFailed(command.Name)
		errCh <- fmt.Errorf("command %q: %w", command.Name, err)

		return
	}

	// Health check: the command is considered ready only when its
	// health check probe exits with code 0. finished[command.Name] is
	// closed by the caller, so dependent commands start only after
	// readiness.
	if command.HealthCheck == nil {
		return
	}

	if err := l.waitForHealthCheck(ctx, command); err != nil {
		l.markFailed(command.Name)
		errCh <- fmt.Errorf("command %q health check failed: %w", command.Name, err)
	}
}

// markSkipped records that the command was not started because the run was
// interrupted, and writes the log entry that names it.
func (l *Launcher) markSkipped(name string) {
	l.mu.Lock()
	l.skipped = append(l.skipped, name)
	l.mu.Unlock()

	l.log.Warn("command skipped: the run was interrupted", "name", name)
}

// interruptionError returns the error that reports the commands that were
// not started because the run was interrupted. It returns nil when the run
// was not interrupted.
//
// An interruption that arrives after the last command was started leaves no
// command to report, but the run was interrupted all the same: it returns an
// error that wraps the error of the context, so that the run does not end as
// a successful one.
func (l *Launcher) interruptionError(ctx context.Context) error {
	l.mu.Lock()
	skipped := make([]string, len(l.skipped))
	copy(skipped, l.skipped)
	l.mu.Unlock()

	if len(skipped) == 0 {
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("run interrupted: no command was started after the interruption: %w", err)
		}

		return nil
	}

	sort.Strings(skipped)

	if len(skipped) == 1 {
		return fmt.Errorf("run interrupted: 1 command was not started: %s: %w", skipped[0], ctx.Err())
	}

	return fmt.Errorf("run interrupted: %d commands were not started: %s: %w",
		len(skipped), strings.Join(skipped, ", "), ctx.Err())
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

	return errors.Join(errs...)
}

// launchCommand launches a single command, waiting for its delay and
// enforcing its timeout unless the command is detached.
func (l *Launcher) launchCommand(ctx context.Context, cmd *config.Command) error {
	l.log.Info("preparing command", "name", cmd.Name)

	if err := l.awaitStart(ctx, cmd); err != nil {
		return err
	}

	fullCmd := cmd.FullCommand()
	l.log.Debug("launching", "name", cmd.Name, "full_cmd", fullCmd, "cwd", cmd.CWD, "detach", cmd.Detach)

	// The percent references of the arguments are expanded by cmd.exe, so
	// they are reported before the command starts.
	l.warnPercentReferences(cmd)

	execCmd := newCommand(ctx, cmd, fullCmd)
	execCmd.Dir = cmd.CWD
	execCmd.Env = l.buildEnv(cmd.Env)

	if err := execCmd.Start(); err != nil {
		return fmt.Errorf("failed to start: %w", err)
	}

	pid := execCmd.Process.Pid
	// Capture the start time at launch, so that every later group signal can
	// be preceded by a fresh identity check (BUG-01, BUG-03, T080).
	startTime, _ := l.processStartTime(pid)
	entry := trackedProcess{PID: pid, StartTime: startTime}
	l.recordProcess(cmd, pid)

	if cmd.Detach != nil && *cmd.Detach {
		if err := execCmd.Process.Release(); err != nil {
			l.log.Warn("failed to detach process", "name", cmd.Name, "pid", pid, "error", err)
		}
		l.log.Info("command started in background", "name", cmd.Name, "pid", pid)

		return nil
	}

	err := l.waitForCommand(ctx, execCmd, cmd, entry)
	// The command has finished, so it must not be tracked as a running
	// process anymore.
	if l.pidStore != nil {
		l.pidStore.Delete(cmd.Name)
	}

	return err
}

// awaitStart waits for the launch delay of the command. A canceled wait, or a
// run that was interrupted before the launch, means the command is not
// started: the returned error is wrapped in errCommandNotStarted.
func (l *Launcher) awaitStart(ctx context.Context, cmd *config.Command) error {
	if err := l.waitForDelay(ctx, cmd.Name, cmd.Delay.Duration); err != nil {
		if errors.Is(err, context.Canceled) {
			return fmt.Errorf("%w: %w", errCommandNotStarted, err)
		}

		return err
	}

	// No process is started after the run has been interrupted.
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w: %w", errCommandNotStarted, err)
	}

	return nil
}

// recordProcess tracks the PID of the started process and notifies the
// callbacks that the command is running.
func (l *Launcher) recordProcess(cmd *config.Command, pid int) {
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
}

// newCommand creates the command that runs the given configuration. Detached
// commands outlive the launcher, while non-detached commands are terminated
// with their process group on timeout or interruption.
func newCommand(_ context.Context, cmd *config.Command, fullCmd []string) *exec.Cmd {
	if cmd.Detach != nil && *cmd.Detach {
		//nolint:gosec,noctx // Commands are provided by the user through the config file;
		// launching them is the purpose of this tool. Detached processes must
		// outlive the context, so CommandContext's watchdog is not used.
		execCmd := exec.Command(fullCmd[0], fullCmd[1:]...)
		execCmd.SysProcAttr = sysProcAttr(true)
		applyShellCmdLine(execCmd, cmd)
		// Stdin/Stdout/Stderr are nil, so exec connects them to /dev/null.
		// A detached process must not keep the CLI's stdio open after exit.

		return execCmd
	}

	//nolint:gosec,noctx // Commands are provided by the user through the config file;
	// launching them is the purpose of this tool.
	execCmd := exec.Command(fullCmd[0], fullCmd[1:]...)
	execCmd.SysProcAttr = sysProcAttr(false)
	applyShellCmdLine(execCmd, cmd)

	return execCmd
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
// timeout and context cancellation. A command that does not stop within the
// grace period after the termination signal is killed, and the termination
// (including the escalation and the children in the process group) completes
// before this returns (BUG-03, T079).
func (l *Launcher) waitForCommand(ctx context.Context, execCmd *exec.Cmd, cmd *config.Command, entry trackedProcess) error {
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
		l.log.Warn("context canceled, terminating process group", "name", cmd.Name, "pid", entry.PID)
		l.terminateProcessGroup(cmd.Name, entry, l.terminationGrace, done, "command terminated")

		return ctx.Err()
	case <-timeoutCh:
		l.log.Warn("command timeout, terminating process group", "name", cmd.Name, "pid", entry.PID, "timeout", cmd.Timeout.Duration)
		l.terminateProcessGroup(cmd.Name, entry, l.terminationGrace, done, "command terminated")

		return errCommandTimeout
	case err := <-done:
		if err != nil {
			l.log.Error("command finished with error", "name", cmd.Name, "pid", entry.PID, "error", err)

			return fmt.Errorf("exit code: %w", err)
		}
		l.log.Info("command completed successfully", "name", cmd.Name, "pid", entry.PID)

		return nil
	}
}

// terminateProcessGroup sends SIGTERM to the process group after re-verifying
// the process identity, waits for the leader and its children, and escalates
// to a verified group SIGKILL when the grace period expires. The escalation
// is awaited here instead of running in a background goroutine, so that no
// child is left running when the launcher returns (BUG-03, T079, T080).
func (l *Launcher) terminateProcessGroup(name string, entry trackedProcess, grace time.Duration, done <-chan error, logMsg string) {
	signalErr := signalGroupAfterVerify(entry, false, l.processStartTime, terminateProcess)
	if signalErr != nil {
		logGroupSignalOutcome(l.log, entry, signalErr)
	}

	signalWithheld := errors.Is(signalErr, errGroupIdentityUnverified) || errors.Is(signalErr, errGroupIdentityReused)
	if signalWithheld {
		// The identity could not be re-confirmed, so no group signal was
		// sent. Reap a leader that already exited without waiting for one
		// that was intentionally left running.
		select {
		case err := <-done:
			l.logTermination(logMsg, name, entry.PID, err)
		default:
		}

		return
	}

	timer := time.NewTimer(grace)
	defer timer.Stop()

	leaderDone := false
	select {
	case err := <-done:
		leaderDone = true
		l.logTermination(logMsg, name, entry.PID, err)
	case <-timer.C:
	}

	if !leaderDone {
		if l.escalateProcessGroup(name, entry, done, logMsg, true) {
			waitForProcessGroupGone(entry.PID)
		}

		return
	}

	l.waitForRemainingGroup(name, entry, timer, done, logMsg)
}

// waitForRemainingGroup waits for the children of a leader that already
// exited to leave the process group, escalating to group SIGKILL when the
// grace period expires while they are still alive.
func (l *Launcher) waitForRemainingGroup(name string, entry trackedProcess, timer *time.Timer, done <-chan error, logMsg string) {
	if !processGroupAlive(entry.PID) {
		return
	}

	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-timer.C:
			if l.escalateProcessGroup(name, entry, done, logMsg, false) {
				waitForProcessGroupGone(entry.PID)
			}

			return
		case <-ticker.C:
			if !processGroupAlive(entry.PID) {
				return
			}
		}
	}
}

// escalateProcessGroup re-verifies the process identity and sends SIGKILL to
// the process group. When awaitDone is true, it waits for the leader's exit
// that is still pending. It reports whether the escalation should wait for
// the process group to disappear, which is false when the identity was
// withheld or the signal failed.
func (l *Launcher) escalateProcessGroup(name string, entry trackedProcess, done <-chan error, logMsg string, awaitDone bool) bool {
	killErr := signalGroupAfterVerify(entry, false, l.processStartTime, func(pid int) error {
		return killProcessGroupWithWatchdog(pid, true)
	})
	if killErr != nil {
		logGroupSignalOutcome(l.log, entry, killErr)
		if errors.Is(killErr, errGroupIdentityUnverified) || errors.Is(killErr, errGroupIdentityReused) {
			return false
		}
		if !errors.Is(killErr, os.ErrProcessDone) {
			return false
		}
	}

	if awaitDone {
		err := <-done
		l.logTermination(logMsg, name, entry.PID, err)
	}

	return true
}

// waitForProcessGroupGone waits briefly for the kernel to finish tearing
// down a process group after a SIGKILL.
func waitForProcessGroupGone(pid int) {
	deadline := time.Now().Add(2 * time.Second)
	for processGroupAlive(pid) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
}

// logTermination logs why a terminated command exited.
func (l *Launcher) logTermination(msg, name string, pid int, err error) {
	if err != nil {
		l.log.Debug(msg, "name", name, "pid", pid, "error", err)
	}
}

// errHealthCheckTimeout is returned when a command does not become ready
// within its health check timeout.
var errHealthCheckTimeout = errors.New("health check timeout exceeded")

// errHealthCheckCommandRequired is returned when a command configures a
// health check without a probe command.
var errHealthCheckCommandRequired = errors.New("health check command is required")

// healthCheckProbeTimeout is the maximum time a single health check probe may
// run when the health check has no overall timeout.
const healthCheckProbeTimeout = 10 * time.Second

// healthCheckProbeGrace is how long a canceled probe may take to exit before
// it is killed.
const healthCheckProbeGrace = 2 * time.Second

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

	// The health check timeout bounds the whole probing loop, so a probe
	// that hangs cannot postpone the timeout indefinitely.
	healthCtx, cancelHealth := healthCheckContext(ctx, healthCheck.Timeout.Duration)
	defer cancelHealth()

	for {
		probeErr := l.runHealthCheck(healthCtx, cmd, healthCheck.Command)
		if probeErr == nil {
			l.log.Info("health check passed", "name", cmd.Name)

			return nil
		}
		if err := healthCheckResult(ctx, healthCtx); err != nil {
			return err
		}
		l.log.Debug("health check probe failed", "name", cmd.Name, "error", probeErr)

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-healthCtx.Done():
			return errHealthCheckTimeout
		case <-time.After(interval):
		}
	}
}

// healthCheckContext returns the context that bounds the health check. The
// returned cancel function must always be called.
func healthCheckContext(ctx context.Context, timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout <= 0 {
		return ctx, func() {}
	}

	return context.WithTimeout(ctx, timeout)
}

// healthCheckResult returns the error that ends the health check, or nil when
// the next probe may be started.
func healthCheckResult(ctx, healthCtx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if healthCtx.Err() != nil {
		return errHealthCheckTimeout
	}

	return nil
}

// runHealthCheck runs a single health check probe. The probe passes when it
// exits with code 0. Every probe is bounded by its own timeout, so a probe
// that hangs is killed instead of blocking the health check forever.
func (l *Launcher) runHealthCheck(ctx context.Context, cmd *config.Command, probe config.StringOrList) error {
	if len(probe) == 0 {
		return fmt.Errorf("health check command is required for %q: %w", cmd.Name, errHealthCheckCommandRequired)
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	probeCtx, cancel := context.WithTimeout(ctx, probeTimeout(ctx))
	defer cancel()

	//nolint:gosec,noctx // The health check command is provided by the user through the config file.
	execCmd := exec.Command(probe[0], probe[1:]...)
	execCmd.Dir = cmd.CWD
	execCmd.Env = l.buildEnv(cmd.Env)
	execCmd.SysProcAttr = sysProcAttr(false)

	if err := execCmd.Start(); err != nil {
		return fmt.Errorf("failed to start health check: %w", err)
	}

	pid := execCmd.Process.Pid
	// Capture the probe start time, so that the termination signals are
	// preceded by a fresh identity check (BUG-03, T080).
	startTime, _ := l.processStartTime(pid)
	entry := trackedProcess{PID: pid, StartTime: startTime}

	done := make(chan error, 1)
	go func() {
		done <- execCmd.Wait()
	}()

	select {
	case <-probeCtx.Done():
		// Terminate the whole probe process group and await the escalation,
		// so children that ignore SIGTERM are killed before returning and
		// raw-PID group signals are identity-verified (BUG-03, T079, T080).
		l.terminateProcessGroup(cmd.Name, entry, healthCheckProbeGrace, done, "health check terminated")

		return probeCtx.Err()
	case err := <-done:
		if err != nil {
			return fmt.Errorf("health check exited with error: %w", err)
		}

		return nil
	}
}

// probeTimeout returns the timeout of a single health check probe: the time
// left until ctx expires, limited by healthCheckProbeTimeout.
func probeTimeout(ctx context.Context) time.Duration {
	timeout := healthCheckProbeTimeout
	if deadline, ok := ctx.Deadline(); ok {
		if remaining := time.Until(deadline); remaining < timeout {
			timeout = remaining
		}
	}

	return timeout
}

func (l *Launcher) buildEnv(customEnv map[string]string) []string {
	env := os.Environ()
	result := make([]string, 0, len(env)+len(customEnv))

	// Quick path: if no custom environment, just return inherited env.
	if len(customEnv) == 0 {
		return env
	}

	// Build a set of custom keys for fast lookup.
	customKeys := make(map[string]bool, len(customEnv))
	for k := range customEnv {
		customKeys[k] = true
	}

	keyComparer, keyNormalizer := envKeyPolicy(runtime.GOOS)

	for _, envVar := range env {
		key := strings.SplitN(envVar, "=", 2)[0]
		// Skip inherited entry if a custom key matches (case-insensitive on Windows).
		var matchFound bool
		for customKey := range customKeys {
			if keyComparer(keyNormalizer(key), keyNormalizer(customKey)) {
				matchFound = true

				break
			}
		}
		if !matchFound {
			result = append(result, envVar)
		}
	}
	for k, v := range customEnv {
		result = append(result, k+"="+v)
	}

	return result
}

// envKeyPolicy returns the key comparer and normalizer for the given GOOS.
// On Windows environment keys are case-insensitive, so keys are compared with
// strings.EqualFold and normalized with strings.ToUpper. On Unix keys remain
// case-sensitive. Extracting this into a pure function lets unit tests drive
// both policies with explicit arguments (BUG-09, T070).
func envKeyPolicy(goos string) (func(a, b string) bool, func(s string) string) {
	if goos == "windows" {
		return strings.EqualFold, strings.ToUpper
	}

	return func(a, b string) bool { return a == b }, func(s string) string { return s }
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

// PIDStore returns the underlying PID store, or nil if none was configured.
func (l *Launcher) PIDStore() *PIDStore {
	return l.pidStore
}

// RunningProcesses returns the names of the tracked processes that are still
// running, sorted by name. It is used to detect a configuration that is
// already running before it is launched a second time.
func (l *Launcher) RunningProcesses() []string {
	if l.pidStore == nil {
		return nil
	}

	running := l.pidStore.Running()
	names := make([]string, 0, len(running))
	for name := range running {
		names = append(names, name)
	}
	sort.Strings(names)

	return names
}

// TrackedProcesses returns the names of all tracked processes, sorted by
// name. Unlike RunningProcesses, it also reports the processes that are no
// longer running, because they are still recorded in the store.
func (l *Launcher) TrackedProcesses() []string {
	if l.pidStore == nil {
		return nil
	}

	tracked := l.pidStore.All()
	names := make([]string, 0, len(tracked))
	for name := range tracked {
		names = append(names, name)
	}
	sort.Strings(names)

	return names
}

// Stop stops the detached process tracked under name. It sends SIGTERM,
// waits for the process to exit, and escalates to SIGKILL if it does not
// exit within the grace period.
//
// A process whose identity cannot be verified is not stopped, unless the
// caller asks for it explicitly with StopOptions.AllowUnverified. The result
// reports whether the process was stopped.
func (l *Launcher) Stop(ctx context.Context, name string, opts StopOptions) (StopResult, error) {
	if l.pidStore == nil {
		return StopResultLeftUntouched, errPIDStoreNotConfigured
	}
	if l.pidStoreErr != nil {
		return StopResultLeftUntouched, l.pidStoreErr
	}

	result, err := l.pidStore.Stop(ctx, name, opts)
	if err != nil {
		return result, err
	}

	if result != StopResultLeftUntouched {
		l.mu.Lock()
		delete(l.pids, name)
		l.mu.Unlock()
	}

	return result, nil
}

// StopAll stops all detached processes tracked by the launcher. The commands
// are stopped in reverse dependency order, so a command is stopped before the
// commands it depends on. The commands of one dependency level are stopped in
// parallel. A StopAllReport reports how many processes were stopped, already
// gone, or left untouched.
func (l *Launcher) StopAll(ctx context.Context, opts StopOptions) (StopAllReport, error) {
	if l.pidStore == nil {
		return StopAllReport{}, errPIDStoreNotConfigured
	}
	if l.pidStoreErr != nil {
		return StopAllReport{}, l.pidStoreErr
	}

	var report StopAllReport
	for _, group := range l.stopGroups() {
		groupReport, err := l.pidStore.stopAll(ctx, group, opts)
		report.Stopped += groupReport.Stopped
		report.Gone += groupReport.Gone
		report.LeftUntouched += groupReport.LeftUntouched
		if err != nil {
			return report, err
		}
	}

	l.mu.Lock()
	l.pids = make(map[string]int)
	l.mu.Unlock()

	return report, nil
}

// stopGroups returns the tracked processes, grouped by their dependency
// level. The groups are ordered from the highest level to the lowest one, so
// that the commands that depend on other commands are stopped before the
// commands they depend on.
func (l *Launcher) stopGroups() [][]string {
	levels := l.dependencyLevels()
	tracked := l.pidStore.All()

	groupLevels := make(map[int][]string)
	maxLevel := 0
	for name := range tracked {
		level := levels[name]
		groupLevels[level] = append(groupLevels[level], name)
		if level > maxLevel {
			maxLevel = level
		}
	}

	groups := make([][]string, 0, maxLevel+1)
	for level := maxLevel; level >= 0; level-- {
		names := groupLevels[level]
		if len(names) == 0 {
			continue
		}
		sort.Strings(names)
		groups = append(groups, names)
	}

	return groups
}

// dependencyLevels returns the dependency level of every command of the
// configuration: a command without dependencies has the level 0, a command
// that depends on the commands of the highest level has the level one above
// it. A dependency that is not part of the configuration counts as the level
// 0.
func (l *Launcher) dependencyLevels() map[string]int {
	levels := make(map[string]int)

	ordered, err := l.cfg.TopologicalOrder()
	if err != nil {
		// The configuration has a dependency cycle, so the levels cannot be
		// computed and all commands are stopped as one group.
		return levels
	}

	for _, cmd := range ordered {
		level := 0
		for _, dep := range cmd.DependsOn {
			if depLevel := levels[dep]; depLevel+1 > level {
				level = depLevel + 1
			}
		}
		levels[cmd.Name] = level
	}

	return levels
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
