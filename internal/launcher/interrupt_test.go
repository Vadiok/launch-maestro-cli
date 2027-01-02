package launcher

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

// interruptedRun starts the run of the given configuration, waits until the
// named command is started, cancels the context and returns the error of the
// run together with the captured log.
func interruptedRun(t *testing.T, yamlContent, startedName string) (string, error) {
	t.Helper()

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	var logs strings.Builder
	launch := New(logger.New(logger.WithWriter(&logs)), cfg)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- launch.LaunchAll(ctx)
	}()

	// Poll the launcher tracking until the command is recorded; the
	// interval is only a poll cadence, never a synchronization gate.
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, ok := launch.GetPIDs()[startedName]; ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the command %q was not started", startedName)
		}
		time.Sleep(10 * time.Millisecond)
	}

	cancel()

	select {
	case runErr := <-done:
		return logs.String(), runErr
	case <-time.After(20 * time.Second):
		t.Fatal("the interrupted run did not end")

		return "", nil
	}
}

// TestLauncher_LaunchAll_InterruptedWhileWaitingForDependency verifies that a
// command that waits for its dependency when the run is interrupted is
// reported as skipped: the error names it and wraps context.Canceled, one log
// entry names it, and no process is started for it.
func TestLauncher_LaunchAll_InterruptedWhileWaitingForDependency(t *testing.T) {
	logs, err := interruptedRun(t, `
commands:
  - name: "first"
    cmd: "sleep"
    args: ["100"]
    detach: false
  - name: "second"
    cmd: "sleep"
    args: ["100"]
    detach: false
    depends_on: ["first"]
`, "first")

	if err == nil {
		t.Fatal("expected an error for the interrupted run")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected the error to wrap context.Canceled, got %v", err)
	}
	if !strings.Contains(err.Error(), "second") {
		t.Errorf("expected the error to name the skipped command, got %v", err)
	}
	if !strings.Contains(err.Error(), "was not started") {
		t.Errorf("expected the error to report the command as not started, got %v", err)
	}
	if count := strings.Count(logs, "command skipped: the run was interrupted"); count != 1 {
		t.Errorf("expected one log entry for the skipped command, got %d:\n%s", count, logs)
	}
	if !strings.Contains(logs, `"name":"second"`) {
		t.Errorf("expected the log entry to name the skipped command, got %s", logs)
	}
}

// TestLauncher_LaunchAll_InterruptedDuringDelay verifies that a command whose
// launch delay is interrupted is not started and is reported as skipped.
func TestLauncher_LaunchAll_InterruptedDuringDelay(t *testing.T) {
	logs, err := interruptedRun(t, `
commands:
  - name: "first"
    cmd: "sleep"
    args: ["100"]
    detach: false
  - name: "delayed"
    cmd: "sleep"
    args: ["100"]
    detach: false
    delay: 30
`, "first")

	if err == nil {
		t.Fatal("expected an error for the interrupted run")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected the error to wrap context.Canceled, got %v", err)
	}
	if !strings.Contains(err.Error(), "delayed") {
		t.Errorf("expected the error to name the command that was not started, got %v", err)
	}
	if count := strings.Count(logs, "command skipped: the run was interrupted"); count != 1 {
		t.Errorf("expected one log entry for the skipped command, got %d:\n%s", count, logs)
	}
}

// TestLauncher_LaunchAll_InterruptionErrorListsEverySkippedCommand verifies
// that the error of an interrupted run names every command that was not
// started and wraps the context error (e.g. context.DeadlineExceeded for an
// expired deadline, context.Canceled for cancellation).
func TestLauncher_LaunchAll_InterruptionErrorListsEverySkippedCommand(t *testing.T) {
	launch := New(logger.New(), &config.Config{})
	launch.skipped = []string{"beta", "alpha"}

	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()

	err := launch.interruptionError(ctx)
	if err == nil {
		t.Fatal("expected an error")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected the error to wrap context.DeadlineExceeded, got %v", err)
	}
	message := err.Error()
	if !strings.Contains(message, "2 commands were not started") {
		t.Errorf("expected the error to count the commands, got %q", message)
	}
	if strings.Index(message, "alpha") > strings.Index(message, "beta") {
		t.Errorf("expected the commands to be sorted, got %q", message)
	}
}

// cancelledRun starts the run of the given configuration, waits until the
// run reached the observable state at which the interruption is tested
// (reported by reachedState), cancels the context and returns the captured
// log, the launcher and the error of the run. The state is polled at a
// bounded deadline, so no fixed sleep gates the interruption.
func cancelledRun(t *testing.T, yamlContent string, reachedState func(*Launcher) bool) (string, *Launcher, error) {
	t.Helper()

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	var logs strings.Builder
	launch := New(logger.New(logger.WithWriter(&logs)), cfg)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- launch.LaunchAll(ctx)
	}()

	// Poll the observable launcher state instead of sleeping a fixed
	// pause, so the interruption always hits the tested point of the run.
	deadline := time.Now().Add(5 * time.Second)
	for !reachedState(launch) {
		if time.Now().After(deadline) {
			t.Fatal("the run did not reach the state where the interruption is tested")
		}

		time.Sleep(10 * time.Millisecond)
	}

	cancel()

	select {
	case runErr := <-done:
		return logs.String(), launch, runErr
	case <-time.After(20 * time.Second):
		t.Fatal("the interrupted run did not end")

		return "", nil, nil
	}
}

// TestLauncher_LaunchAll_InterruptedBeforeStartingDetachedCommand verifies
// that a detached command whose launch delay is interrupted is not started at
// all and is reported as skipped.
func TestLauncher_LaunchAll_InterruptedBeforeStartingDetachedCommand(t *testing.T) {
	logs, launch, err := cancelledRun(t, `
commands:
  - name: "delayed"
    cmd: "sleep"
    args: ["100"]
    detach: true
    delay: 30
`, func(*Launcher) bool {
		// The delayed command is never started and emits no observable
		// marker; its 30-second delay makes an interruption at any point
		// of the run a mid-delay one, so the run is interrupted as soon
		// as it began.
		return true
	})

	if err == nil {
		t.Fatal("expected an error for the interrupted run")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected the error to wrap context.Canceled, got %v", err)
	}
	if !strings.Contains(err.Error(), "delayed") {
		t.Errorf("expected the error to name the command that was not started, got %v", err)
	}
	if pids := launch.GetPIDs(); len(pids) != 0 {
		t.Errorf("expected no process to be started, got %v", pids)
	}
	if strings.Contains(logs, "command started in background") {
		t.Errorf("expected the command not to be started, got:\n%s", logs)
	}
	if count := strings.Count(logs, "command skipped: the run was interrupted"); count != 1 {
		t.Errorf("expected one log entry for the skipped command, got %d:\n%s", count, logs)
	}
}

// TestLauncher_LaunchAll_DependencyFailureIsNotReportedAsInterruption verifies
// that a command skipped because a dependency failed keeps its own report: the
// report of the interruption names only the command that was not started
// because of the interruption.
func TestLauncher_LaunchAll_DependencyFailureIsNotReportedAsInterruption(t *testing.T) {
	logs, _, err := cancelledRun(t, `
commands:
  - name: "failing"
    cmd: "false"
    detach: false
  - name: "dependent"
    cmd: "sleep"
    args: ["100"]
    detach: false
    depends_on: ["failing"]
  - name: "delayed"
    cmd: "sleep"
    args: ["100"]
    detach: false
    delay: 30
  - name: "waiting"
    cmd: "sleep"
    args: ["100"]
    detach: false
    depends_on: ["delayed"]
`, func(launch *Launcher) bool {
		// The interruption is tested once the dependency failure of
		// "dependent" has been reported, which is observable in the
		// launcher's failed-command tracking.
		launch.mu.Lock()
		defer launch.mu.Unlock()

		return launch.failed["dependent"]
	})

	if err == nil {
		t.Fatal("expected an error for the interrupted run")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected the error to wrap context.Canceled, got %v", err)
	}
	message := err.Error()
	if !strings.Contains(message, "2 commands were not started") {
		t.Errorf("expected the report to count the commands that were not started, got %q", message)
	}
	if !strings.Contains(message, "delayed") || !strings.Contains(message, "waiting") {
		t.Errorf("expected the report to name the commands that were not started, got %q", message)
	}
	if strings.Contains(message, `"dependent"`) {
		t.Errorf("expected the dependency failure to be reported on its own, got %q", message)
	}
	if !strings.Contains(message, `"failing"`) {
		t.Errorf("expected the report to name the command that failed, got %q", message)
	}
	if count := strings.Count(logs, "skipping command: dependency failed"); count != 1 {
		t.Errorf("expected one log entry for the dependency failure, got %d:\n%s", count, logs)
	}
	if count := strings.Count(logs, "command skipped: the run was interrupted"); count != 2 {
		t.Errorf("expected one log entry per skipped command, got %d:\n%s", count, logs)
	}
}

// TestLauncher_InterruptionError_InterruptionAfterLastCommandStarted verifies
// that the report of an interruption that left no command to skip is still an
// error.
func TestLauncher_InterruptionError_InterruptionAfterLastCommandStarted(t *testing.T) {
	launch := New(logger.New(), &config.Config{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := launch.interruptionError(ctx)
	if err == nil {
		t.Fatal("expected an error for the interrupted run")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected the error to wrap context.Canceled, got %v", err)
	}
	if !strings.Contains(err.Error(), "no command was started after the interruption") {
		t.Errorf("expected the error to report the interruption, got %v", err)
	}
}

// TestLauncher_InterruptionError_RunNotInterrupted verifies that a run that
// was not interrupted reports no error.
func TestLauncher_InterruptionError_RunNotInterrupted(t *testing.T) {
	launch := New(logger.New(), &config.Config{})

	if err := launch.interruptionError(context.Background()); err != nil {
		t.Errorf("expected no error for a run that was not interrupted, got %v", err)
	}
}

// TestLauncher_LaunchAll_InterruptedDuringHealthCheck verifies that an
// interruption that arrives while a readiness probe runs is reported as a
// failed health check of the command that was started: the command is not
// reported as skipped, because it was started.
func TestLauncher_LaunchAll_InterruptedDuringHealthCheck(t *testing.T) {
	logs, launch, err := cancelledRun(t, `
commands:
  - name: "probed"
    cmd: "sleep"
    args: ["100"]
    detach: true
    health_check:
      command: ["sleep", "30"]
      timeout: 60
`, func(launch *Launcher) bool {
		// The interruption is tested once the probed command is
		// running: whether its health check probe has already started
		// does not change the reported outcome.
		_, running := launch.GetPIDs()["probed"]

		return running
	})

	defer func() {
		for _, pid := range launch.GetPIDs() {
			if proc, findErr := os.FindProcess(pid); findErr == nil {
				_ = proc.Kill()
			}
		}
	}()

	if err == nil {
		t.Fatal("expected the interrupted run to end with an error")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected the error to wrap context.Canceled, got %v", err)
	}
	if !strings.Contains(err.Error(), `"probed" health check failed`) {
		t.Errorf("expected the error to report the failed health check, got %v", err)
	}
	if !strings.Contains(err.Error(), "no command was started after the interruption") {
		t.Errorf("expected the error to report the interruption without a skipped command, got %v", err)
	}
	if strings.Contains(logs, "command skipped: the run was interrupted") {
		t.Errorf("expected the command not to be reported as skipped, got:\n%s", logs)
	}
}
