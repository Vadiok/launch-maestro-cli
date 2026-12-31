//go:build linux

package launcher

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

// TestLauncher_Stop_KillsProcessGroup verifies that stopping a detached
// command also stops the children it spawned, so that no processes are
// orphaned.
func TestLauncher_Stop_KillsProcessGroup(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	yamlContent := `
commands:
  - name: "parent"
    cmd: "sh"
    args: ["-c", "sleep 300 & sleep 300 & wait"]
    detach: true
`
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	launch := New(logger.New(), cfg, WithPIDStore(filepath.Join(tmpDir, "pids.json")))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := launch.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	if !waitForCommandRunning(t, "sleep 300", 5*time.Second) {
		t.Fatal("the child processes were not started")
	}

	stopCtx, cancelStop := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelStop()

	if _, err := launch.Stop(stopCtx, "parent", StopOptions{}); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	// Force kill any remaining sleep processes that might not have been stopped
	defer func() {
		if processCommandRunning("sleep 300") {
			runShellCommand("pkill -f 'sleep 300' || true")
		}
	}()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !processCommandRunning("sleep 300") {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the child processes survived the stop of their parent")
}

// TestKillProcessGroupWithWatchdog_LeaderGone verifies that
// killProcessGroupWithWatchdog still signals the whole process group even
// when the group leader has already exited, so children that outlive the
// leader (e.g. SIGTERM-ignoring children) are killed (BUG-03, T068).
func TestKillProcessGroupWithWatchdog_LeaderGone(t *testing.T) {
	cleanupSleep100()

	// Test isolation: fail early if leftover sleep 100 processes exist,
	// which would make the post-kill check unreliable.
	if processCommandRunning("sleep 100 ") {
		t.Fatal("test isolation: leftover sleep 100 process found before test start")
	}

	// Start a shell in its own process group that backgrounds sleep and exits,
	// leaving sleep running in the group with no leader.
	cmd := exec.CommandContext(context.Background(), "sh", "-c", "sleep 100 & exit 0")
	cmd.SysProcAttr = sysProcAttr(false)
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}

	// Wait for the shell to exit; sleep 100 keeps running in the group.
	if err := cmd.Wait(); err != nil {
		t.Fatalf("Wait: %v", err)
	}

	waitForProcess(t, "sleep 100 ", true, "sleep 100 did not appear after the leader exited")

	defer cleanupSleep100()

	// The leader PID is gone, but the group still exists. The watchdog must
	// still escalate to group SIGKILL (not skip because processStillOurs
	// reports the leader gone).
	if err := killProcessGroupWithWatchdog(cmd.Process.Pid, true); err != nil {
		t.Fatalf("killProcessGroupWithWatchdog: %v", err)
	}

	waitForProcess(t, "sleep 100 ", false, "sleep 100 survived group SIGKILL after the leader exited")
}

// cleanupSleep100 kills any leftover sleep 100 processes from previous runs.
func cleanupSleep100() {
	runShellCommand("pkill -9 -f 'sleep 100' || true")
	time.Sleep(200 * time.Millisecond)
}

// waitForProcess waits up to 2 seconds for the process matching pattern to
// be present (wantPresent=true) or absent (wantPresent=false). It fails the
// test with the given message if the condition is not met within the timeout.
func waitForProcess(t *testing.T, pattern string, wantPresent bool, failMsg string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if processCommandRunning(pattern) == wantPresent {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error(failMsg)
}

// TestLauncher_HealthCheck_KillsHangingProbe verifies that a health check
// probe that hangs is killed when the health check times out.
func TestLauncher_HealthCheck_KillsHangingProbe(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	yamlContent := `
commands:
  - name: "db"
    cmd: "sh"
    args: ["-c", "exit 0"]
    detach: true
    health_check:
      command: ["sleep", "301"]
      interval: 0.05
      timeout: 0.5
`
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	launch := New(logger.New(), cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := launch.LaunchAll(ctx); err == nil {
		t.Fatal("expected health check timeout error")
	}

	// Force kill any hanging sleep processes that might not have been stopped
	defer func() {
		// Kill any sleep processes that might still be running
		if processCommandRunning("sleep 301") {
			runShellCommand("pkill -f 'sleep 301' || true")
		}
	}()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !processCommandRunning("sleep 301") {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the hanging health check probe was not killed")
}

// TestLauncher_TimeoutLeaderExitsWhileChildIgnoresSIGTERM verifies that when a
// command leader exits on SIGTERM while its background child ignores SIGTERM,
// the command timeout awaits the grace period and group SIGKILL, so the child
// is gone as soon as LaunchAll returns (BUG-03, T079, T081).
func TestLauncher_TimeoutLeaderExitsWhileChildIgnoresSIGTERM(t *testing.T) {
	cleanupPattern := "sleep 431"
	runShellCommand("pkill -9 -f '" + cleanupPattern + "' || true")
	time.Sleep(100 * time.Millisecond)
	if processCommandRunning(cleanupPattern + " ") {
		t.Fatal("test isolation: leftover sleep 431 process found before test start")
	}
	defer runShellCommand("pkill -9 -f '" + cleanupPattern + "' || true")

	yamlContent := `
commands:
  - name: "leader-exits"
    cmd: "sh"
    args: ["-c", "(trap '' TERM; while :; do sleep 431; done) & wait"]
    timeout: 2
    detach: false
`
	launch, ctx, cancel := launchTestFixture(t, yamlContent, WithCommandTerminationGrace(100*time.Millisecond))
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- launch.LaunchAll(ctx)
	}()

	if !waitForCommandRunning(t, "sleep 431 ", 3*time.Second) {
		t.Fatal("the SIGTERM-ignoring child was not started")
	}

	select {
	case err := <-done:
		if !errors.Is(err, errCommandTimeout) {
			t.Fatalf("expected errCommandTimeout, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the timed out command did not terminate")
	}

	if processCommandRunning("sleep 431 ") {
		t.Fatal("the SIGTERM-ignoring child survived the timeout after its leader exited")
	}
}

// TestLauncher_InterruptionLeaderExitsWhileChildIgnoresSIGTERM verifies that
// an interruption whose command leader exits on SIGTERM waits for the grace
// period and group SIGKILL, so the child that ignores SIGTERM is gone as soon
// as LaunchAll returns (BUG-03, T079, T081).
func TestLauncher_InterruptionLeaderExitsWhileChildIgnoresSIGTERM(t *testing.T) {
	cleanupPattern := "sleep 432"
	runShellCommand("pkill -9 -f '" + cleanupPattern + "' || true")
	time.Sleep(100 * time.Millisecond)
	if processCommandRunning(cleanupPattern + " ") {
		t.Fatal("test isolation: leftover sleep 432 process found before test start")
	}
	defer runShellCommand("pkill -9 -f '" + cleanupPattern + "' || true")

	yamlContent := `
commands:
  - name: "leader-exits"
    cmd: "sh"
    args: ["-c", "(trap '' TERM; while :; do sleep 432; done) & wait"]
    detach: false
`
	launch, ctx, cancel := launchTestFixture(t, yamlContent, WithCommandTerminationGrace(100*time.Millisecond))
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- launch.LaunchAll(ctx)
	}()

	if !waitForCommandRunning(t, "sleep 432 ", 3*time.Second) {
		t.Fatal("the SIGTERM-ignoring child was not started")
	}

	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the interrupted command did not terminate")
	}

	if processCommandRunning("sleep 432 ") {
		t.Fatal("the SIGTERM-ignoring child survived the interruption after its leader exited")
	}
}

// TestLauncher_UnverifiableStartTimeTerminatesGroup verifies that the
// timeout and interruption paths terminate the command's process group
// even when the tracked entry has no recorded start time, because the
// launch-time termination falls back to unverified termination
// (T049, BUG-10).
func TestLauncher_UnverifiableStartTimeTerminatesGroup(t *testing.T) {
	tests := []struct {
		name      string
		pattern   string
		yaml      string
		interrupt bool
	}{
		{
			name:    "timeout",
			pattern: "sleep 441",
			yaml: `
commands:
  - name: "unverified"
    cmd: "sh"
    args: ["-c", "sleep 441"]
    timeout: 0.2
    detach: false
`,
		},
		{
			name:    "interruption",
			pattern: "sleep 442",
			yaml: `
commands:
  - name: "unverified"
    cmd: "sh"
    args: ["-c", "sleep 442"]
    detach: false
`,
			interrupt: true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			runShellCommand("pkill -9 -f '" + testCase.pattern + "' || true")
			time.Sleep(100 * time.Millisecond)
			defer runShellCommand("pkill -9 -f '" + testCase.pattern + "' || true")

			unverifiableStartTime := func(_ int) (uint64, bool) { return 0, true }
			launch, ctx, cancel := launchTestFixture(
				t,
				testCase.yaml,
				WithCommandTerminationGrace(100*time.Millisecond),
				WithProcessStartTime(unverifiableStartTime),
			)
			defer cancel()

			if testCase.interrupt {
				done := make(chan error, 1)
				go func() {
					done <- launch.LaunchAll(ctx)
				}()
				if !waitForCommandRunning(t, testCase.pattern+" ", 3*time.Second) {
					t.Fatal("the command was not started")
				}
				cancel()
				select {
				case err := <-done:
					if !errors.Is(err, context.Canceled) {
						t.Fatalf("expected context.Canceled, got %v", err)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("the interrupted command did not terminate")
				}
			} else {
				err := launch.LaunchAll(ctx)
				if !errors.Is(err, errCommandTimeout) {
					t.Fatalf("expected errCommandTimeout, got %v", err)
				}
			}

			waitForCommandProcessGone(t, testCase.pattern+" ")
		})
	}
}

// waitForCommandProcessGone waits until no process whose command line
// contains command remains, and fails the test when one remains.
func waitForCommandProcessGone(t *testing.T, command string) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for processCommandRunning(command) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if processCommandRunning(command) {
		t.Fatalf("the process %q is still running", command)
	}
}

// waitForCommandRunning waits until a process whose command line contains
// command is present in /proc.
func waitForCommandRunning(t *testing.T, command string, timeout time.Duration) bool {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if processCommandRunning(command) {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}

	return false
}

// runShellCommand executes a shell command and returns any error.
func runShellCommand(cmd string) error {
	execCmd := exec.CommandContext(context.Background(), "bash", "-c", cmd)

	return execCmd.Run()
}
