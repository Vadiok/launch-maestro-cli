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
	// unverifiedWarned records whether the one-time warning for the
	// launch-time unverified termination fallback has been emitted.
	unverifiedWarned bool
	// unverifiedWarnMu protects unverifiedWarned.
	unverifiedWarnMu sync.Mutex
	// skipped holds the names of the commands that were not started because
	// the run was interrupted. They are reported at the end of the run.
	skipped  []string
	pidStore *PIDStore
	// pidStoreErr is the error of a failed load of the PID store. While it
	// is set, the launcher refuses to launch or stop, so that a corrupt
	// store cannot orphan the processes it tracks.
	pidStoreErr error
	// launchGate serializes launches within one Launcher instance: a
	// buffered channel of capacity 1 acts as a context-aware semaphore,
	// so a waiter can be interrupted when its context is canceled
	// instead of blocking indefinitely (FR-015).
	launchGate chan struct{}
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

// ErrCommandsAlreadyRunning is the sentinel of the launch guard refusal:
// the commands with the given names are already running, so launching
// them again would orphan their processes.
var ErrCommandsAlreadyRunning = errors.New("commands are already running")

// RunningCommandsError reports that a launch was refused because the
// commands with the given names are still active.
type RunningCommandsError struct {
	// Names holds the names of the commands that are still active.
	Names []string
	// Hints holds the operator hints that follow the command names in
	// the message. A launch refusal contains "stop-all" followed by
	// one hint per command: "stop <name>" for a tracked command and
	// "stop <name> --force-unverified" for an unverifiable command.
	// A restart refusal contains only the per-command hints.
	Hints []string
}

// Error returns the message of the refusal.
func (e *RunningCommandsError) Error() string {
	names := append([]string(nil), e.Names...)
	sort.Strings(names)
	var message strings.Builder
	message.WriteString("commands are already running: ")
	message.WriteString(strings.Join(names, ", "))
	if len(e.Hints) > 0 {
		message.WriteString("; ")
		message.WriteString(strings.Join(e.Hints, "; "))
	}

	return message.String()
}

// Unwrap returns the sentinel error, so that callers can match the
// refusal with errors.Is.
func (e *RunningCommandsError) Unwrap() error {
	return ErrCommandsAlreadyRunning
}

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
		launchGate:       make(chan struct{}, 1),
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

// LaunchOptions configures a guarded launch.
type LaunchOptions struct {
	// Restart stops the commands that are still active in the PID store
	// before launching, and refuses when active commands remain after
	// the stop.
	Restart bool
}

// LaunchAll launches all commands from the configuration, respecting
// dependencies, delays and timeouts.
func (l *Launcher) LaunchAll(ctx context.Context) error {
	return l.LaunchAllWithOptions(ctx, LaunchOptions{})
}

// acquireLaunchGate acquires the in-process launch guard, waiting until
// no other launch of this Launcher instance is in progress. An idle
// guard is taken immediately, so an already canceled context still
// reaches the launch path and its interruption report. When the guard is
// busy, the wait is context-aware: it aborts with the context error
// instead of blocking indefinitely (FR-015).
func (l *Launcher) acquireLaunchGate(ctx context.Context) error {
	select {
	case l.launchGate <- struct{}{}:
		return nil
	default:
	}

	select {
	case l.launchGate <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// LaunchAllWithOptions launches all commands from the configuration with
// the shared launch guard: the store lock is acquired, the store is
// reloaded, the tracked and unverifiable commands are checked (and, with
// Restart, stopped first and rechecked), and the commands are launched.
// The guard is released via defer when the launch returns or is
// interrupted.
func (l *Launcher) LaunchAllWithOptions(ctx context.Context, opts LaunchOptions) error {
	if err := l.acquireLaunchGate(ctx); err != nil {
		return err
	}
	defer func() { <-l.launchGate }()

	// Step 1: acquire the store launch lock (when a store is configured)
	// and hold it until the launch has finished.
	if l.pidStore != nil {
		if err := l.pidStore.Lock(ctx); err != nil {
			return err
		}
		defer func() {
			_ = l.pidStore.Unlock()
		}()
	}

	// Steps 2 to 4: reload the store, check for active commands and,
	// with Restart, stop them and recheck.
	if err := l.guardStoreAndCommands(ctx, opts); err != nil {
		return err
	}

	// The per-run state is reset at the start of each guarded launch.
	l.mu.Lock()
	l.skipped = nil
	l.failed = make(map[string]bool)
	l.pids = make(map[string]int)
	l.mu.Unlock()

	return l.launchAll(ctx)
}

// guardStoreAndCommands implements steps 2 to 4 of the launch guard:
// the guarded store reload (which clears a transient pidStoreErr),
// the running-command check and, with Restart, the stop+recheck of the
// restart path.
func (l *Launcher) guardStoreAndCommands(ctx context.Context, opts LaunchOptions) error {
	if l.pidStore == nil && l.pidStoreErr != nil {
		return l.pidStoreErr
	}

	if l.pidStore != nil {
		if err := l.pidStore.Load(); err != nil {
			// Remember the failure, so that stop and status also
			// refuse until the store is fixed.
			l.pidStoreErr = fmt.Errorf("%w: reload pid store: %w", ErrPIDStoreLoad, err)

			return l.pidStoreErr
		}

		l.pidStoreErr = nil
	}

	states := l.storeStates()
	if err := l.checkActiveCommands(states, opts); err != nil {
		return err
	}

	if opts.Restart && l.pidStore != nil {
		if err := l.restartGuarded(ctx); err != nil {
			return err
		}
	}

	return nil
}

// checkActiveCommands returns the typed launch refusal when commands are
// still active and Restart is not requested; it returns nil otherwise.
func (l *Launcher) checkActiveCommands(states map[string]LivenessState, opts LaunchOptions) error {
	if len(activeCommandNames(states)) == 0 || opts.Restart {
		return nil
	}

	return newActiveCommandsError(states)
}

// restartGuarded stops the active commands and rechecks, so that a restart
// refuses when commands remain active. A restart refusal names the
// commands that remain active.
func (l *Launcher) restartGuarded(ctx context.Context) error {
	if _, err := l.StopAll(ctx, StopOptions{}); err != nil {
		return err
	}

	states := l.storeStates()
	if len(activeCommandNames(states)) > 0 {
		return newRestartRefusalError(states)
	}

	return nil
}

// launchAll launches the commands of the configuration, respecting
// dependencies, delays and timeouts.
func (l *Launcher) launchAll(ctx context.Context) error {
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
// not started because the run was interrupted.
//
// It returns nil when ctx.Err() is nil, even when the skipped list is
// not empty: a run that was not interrupted reports no error. The skipped
// entries of a run that was not interrupted belong to a dependency
// failure, not to an interruption.
//
// An interruption that arrives after the last command was started leaves
// no command to report, but the run was interrupted all the same: it
// returns an error that wraps the error of the context, so that the run
// does not end as a successful one.
func (l *Launcher) interruptionError(ctx context.Context) error {
	err := ctx.Err()
	if err == nil {
		return nil
	}

	l.mu.Lock()
	skipped := make([]string, len(l.skipped))
	copy(skipped, l.skipped)
	l.mu.Unlock()

	sort.Strings(skipped)

	if len(skipped) == 0 {
		return fmt.Errorf("run interrupted: no command was started after the interruption: %w", err)
	}

	if len(skipped) == 1 {
		return fmt.Errorf("run interrupted: 1 command was not started: %s: %w", skipped[0], err)
	}

	return fmt.Errorf("run interrupted: %d commands were not started: %s: %w",
		len(skipped), strings.Join(skipped, ", "), err)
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
	//nolint:contextcheck // recordProcess persists the entry without a context; threading it is tracked separately.
	l.recordProcess(cmd, entry)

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
		//nolint:contextcheck // Delete removes the entry without a context; threading it is tracked separately.
		l.pidStore.Delete(cmd.Name, entry)
	}

	return err
}

// awaitStart waits for the launch delay of the command. A canceled wait, or a
// run that was interrupted before the launch, means the command is not
// started: the returned error is wrapped in errCommandNotStarted.
func (l *Launcher) awaitStart(ctx context.Context, cmd *config.Command) error {
	if err := l.waitForDelay(ctx, cmd.Name, cmd.Delay.Duration); err != nil {
		if ctx.Err() != nil {
			// The wait was interrupted (canceled or deadline exceeded):
			// the command was not started, and the cause is preserved.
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

// recordProcess tracks the started process, using the launch-time
// identity snapshot, and notifies the callbacks that the command is
// running.
func (l *Launcher) recordProcess(cmd *config.Command, entry trackedProcess) {
	l.mu.Lock()
	l.pids[cmd.Name] = entry.PID
	if l.pidStore != nil {
		l.pidStore.Put(cmd.Name, entry)
	}
	l.mu.Unlock()

	l.log.Info("process started", "name", cmd.Name, "pid", entry.PID)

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

// identityVerificationUnavailable reports whether the identity of the
// tracked entry cannot be verified on this platform: either the launch
// snapshot has no start time or the platform cannot read the start time
// of the process with the entry PID.
func (l *Launcher) identityVerificationUnavailable(entry trackedProcess) bool {
	if entry.StartTime == 0 {
		return true
	}
	_, ok := l.processStartTime(entry.PID)

	return !ok
}

// unverifiedIdentityFallbackUsed reports whether the launch-time
// termination of entry will use the unverified fallback: the identity
// cannot be verified and the process (or its process group) is still
// alive, so the group signal is sent without identity verification.
func (l *Launcher) unverifiedIdentityFallbackUsed(entry trackedProcess) bool {
	if !l.identityVerificationUnavailable(entry) {
		return false
	}
	if IsProcessRunning(entry.PID) {
		return true
	}

	return processGroupAlive(entry.PID)
}

// warnUnverifiedIdentityIfFallbackUsed emits the one-time structured
// warning when the launch-time termination of entry will use the
// unverified fallback: the identity cannot be verified and the process
// (or its process group) is still alive.
func (l *Launcher) warnUnverifiedIdentityIfFallbackUsed(entry trackedProcess) {
	if !l.unverifiedIdentityFallbackUsed(entry) {
		return
	}

	l.warnUnverifiedIdentity(entry)
}

// signalWithheld reports whether the group signal was withheld because
// the identity of the tracked process could not be re-confirmed.
func signalWithheld(err error) bool {
	return errors.Is(err, errGroupIdentityUnverified) || errors.Is(err, errGroupIdentityReused)
}

// reapExitedLeader reaps a leader that already exited when the group
// signal was withheld, without waiting for one that was
// intentionally left running.
func (l *Launcher) reapExitedLeader(done <-chan error, logMsg, name string, entry trackedProcess) {
	select {
	case err := <-done:
		l.logTermination(logMsg, name, entry.PID, err)
	default:
	}
}

// warnUnverifiedIdentity emits the one-time structured warning that the
// process identity cannot be verified on this platform and that the
// termination proceeds without identity verification.
func (l *Launcher) warnUnverifiedIdentity(entry trackedProcess) {
	l.unverifiedWarnMu.Lock()
	if l.unverifiedWarned {
		l.unverifiedWarnMu.Unlock()

		return
	}
	l.unverifiedWarned = true
	l.unverifiedWarnMu.Unlock()

	l.log.Warn("process identity cannot be verified on this platform, terminating the process group without identity verification",
		"pid", entry.PID)
}

// terminateProcessGroup sends SIGTERM to the process group after re-verifying
// the process identity, waits for the leader and its children, and escalates
// to a verified group SIGKILL when the grace period expires. The escalation
// is awaited here instead of running in a background goroutine, so that no
// child is left running when the launcher returns (BUG-03, T079, T080).
// When the identity of the entry cannot be verified on this platform, the
// group signal is sent without identity verification and a one-time
// warning is emitted (BUG-10).
func (l *Launcher) terminateProcessGroup(name string, entry trackedProcess, grace time.Duration, done <-chan error, logMsg string) {
	l.warnUnverifiedIdentityIfFallbackUsed(entry)
	signalErr := signalGroupAfterVerify(entry, true, l.processStartTime, processGroupAlive, terminateProcess)
	if signalErr != nil {
		logGroupSignalOutcome(l.log, entry, signalErr)
	}

	if signalWithheld(signalErr) {
		// The identity could not be re-confirmed, so no group signal was
		// sent. Reap a leader that already exited without waiting for one
		// that was intentionally left running.
		l.reapExitedLeader(done, logMsg, name, entry)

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
	l.warnUnverifiedIdentityIfFallbackUsed(entry)
	killErr := signalGroupAfterVerify(entry, true, l.processStartTime, processGroupAlive, func(pid int) error {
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
	return buildEnvWithPolicy(os.Environ(), customEnv, envKeyPolicyFor(runtime.GOOS))
}

// buildEnvWithPolicy merges the inherited environment entries with the
// custom entries in a single pass: an inherited entry is skipped when its
// normalized key is overridden by a custom entry, and the custom entries
// are appended in sorted normalized-key order. Custom keys that differ
// only in case collapse to one entry, deterministically to the last key in
// sorted order (last-wins). On Unix keys remain case-sensitive.
func buildEnvWithPolicy(environ []string, custom map[string]string, policy envKeyPolicy) []string {
	// Step 1: normalize the custom keys in sorted order, so that
	// case-variant duplicates resolve deterministically to the last
	// key in sorted order (last-wins).
	sortedCustomKeys := make([]string, 0, len(custom))
	for key := range custom {
		sortedCustomKeys = append(sortedCustomKeys, key)
	}
	sort.Strings(sortedCustomKeys)

	customByNorm := make(map[string]string, len(custom))
	customRawKeyByNorm := make(map[string]string, len(custom))
	for _, key := range sortedCustomKeys {
		normalized := policy.normalize(key)
		customByNorm[normalized] = custom[key]
		customRawKeyByNorm[normalized] = key
	}

	result := make([]string, 0, len(environ)+len(customByNorm))

	// Step 2: inherited entries in order; skip the entries whose
	// normalized key is overridden by a custom entry.
	for _, entry := range environ {
		key := strings.SplitN(entry, "=", 2)[0]
		if _, overridden := customByNorm[policy.normalize(key)]; overridden {
			continue
		}

		result = append(result, entry)
	}

	// Step 3: the custom entries in sorted normalized-key order,
	// using the last raw key of each normalized key.
	normalizedKeys := make([]string, 0, len(customByNorm))
	for normalized := range customByNorm {
		normalizedKeys = append(normalizedKeys, normalized)
	}
	sort.Strings(normalizedKeys)
	for _, normalized := range normalizedKeys {
		result = append(result, customRawKeyByNorm[normalized]+"="+customByNorm[normalized])
	}

	return result
}

// envKeyPolicy holds the platform policy for environment variable keys.
// On Windows environment keys are case-insensitive, so keys are
// normalized to uppercase. On Unix keys remain case-sensitive, so the
// normalized form of a key is the key itself.
type envKeyPolicy struct {
	// normalize returns the normalized form of a key.
	normalize func(s string) string
}

// envKeyPolicyFor returns the envKeyPolicy for the given GOOS.
func envKeyPolicyFor(goos string) envKeyPolicy {
	if goos == "windows" {
		return envKeyPolicy{normalize: strings.ToUpper}
	}

	return envKeyPolicy{normalize: func(s string) string { return s }}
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

// storeStates returns the liveness states of the tracked commands, or
// nil when no PID store is configured.
func (l *Launcher) storeStates() map[string]LivenessState {
	if l.pidStore == nil {
		return nil
	}

	return l.pidStore.States()
}

// ActiveCommands returns the sorted names of the tracked or
// unverifiable-live commands.
func (l *Launcher) ActiveCommands() []string {
	return activeCommandNames(l.storeStates())
}

// RefuseActive returns an error when the launcher has active commands:
// a *RunningCommandsError wrapping ErrCommandsAlreadyRunning, or nil
// when no command is tracked or unverifiable.
func (l *Launcher) RefuseActive() error {
	states := l.storeStates()
	if len(activeCommandNames(states)) == 0 {
		return nil
	}

	return newActiveCommandsError(states)
}

// Restart stops the tracked and unverifiable commands (a StopAll with
// the default options leaves unverifiable entries untouched) and then
// returns the restart refusal error when commands remain active after
// the stop.
func (l *Launcher) Restart(ctx context.Context, opts StopOptions) error {
	if l.pidStore == nil {
		return errPIDStoreNotConfigured
	}

	if _, err := l.StopAll(ctx, opts); err != nil {
		return err
	}

	states := l.storeStates()
	if len(activeCommandNames(states)) > 0 {
		return newRestartRefusalError(states)
	}

	return nil
}

// activeCommandNames returns the sorted names of the commands whose
// liveness state is tracked or unverifiable.
func activeCommandNames(states map[string]LivenessState) []string {
	names := make([]string, 0, len(states))
	for name, state := range states {
		if state == LivenessTracked || state == LivenessUnverifiable {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	return names
}

// commandStopHint returns the operator hint for the command with the
// given name and liveness state: "stop <name>" for a tracked command
// and "stop <name> --force-unverified" for an unverifiable command.
func commandStopHint(name string, state LivenessState) string {
	if state == LivenessUnverifiable {
		return fmt.Sprintf("stop %s --force-unverified", name)
	}

	return "stop " + name
}

// newActiveCommandsError builds the launch refusal for the active
// commands: the message names the commands and hints "stop-all",
// followed by one hint per command.
func newActiveCommandsError(states map[string]LivenessState) *RunningCommandsError {
	names := activeCommandNames(states)
	hints := make([]string, 0, len(names)+1)
	hints = append(hints, "stop-all")
	for _, name := range names {
		hints = append(hints, commandStopHint(name, states[name]))
	}

	return &RunningCommandsError{Names: names, Hints: hints}
}

// newRestartRefusalError builds the restart refusal for the commands
// that remain active after a restart attempt.
func newRestartRefusalError(states map[string]LivenessState) *RunningCommandsError {
	names := activeCommandNames(states)
	hints := make([]string, 0, len(names))
	for _, name := range names {
		hints = append(hints, commandStopHint(name, states[name]))
	}

	return &RunningCommandsError{Names: names, Hints: hints}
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
	results := make(map[string]StopResult)
	for _, group := range l.stopGroups() {
		groupReport, groupResults, err := l.pidStore.stopAll(ctx, group, opts)
		report.Stopped += groupReport.Stopped
		report.Gone += groupReport.Gone
		report.LeftUntouched += groupReport.LeftUntouched
		for name, result := range groupResults {
			results[name] = result
		}
		if err != nil {
			l.removeStoppedFromPids(results)

			return report, err
		}
	}

	l.removeStoppedFromPids(results)

	return report, nil
}

// removeStoppedFromPids removes from the in-memory tracking the names
// whose stop result is stopped or gone. Names whose result is
// StopResultLeftUntouched stay tracked, because their processes may
// still be running.
func (l *Launcher) removeStoppedFromPids(results map[string]StopResult) {
	l.mu.Lock()
	defer l.mu.Unlock()

	for name := range l.pids {
		if result, ok := results[name]; ok && (result == StopResultStopped || result == StopResultGone) {
			delete(l.pids, name)
		}
	}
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
