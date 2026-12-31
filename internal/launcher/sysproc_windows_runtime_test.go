//go:build windows

package launcher

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// startWindowsTree starts cmd.exe, which spawns ping.exe as a descendant,
// so the process forms a real tree: the leader (cmd.exe) and one child
// (ping.exe). The caller must terminate the tree; the helper registers the
// cleanup. It returns the leader PID and the PIDs of the descendants that
// were observed in a process snapshot once the tree has fully started.
func startWindowsTree(t *testing.T) (parentPID int, startTime uint64, descendants []int) {
	t.Helper()

	cmd := exec.Command("cmd.exe", "/C", "ping -n 60 127.0.0.1 >nul")
	cmd.SysProcAttr = sysProcAttr(false)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the process tree: %v", err)
	}

	parentPID = cmd.Process.Pid
	var ok bool
	startTime, ok = processStartTime(parentPID)
	if !ok {
		t.Fatalf("the start time of the process tree (pid %d) could not be read", parentPID)
	}

	t.Cleanup(func() {
		_ = forceKillProcess(parentPID)
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	// Wait until the descendant appears in the snapshot, so the test never
	// signals a tree that has not finished starting.
	deadline := time.Now().Add(10 * time.Second)
	for {
		descendants = snapshotDescendants(parentPID)
		if len(descendants) > 0 {
			return parentPID, startTime, descendants
		}
		if time.Now().After(deadline) {
			t.Fatal("the child of the process tree did not appear")
		}

		time.Sleep(50 * time.Millisecond)
	}
}

// snapshotDescendants returns the PIDs of the direct children of rootPID
// in the current process snapshot.
func snapshotDescendants(rootPID int) []int {
	entries, err := listProcessesSnapshot()
	if err != nil {
		return nil
	}

	var descendants []int
	for _, entry := range entries {
		if entry.ppid == rootPID {
			descendants = append(descendants, entry.pid)
		}
	}

	return descendants
}

// waitForTreeGone polls until the process tree rooted at parentPID is no
// longer alive, and fails the test when it survives the deadline.
func waitForTreeGone(t *testing.T, parentPID int, descendants []int) {
	t.Helper()

	deadline := time.Now().Add(10 * time.Second)
	for processTreeAliveWithOps(parentPID, defaultWindowsProcessOps()) {
		if time.Now().After(deadline) {
			t.Fatal("the process tree is still alive")
		}

		time.Sleep(50 * time.Millisecond)
	}

	if !processGone(parentPID) {
		t.Error("the leader of the process tree is still alive")
	}
	for _, pid := range descendants {
		if !processGone(pid) {
			t.Errorf("the descendant %d of the process tree is still alive", pid)
		}
	}
}

// TestWindowsRuntime_KillProcessTree_GracefulWindowBeforeForcedKill
// verifies against a real process tree that the graceful termination runs
// the console control event and taskkill /T without /F first, and only the
// escalation runs taskkill /T /F, which terminates the whole tree (T072,
// BUG-24 acceptance: a child process tree is fully terminated by stop,
// with a graceful window before forced kill).
func TestWindowsRuntime_KillProcessTree_GracefulWindowBeforeForcedKill(t *testing.T) {
	parentPID, _, descendants := startWindowsTree(t)

	var mu sync.Mutex
	var calls []string

	record := func(call string) {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, call)
	}

	real := defaultWindowsProcessOps()
	ops := windowsProcessOps{
		sendConsoleCtrl: func(pid int) error {
			record(fmt.Sprintf("console pid=%d", pid))

			return real.sendConsoleCtrl(pid)
		},
		runTaskkill: func(pid int, force bool) error {
			record(fmt.Sprintf("taskkill pid=%d force=%v", pid, force))

			return real.runTaskkill(pid, force)
		},
	}

	// The graceful phase: console control event first, then taskkill /T
	// without /F. Both are best effort and must not force the tree.
	if err := killProcessTreeWithOps(parentPID, false, ops); err != nil {
		t.Fatalf("graceful killProcessTreeWithOps: %v", err)
	}

	// The forced phase: taskkill /T /F terminates the whole tree.
	if err := killProcessTreeWithOps(parentPID, true, ops); err != nil {
		t.Fatalf("forced killProcessTreeWithOps: %v", err)
	}

	waitForTreeGone(t, parentPID, descendants)

	want := []string{
		fmt.Sprintf("console pid=%d", parentPID),
		fmt.Sprintf("taskkill pid=%d force=false", parentPID),
		fmt.Sprintf("taskkill pid=%d force=true", parentPID),
	}

	mu.Lock()
	got := calls
	mu.Unlock()

	if len(got) != len(want) {
		t.Fatalf("calls: got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("calls: got %v, want %v", got, want)
		}
	}
}

// TestWindowsRuntime_PIDStoreStop_TerminatesTreeAfterGrace verifies the
// end-to-end stop of a real process tree through PIDStore: the graceful
// window is given before the forced tree termination, and the whole tree
// (leader and descendants) is gone afterwards (T072, BUG-24, FR-002,
// FR-008, US6 AC3).
func TestWindowsRuntime_PIDStoreStop_TerminatesTreeAfterGrace(t *testing.T) {
	const grace = 500 * time.Millisecond

	parentPID, startTime, descendants := startWindowsTree(t)

	logs, logBuf := newCapturedLogger()
	store := NewPIDStore(
		filepath.Join(t.TempDir(), "pids.json"),
		logs,
		WithStopGracePeriod(grace),
	)
	store.Put("tree", trackedProcess{PID: parentPID, StartTime: startTime})

	start := time.Now()
	result, err := store.Stop(context.Background(), "tree", StopOptions{})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Stop: %v (logs: %s)", err, logBuf.String())
	}
	if result != StopResultStopped {
		t.Errorf("result: got %v, want StopResultStopped", result)
	}

	// The graceful window was given before the forced tree termination:
	// the grace timer must have expired before the escalation ran.
	if elapsed < grace {
		t.Errorf("Stop took %v, want at least the graceful window of %v before the forced kill", elapsed, grace)
	}
	if !strings.Contains(logBuf.String(), "escalating to a forced group signal") {
		t.Errorf("expected the escalation log, got %s", logBuf.String())
	}

	waitForTreeGone(t, parentPID, descendants)

	if _, ok := store.Get("tree"); ok {
		t.Error("the stopped entry must be removed from the store")
	}
}

// TestWindowsRuntime_ProcessExitingWith259_IsReportedGone verifies that a
// process that exits with the exit code STILL_ACTIVE (259) is reported
// gone, by disambiguating the ambiguous exit code with the exit signal and
// the exit time (T072, BUG-25 acceptance).
func TestWindowsRuntime_ProcessExitingWith259_IsReportedGone(t *testing.T) {
	cmd := exec.Command("cmd.exe", "/C", "exit 259")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the process: %v", err)
	}
	pid := cmd.Process.Pid

	// Poll until the process is reported gone: a running process reports
	// exit code 259 (STILL_ACTIVE) without a signaled handle or exit
	// time, so the first gone observation is the real exit.
	deadline := time.Now().Add(5 * time.Second)
	gone := false
	for time.Now().Before(deadline) {
		if processGone(pid) {
			gone = true
			break
		}

		time.Sleep(20 * time.Millisecond)
	}
	if !gone {
		t.Fatal("a process exiting with code 259 was never reported gone")
	}

	err := cmd.Wait()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("Wait: %v", err)
	}
	if code := exitErr.ExitCode(); code != 259 {
		t.Fatalf("exit code: got %d, want 259 (the test must exercise the ambiguous code)", code)
	}

	if !processGone(pid) {
		t.Error("a process that exited with code 259 must be reported gone")
	}
	if IsProcessRunning(pid) {
		t.Error("IsProcessRunning must report the exited process as not running")
	}
}
