//go:build linux

package launcher

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
	"github.com/vadiok/launch-maestro-cli/internal/testutil"
)

// countLiveGroupMembers returns how many non-zombie members the process
// group led by pgid currently has. Membership is read from
// /proc/<pid>/stat, so the count is scoped to the exact process group and
// never matches by command name or pattern.
func countLiveGroupMembers(pgid int) int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}

	live := 0
	for _, entry := range entries {
		candidate, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}

		fields, ok := readProcStatFields(candidate)
		if !ok || len(fields) < 3 {
			continue
		}

		pgrp, err := strconv.Atoi(fields[2])
		if err != nil || pgrp != pgid {
			continue
		}

		if fields[0] != "Z" {
			live++
		}
	}

	return live
}

// waitForGroupMembers polls until the process group led by pgid has at
// least wantMembers live members, and fails the test with failMsg when
// that does not happen within the bounded timeout. The poll observes the
// group composition directly; the interval is only a cadence, never a
// synchronization gate.
func waitForGroupMembers(t *testing.T, pgid, wantMembers int, failMsg string) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for countLiveGroupMembers(pgid) < wantMembers {
		if time.Now().After(deadline) {
			t.Fatal(failMsg)
		}

		time.Sleep(10 * time.Millisecond)
	}
}

// waitForCommandPID polls the launcher tracking until the named command
// is recorded, and returns its PID. It fails the test when the command is
// not started within the bounded timeout.
func waitForCommandPID(t *testing.T, launch *Launcher, name string) int {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)
	for {
		if pid, ok := launch.GetPIDs()[name]; ok {
			return pid
		}
		if time.Now().After(deadline) {
			t.Fatalf("the command %q was not started", name)
		}

		time.Sleep(10 * time.Millisecond)
	}
}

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

	pidFile := filepath.Join(tmpDir, "pids.json")
	launch := New(logger.New(), cfg, WithPIDStore(pidFile))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := launch.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	parentPID := testutil.WaitForStoreEntry(t, pidFile, "parent")

	// Backstop: kill exactly the recorded process group on any exit
	// path, never by name or pattern.
	defer func() { _ = forceKillGroup(parentPID) }()

	// The leader and both sleep children must be live, so the stop hits
	// a populated group instead of passing vacuously.
	waitForGroupMembers(t, parentPID, 3, "the child processes were not started")

	stopCtx, cancelStop := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelStop()

	if _, err := launch.Stop(stopCtx, "parent", StopOptions{}); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	// The children die with their group: no orphan may remain.
	waitForGroupGone(t, parentPID)
}

// TestKillProcessGroupWithWatchdog_LeaderGone verifies that
// forceKillGroup still signals the whole process group even
// when the group leader has already exited, so children that outlive the
// leader (e.g. SIGTERM-ignoring children) are killed (BUG-03, T068).
func TestKillProcessGroupWithWatchdog_LeaderGone(t *testing.T) {
	// The helper starts a trapped shell in its own process group; the
	// payload backgrounds sleep and exits, leaving sleep running in the
	// group with no leader.
	proc := testutil.StartTrappedProcess(t, "sleep 100 & exit 0")

	// Wait for the leader to be gone while sleep keeps the group alive.
	deadline := time.Now().Add(5 * time.Second)
	for !processGone(proc.PID) || !processGroupAlive(proc.PID) {
		if time.Now().After(deadline) {
			t.Fatal("sleep did not stay in the group after the leader exited")
		}

		time.Sleep(10 * time.Millisecond)
	}

	// The leader PID is gone, but the group still exists. The watchdog must
	// still escalate to group SIGKILL (not skip because processStillOurs
	// reports the leader gone).
	if err := forceKillGroup(proc.PID); err != nil {
		t.Fatalf("forceKillGroup: %v", err)
	}

	waitForGroupGone(t, proc.PID)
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

	// The injected start-time hook observes the PID of every process the
	// launcher starts: the command itself and each health check probe.
	// The real start time is still returned, so the launcher behavior is
	// unchanged.
	var mutex sync.Mutex
	var observedPIDs []int
	recordStartTime := func(pid int) (uint64, bool) {
		mutex.Lock()
		observedPIDs = append(observedPIDs, pid)
		mutex.Unlock()

		return processStartTime(pid)
	}

	launch := New(logger.New(), cfg, WithProcessStartTime(recordStartTime))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := launch.LaunchAll(ctx); err == nil {
		t.Fatal("expected health check timeout error")
	}

	// Backstop: kill exactly the observed PIDs; the hanging probe is one
	// of them. Never a name or pattern kill.
	defer func() {
		mutex.Lock()
		observed := append([]int(nil), observedPIDs...)
		mutex.Unlock()

		for _, observedPID := range observed {
			killTestProcess(observedPID)
		}
	}()

	// The hanging probe is among the observed PIDs, so all of them being
	// gone proves the probe was killed.
	deadline := time.Now().Add(5 * time.Second)
	for {
		remaining := 0
		mutex.Lock()
		for _, observedPID := range observedPIDs {
			if !processGone(observedPID) {
				remaining++
			}
		}
		mutex.Unlock()

		if remaining == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the hanging health check probe was not killed")
		}

		time.Sleep(10 * time.Millisecond)
	}
}

// TestLauncher_TimeoutLeaderExitsWhileChildIgnoresSIGTERM verifies that when a
// command leader exits on SIGTERM while its background child ignores SIGTERM,
// the command timeout awaits the grace period and group SIGKILL, so the child
// is gone as soon as LaunchAll returns (BUG-03, T079, T081).
func TestLauncher_TimeoutLeaderExitsWhileChildIgnoresSIGTERM(t *testing.T) {
	yamlContent := `
commands:
  - name: "leader-exits"
    cmd: "sh"
    args: ["-c", "(trap '' TERM; while :; do sleep 431; done) & wait"]
    timeout: 0.5
    detach: false
`
	launch, ctx, cancel := launchTestFixture(t, yamlContent, WithCommandTerminationGrace(100*time.Millisecond))
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- launch.LaunchAll(ctx)
	}()

	leaderPID := waitForCommandPID(t, launch, "leader-exits")

	// The leader and the SIGTERM-ignoring subshell must both be live, so
	// the timeout hits a running stubborn child instead of passing
	// vacuously.
	waitForGroupMembers(t, leaderPID, 2, "the SIGTERM-ignoring child was not started")

	select {
	case err := <-done:
		if !errors.Is(err, errCommandTimeout) {
			t.Fatalf("expected errCommandTimeout, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the timed out command did not terminate")
	}

	// The stubborn child is gone with its group as soon as LaunchAll
	// returns.
	waitForGroupGone(t, leaderPID)
}

// TestLauncher_InterruptionLeaderExitsWhileChildIgnoresSIGTERM verifies that
// an interruption whose command leader exits on SIGTERM waits for the grace
// period and group SIGKILL, so the child that ignores SIGTERM is gone as soon
// as LaunchAll returns (BUG-03, T079, T081).
func TestLauncher_InterruptionLeaderExitsWhileChildIgnoresSIGTERM(t *testing.T) {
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

	leaderPID := waitForCommandPID(t, launch, "leader-exits")

	// The leader and the SIGTERM-ignoring subshell must both be live, so
	// the interruption hits a running stubborn child instead of passing
	// vacuously.
	waitForGroupMembers(t, leaderPID, 2, "the SIGTERM-ignoring child was not started")

	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the interrupted command did not terminate")
	}

	// The stubborn child is gone with its group as soon as LaunchAll
	// returns.
	waitForGroupGone(t, leaderPID)
}

// TestLauncher_UnverifiableStartTimeTerminatesGroup verifies that the
// timeout and interruption paths terminate the command's process group
// even when the tracked entry has no recorded start time, because the
// launch-time termination falls back to unverified termination
// (T049, BUG-10).
func TestLauncher_UnverifiableStartTimeTerminatesGroup(t *testing.T) {
	tests := []struct {
		name      string
		yaml      string
		interrupt bool
	}{
		{
			name: "timeout",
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
			name: "interruption",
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

				unverifiedPID := waitForCommandPID(t, launch, "unverified")

				// The leader and its sleep child must both be live, so
				// the interruption hits a running command.
				waitForGroupMembers(t, unverifiedPID, 2, "the command was not started")

				cancel()
				select {
				case err := <-done:
					if !errors.Is(err, context.Canceled) {
						t.Fatalf("expected context.Canceled, got %v", err)
					}
				case <-time.After(5 * time.Second):
					t.Fatal("the interrupted command did not terminate")
				}

				waitForGroupGone(t, unverifiedPID)
			} else {
				err := launch.LaunchAll(ctx)
				if !errors.Is(err, errCommandTimeout) {
					t.Fatalf("expected errCommandTimeout, got %v", err)
				}

				unverifiedPID, ok := launch.GetPIDs()["unverified"]
				if !ok {
					t.Fatal("expected the launched command pid to be tracked")
				}

				waitForGroupGone(t, unverifiedPID)
			}
		})
	}
}
