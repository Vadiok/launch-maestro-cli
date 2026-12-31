//go:build windows

package launcher

import (
	"errors"
	"fmt"
	"testing"

	"golang.org/x/sys/windows"
)

// recordingTaskkillOps returns ops whose console control event and
// taskkill seams append to calls instead of running real commands.
func recordingTaskkillOps(calls *[]string, consoleErr, taskkillErr error) windowsProcessOps {
	return windowsProcessOps{
		sendConsoleCtrl: func(pid int) error {
			*calls = append(*calls, fmt.Sprintf("console pid=%d", pid))

			return consoleErr
		},
		runTaskkill: func(pid int, force bool) error {
			*calls = append(*calls, fmt.Sprintf("taskkill pid=%d force=%v", pid, force))

			return taskkillErr
		},
	}
}

// assertCalls verifies the recorded calls match want in order.
func assertCalls(t *testing.T, calls, want []string) {
	t.Helper()

	if len(calls) != len(want) {
		t.Fatalf("calls: got %v, want %v", calls, want)
	}
	for i := range want {
		if calls[i] != want[i] {
			t.Fatalf("calls: got %v, want %v", calls, want)
		}
	}
}

// goneSeamOps returns ops whose liveness seams simulate the given
// process state for pid 4242 (or any PID when the stubs are written to
// ignore the PID).
type goneSeamOpsOpts struct {
	openErr   error
	exitCode  uint32
	exitErr   error
	waitEvent uint32
	waitErr   error
	exited    bool
}

func goneSeamOps(t *testing.T, opts goneSeamOpsOpts) windowsProcessOps {
	t.Helper()

	return windowsProcessOps{
		openProcess: func(pid int) (windows.Handle, error) {
			if opts.openErr != nil {
				return windows.Handle(0), opts.openErr
			}

			return fakeGoneHandle, nil
		},
		getExitCode: func(h windows.Handle) (uint32, error) {
			return opts.exitCode, opts.exitErr
		},
		waitForExitSignal: func(h windows.Handle) (uint32, error) {
			return opts.waitEvent, opts.waitErr
		},
		readProcessExitTime: func(h windows.Handle) (windows.Filetime, bool) {
			if opts.exited {
				return windows.Filetime{HighDateTime: 1}, true
			}

			return windows.Filetime{}, false
		},
		listProcesses: func() ([]procSnapshotEntry, error) {
			return nil, nil
		},
	}
}

// TestKillProcessTree_GracefulOrder verifies that the graceful tree
// termination sends the console control event first and then runs
// taskkill /T without /F (T050).
func TestKillProcessTree_GracefulOrder(t *testing.T) {
	var calls []string
	ops := recordingTaskkillOps(&calls, nil, nil)

	if err := killProcessTreeWithOps(4242, false, ops); err != nil {
		t.Fatalf("killProcessTreeWithOps: %v", err)
	}

	assertCalls(t, calls, []string{"console pid=4242", "taskkill pid=4242 force=false"})
}

// TestKillProcessTree_GracefulIgnoresFailures verifies that failures of
// the graceful attempts are ignored (best effort).
func TestKillProcessTree_GracefulIgnoresFailures(t *testing.T) {
	var calls []string
	ops := recordingTaskkillOps(&calls, errors.New("no console"), errors.New("taskkill missing"))

	if err := killProcessTreeWithOps(4242, false, ops); err != nil {
		t.Fatalf("killProcessTreeWithOps: expected nil, got %v", err)
	}
}

// TestKillProcessTree_GracefulNeverForces verifies that the graceful
// termination never runs taskkill with /F, so no leader-only forced
// kill happens during the grace phase (T050).
func TestKillProcessTree_GracefulNeverForces(t *testing.T) {
	var forced bool

	ops := windowsProcessOps{
		sendConsoleCtrl: func(pid int) error { return nil },
		runTaskkill: func(pid int, force bool) error {
			if force {
				forced = true
			}

			return nil
		},
	}

	if err := killProcessTreeWithOps(4242, false, ops); err != nil {
		t.Fatalf("killProcessTreeWithOps: %v", err)
	}
	if forced {
		t.Error("the graceful termination must not force the tree kill")
	}
}

// TestKillProcessTree_ForceUsesTaskkillWithForce verifies that the
// forced tree termination runs taskkill /T /F only (T050).
func TestKillProcessTree_ForceUsesTaskkillWithForce(t *testing.T) {
	var calls []string
	ops := recordingTaskkillOps(&calls, nil, nil)

	if err := killProcessTreeWithOps(4242, true, ops); err != nil {
		t.Fatalf("killProcessTreeWithOps: %v", err)
	}

	assertCalls(t, calls, []string{"taskkill pid=4242 force=true"})
}

// TestKillProcessTree_ForceTaskkillFailureReturnsError verifies that a
// forced taskkill failure is returned (T050).
func TestKillProcessTree_ForceTaskkillFailureReturnsError(t *testing.T) {
	var calls []string
	ops := recordingTaskkillOps(&calls, nil, errors.New("taskkill not found"))

	if err := killProcessTreeWithOps(4242, true, ops); err == nil {
		t.Fatal("expected an error when the forced taskkill fails")
	}
}

// fakeGoneHandle is a fake process handle used by the processGone
// seam stubs.
var fakeGoneHandle = windows.Handle(0x1234)

// TestProcessGone_ExitCode259WithExitTime verifies that a process whose
// exit code is STILL_ACTIVE (259) but which has an exit time is
// reported gone (T050).
func TestProcessGone_ExitCode259WithExitTime(t *testing.T) {
	ops := goneSeamOps(t, goneSeamOpsOpts{
		exitCode:  stillActive,
		waitEvent: uint32(windows.WAIT_TIMEOUT),
		exited:    true,
	})

	if !processGoneWithOps(4242, ops) {
		t.Error("expected a process with exit code 259 and an exit time to be gone")
	}
}

// TestProcessGone_ExitCode259WithSignaledHandle verifies that a process
// whose exit code is STILL_ACTIVE (259) but whose handle was signaled
// is reported gone (T050).
func TestProcessGone_ExitCode259WithSignaledHandle(t *testing.T) {
	ops := goneSeamOps(t, goneSeamOpsOpts{
		exitCode:  stillActive,
		waitEvent: windows.WAIT_OBJECT_0,
	})

	if !processGoneWithOps(4242, ops) {
		t.Error("expected a process with exit code 259 and a signaled handle to be gone")
	}
}

// TestProcessGone_LiveWithExitCode259 verifies the residual: a live
// process can report exit code 259, and without a signaled handle or
// exit time it is treated as alive (T050).
func TestProcessGone_LiveWithExitCode259(t *testing.T) {
	ops := goneSeamOps(t, goneSeamOpsOpts{
		exitCode:  stillActive,
		waitEvent: uint32(windows.WAIT_TIMEOUT),
	})

	if processGoneWithOps(4242, ops) {
		t.Error("expected a live process with exit code 259 and no exit time to be alive")
	}
}

// TestProcessGone_AccessDenied verifies that an access denied error
// means the process is treated as alive (T050).
func TestProcessGone_AccessDenied(t *testing.T) {
	ops := goneSeamOps(t, goneSeamOpsOpts{openErr: windows.ERROR_ACCESS_DENIED})

	if processGoneWithOps(4242, ops) {
		t.Error("expected a process that cannot be opened to be alive")
	}
}

// TestProcessGone_NotFound verifies that an invalid parameter or not
// found error means the process is gone (T050).
func TestProcessGone_NotFound(t *testing.T) {
	ops := goneSeamOps(t, goneSeamOpsOpts{openErr: windows.ERROR_INVALID_PARAMETER})

	if !processGoneWithOps(4242, ops) {
		t.Error("expected a process that does not exist to be gone")
	}
}

// TestProcessGone_ExitedWithOtherCode verifies that a process whose
// exit code is not STILL_ACTIVE is gone (T050).
func TestProcessGone_ExitedWithOtherCode(t *testing.T) {
	ops := goneSeamOps(t, goneSeamOpsOpts{exitCode: 0})

	if !processGoneWithOps(4242, ops) {
		t.Error("expected a process that exited with another code to be gone")
	}
}

// TestProcessGone_GetExitCodeErrorIsGone verifies that a failing exit
// code read reports the process as gone.
func TestProcessGone_GetExitCodeErrorIsGone(t *testing.T) {
	ops := goneSeamOps(t, goneSeamOpsOpts{exitErr: errors.New("handle closed")})

	if !processGoneWithOps(4242, ops) {
		t.Error("expected a process whose exit code cannot be read to be gone")
	}
}

// liveTreeOps returns ops where the PIDs in alive report exit code 259
// (still running) and every other PID reports gone; openProcess fails
// for PIDs absent from the snapshot with ERROR_INVALID_PARAMETER.
func liveTreeOps(alive []int, snapshot []procSnapshotEntry) windowsProcessOps {
	aliveSet := make(map[int]bool, len(alive))
	for _, pid := range alive {
		aliveSet[pid] = true
	}

	return windowsProcessOps{
		openProcess: func(pid int) (windows.Handle, error) {
			if aliveSet[pid] {
				return fakeGoneHandle, nil
			}

			return windows.Handle(0), windows.ERROR_INVALID_PARAMETER
		},
		getExitCode: func(h windows.Handle) (uint32, error) {
			return stillActive, nil
		},
		waitForExitSignal: func(h windows.Handle) (uint32, error) {
			return uint32(windows.WAIT_TIMEOUT), nil
		},
		readProcessExitTime: func(h windows.Handle) (windows.Filetime, bool) {
			return windows.Filetime{}, false
		},
		listProcesses: func() ([]procSnapshotEntry, error) {
			return snapshot, nil
		},
	}
}

// TestProcessGroupAlive_LeaderAlive verifies that the tree is alive
// while the leader is alive, without consulting the snapshot (T069).
func TestProcessGroupAlive_LeaderAlive(t *testing.T) {
	var snapshotCalls int

	ops := liveTreeOps([]int{4242}, nil)
	ops.listProcesses = func() ([]procSnapshotEntry, error) {
		snapshotCalls++

		return nil, nil
	}

	if !processTreeAliveWithOps(4242, ops) {
		t.Error("expected the tree to be alive while the leader is alive")
	}
	if snapshotCalls != 0 {
		t.Fatalf("expected no snapshot walk while the leader is alive, got %d calls", snapshotCalls)
	}
}

// TestProcessGroupAlive_LiveDescendantKeepsTreeAlive verifies that the
// tree stays alive when the leader is gone but a descendant is still
// running (T069, BUG-24).
func TestProcessGroupAlive_LiveDescendantKeepsTreeAlive(t *testing.T) {
	snapshot := []procSnapshotEntry{
		{pid: 100, ppid: 0},
		{pid: 4242, ppid: 100},  // leader, gone
		{pid: 4243, ppid: 4242}, // child, alive
		{pid: 4244, ppid: 4243}, // grandchild, alive
	}
	ops := liveTreeOps([]int{4244}, snapshot)

	if !processTreeAliveWithOps(4242, ops) {
		t.Error("expected the tree to be alive while a grandchild is alive")
	}
}

// TestProcessGroupAlive_WholeTreeGone verifies that the tree is gone
// only when the leader and every descendant are gone (T069, BUG-24).
func TestProcessGroupAlive_WholeTreeGone(t *testing.T) {
	snapshot := []procSnapshotEntry{
		{pid: 100, ppid: 0},
		{pid: 4242, ppid: 100},
		{pid: 4243, ppid: 4242},
		{pid: 9999, ppid: 100}, // unrelated sibling, not a descendant
	}
	ops := liveTreeOps(nil, snapshot)

	if processTreeAliveWithOps(4242, ops) {
		t.Error("expected the tree to be gone once the leader and all descendants are gone")
	}
}

// TestProcessGroupAlive_DeepDescendantAlive verifies that a descendant
// several levels deep keeps the tree alive (T069).
func TestProcessGroupAlive_DeepDescendantAlive(t *testing.T) {
	snapshot := []procSnapshotEntry{
		{pid: 4242, ppid: 0},
		{pid: 4243, ppid: 4242},
		{pid: 4244, ppid: 4243},
		{pid: 4245, ppid: 4244},
		{pid: 4246, ppid: 4245},
	}
	ops := liveTreeOps([]int{4246}, snapshot)

	if !processTreeAliveWithOps(4242, ops) {
		t.Error("expected the tree to be alive while the deepest descendant is alive")
	}
}

// TestProcessGroupAlive_SnapshotFailureFallsBackToLeader verifies that
// a failing snapshot leaves only the leader deciding liveness (T069).
func TestProcessGroupAlive_SnapshotFailureFallsBackToLeader(t *testing.T) {
	ops := liveTreeOps(nil, nil)
	ops.listProcesses = func() ([]procSnapshotEntry, error) {
		return nil, errors.New("snapshot failed")
	}

	if processTreeAliveWithOps(4242, ops) {
		t.Error("expected the tree to be gone when the leader is gone and the snapshot fails")
	}
}

// TestProcessGroupAlive_PIDDescendantCycleTerminates verifies the PID
// cycle guard: a snapshot where two PIDs are each other's parent
// terminates instead of looping forever (T069).
func TestProcessGroupAlive_PIDDescendantCycleTerminates(t *testing.T) {
	snapshot := []procSnapshotEntry{
		{pid: 4242, ppid: 4243},
		{pid: 4243, ppid: 4242},
	}
	ops := liveTreeOps(nil, snapshot)

	if processTreeAliveWithOps(4242, ops) {
		t.Error("expected the tree to be gone when no process in the cycle is alive")
	}
}

// TestProcessGroupAlive_NonPositivePID verifies that a non-positive PID
// is never alive (T069).
func TestProcessGroupAlive_NonPositivePID(t *testing.T) {
	ops := liveTreeOps([]int{0, -1}, nil)

	if processTreeAliveWithOps(0, ops) {
		t.Error("expected processTreeAliveWithOps(0) to be false")
	}
	if processTreeAliveWithOps(-1, ops) {
		t.Error("expected processTreeAliveWithOps(-1) to be false")
	}
}
