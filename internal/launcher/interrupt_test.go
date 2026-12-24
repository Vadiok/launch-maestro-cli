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
func interruptedRun(t *testing.T, yamlContent string, startedName string) (string, error) {
	t.Helper()

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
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

	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, ok := launch.GetPIDs()[startedName]; ok {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the command %q was not started", startedName)
		}
		time.Sleep(5 * time.Millisecond)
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
// started.
func TestLauncher_LaunchAll_InterruptionErrorListsEverySkippedCommand(t *testing.T) {
	launch := New(logger.New(), &config.Config{})
	launch.skipped = []string{"beta", "alpha"}

	err := launch.interruptionError()
	if err == nil {
		t.Fatal("expected an error")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected the error to wrap context.Canceled, got %v", err)
	}
	message := err.Error()
	if !strings.Contains(message, "2 commands were not started") {
		t.Errorf("expected the error to count the commands, got %q", message)
	}
	if strings.Index(message, "alpha") > strings.Index(message, "beta") {
		t.Errorf("expected the commands to be sorted, got %q", message)
	}
}
