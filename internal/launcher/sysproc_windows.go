//go:build windows

package launcher

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func sysProcAttr(detached bool) *syscall.SysProcAttr {
	flags := uint32(windows.CREATE_NEW_PROCESS_GROUP)
	if detached {
		flags |= windows.DETACHED_PROCESS
	}
	return &syscall.SysProcAttr{CreationFlags: flags}
}

// procSnapshotEntry describes one process in a toolhelp process
// snapshot: its PID and the PID of its parent.
type procSnapshotEntry struct {
	pid  int
	ppid int
}

// windowsProcessOps groups the operations the Windows process tree
// termination and liveness checks depend on. Production code uses
// defaultWindowsProcessOps; tests pass stub implementations explicitly
// instead of mutating package-level state (research decision 17).
type windowsProcessOps struct {
	// sendConsoleCtrl sends a console control event to the process with
	// the given PID.
	sendConsoleCtrl func(pid int) error
	// runTaskkill runs taskkill for the process with the given PID.
	// When force is true, taskkill receives /F.
	runTaskkill func(pid int, force bool) error
	// openProcess opens a handle for the process with the given PID
	// with PROCESS_QUERY_LIMITED_INFORMATION access.
	openProcess func(pid int) (windows.Handle, error)
	// getExitCode reads the exit code of the process behind the given
	// handle.
	getExitCode func(h windows.Handle) (uint32, error)
	// waitForExitSignal waits zero milliseconds for the given handle,
	// returning WAIT_OBJECT_0 when the process has exited.
	waitForExitSignal func(h windows.Handle) (uint32, error)
	// readProcessExitTime returns the exit time of the process behind
	// the given handle, reporting false when it is zero or unreadable.
	readProcessExitTime func(h windows.Handle) (windows.Filetime, bool)
	// listProcesses returns a snapshot of all processes with their PID
	// and parent PID, used to walk the process tree.
	listProcesses func() ([]procSnapshotEntry, error)
}

// defaultWindowsProcessOps returns the real implementations of the
// Windows process operations.
func defaultWindowsProcessOps() windowsProcessOps {
	return windowsProcessOps{
		sendConsoleCtrl: func(pid int) error {
			return windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(pid))
		},
		runTaskkill: func(pid int, force bool) error {
			return runTaskkillCommand(pid, force)
		},
		openProcess: func(pid int) (windows.Handle, error) {
			return windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
		},
		getExitCode: func(h windows.Handle) (uint32, error) {
			var code uint32
			if err := windows.GetExitCodeProcess(h, &code); err != nil {
				return 0, err
			}

			return code, nil
		},
		waitForExitSignal: func(h windows.Handle) (uint32, error) {
			return windows.WaitForSingleObject(h, 0)
		},
		readProcessExitTime: func(h windows.Handle) (windows.Filetime, bool) {
			var creation, exit, kernel, user windows.Filetime
			if err := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
				return windows.Filetime{}, false
			}
			if exit == (windows.Filetime{}) {
				return windows.Filetime{}, false
			}

			return exit, true
		},
		listProcesses: listProcessesSnapshot,
	}
}

// killProcessGroup terminates the process and its descendants. Windows
// has no POSIX process groups, so the whole tree is terminated with
// taskkill.
func killProcessGroup(pid int, _ syscall.Signal) error {
	return killProcessTreeWithOps(pid, false, defaultWindowsProcessOps())
}

// terminateProcess terminates the process and all of its descendants.
func terminateProcess(pid int) error {
	return killProcessTreeWithOps(pid, false, defaultWindowsProcessOps())
}

// forceKillProcess terminates the process and all of its descendants
// without giving them a chance to clean up.
func forceKillProcess(pid int) error {
	return killProcessTreeWithOps(pid, true, defaultWindowsProcessOps())
}

// killProcessGroupWithWatchdog terminates the process tree on Windows.
// Since taskkill with /T already terminates the whole tree, this is
// equivalent to forceKillProcess when force is true, and to
// killProcessGroup otherwise.
func killProcessGroupWithWatchdog(pid int, force bool) error {
	if force {
		return forceKillProcess(pid)
	}
	return killProcessGroup(pid, 0)
}

// killProcessTreeWithOps terminates the process with pid and all of its
// descendants. When force is false the termination is graceful: a
// console control event is attempted when the child shares a console,
// then taskkill runs with /T and without /F; failures of these
// best-effort attempts are ignored. For detached processes (created
// with DETACHED_PROCESS, no console) the console event is skipped or
// fails and taskkill /T remains the graceful fallback; graceful
// shutdown is best effort for detached processes and forced tree
// termination after the grace period is the guarantee. When force is
// true, taskkill runs with /T and /F and its failure is returned: there
// is no leader-only fallback, because that would orphan the
// descendants.
func killProcessTreeWithOps(pid int, force bool, ops windowsProcessOps) error {
	if !force {
		// Best effort: the console control event only reaches
		// processes that share a console, and taskkill /T
		// without /F is the graceful tree fallback.
		_ = ops.sendConsoleCtrl(pid)
		_ = ops.runTaskkill(pid, false)

		return nil
	}

	if err := ops.runTaskkill(pid, true); err != nil {
		return err
	}

	return nil
}

// runTaskkillCommand runs taskkill for the process with the given PID
// and all of its descendants. When force is true, taskkill receives
// /F.
func runTaskkillCommand(pid int, force bool) error {
	args := []string{"/PID", strconv.Itoa(pid), "/T"}
	if force {
		args = append(args, "/F")
	}

	//nolint:gosec,noctx // The command is a fixed executable and the only
	// variable argument is the PID of the process to terminate. The context
	// must not be canceled: the kill has to be carried out.
	cmd := exec.CommandContext(context.Background(), "taskkill", args...)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("taskkill failed: %w: %s", err, strings.TrimSpace(string(output)))
	}

	return nil
}

// listProcessesSnapshot returns a snapshot of all running processes via
// the toolhelp API, pairing every PID with its parent PID.
func listProcessesSnapshot() ([]procSnapshotEntry, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("create toolhelp process snapshot: %w", err)
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()

	var entries []procSnapshotEntry

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))

	if err := windows.Process32First(snapshot, &entry); err != nil {
		if errors.Is(err, syscall.ERROR_NO_MORE_FILES) {
			return entries, nil
		}

		return nil, fmt.Errorf("read the first process entry: %w", err)
	}

	for {
		entries = append(entries, procSnapshotEntry{
			pid:  int(entry.ProcessID),
			ppid: int(entry.ParentProcessID),
		})

		if err := windows.Process32Next(snapshot, &entry); err != nil {
			if errors.Is(err, syscall.ERROR_NO_MORE_FILES) {
				break
			}

			return nil, fmt.Errorf("read process entry %d: %w", entry.ProcessID, err)
		}
	}

	return entries, nil
}

// stillActive — Win32 exit code STILL_ACTIVE (259): GetExitCodeProcess
const stillActive = 259

// processGone reports whether the process with the given PID is gone.
// See processGoneWithOps for the semantics.
func processGone(pid int) bool {
	return processGoneWithOps(pid, defaultWindowsProcessOps())
}

// processGoneWithOps reports whether the process with the given PID is
// gone. The exit code of a still-running process is STILL_ACTIVE (259),
// so a code of 259 is ambiguous: it is disambiguated with
// WaitForSingleObject on the handle (WAIT_OBJECT_0 when the process
// has exited) and with the exit time of GetProcessTimes.
func processGoneWithOps(pid int, ops windowsProcessOps) bool {
	h, err := ops.openProcess(pid)
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return false // The process belongs to another user.
		}

		return true // The process does not exist.
	}
	defer func() { _ = windows.CloseHandle(h) }()

	code, err := ops.getExitCode(h)
	if err != nil || code != stillActive {
		return true
	}

	// The process reports STILL_ACTIVE as its exit code, which also
	// happens while the process is still running.
	if event, err := ops.waitForExitSignal(h); err == nil && event == windows.WAIT_OBJECT_0 {
		return true
	}
	if _, exited := ops.readProcessExitTime(h); exited {
		return true
	}

	return false
}

// processGroupAlive reports whether the process tree rooted at pid is
// still running. Windows has no POSIX process groups, so the tree is
// walked with a toolhelp process snapshot: the group stays alive while
// the leader or any descendant is alive, which keeps the stop wait and
// the escalation running until the whole tree is gone.
func processGroupAlive(pid int) bool {
	return processTreeAliveWithOps(pid, defaultWindowsProcessOps())
}

// processTreeAliveWithOps reports whether the process tree rooted at
// pid is still running: the leader or any of its descendants is
// alive. When the process snapshot cannot be taken, only the leader
// decides liveness.
func processTreeAliveWithOps(pid int, ops windowsProcessOps) bool {
	if pid <= 0 {
		return false
	}
	if !processGoneWithOps(pid, ops) {
		return true
	}

	return treeHasLiveDescendant(pid, ops)
}

// treeHasLiveDescendant reports whether any descendant of pid in the
// process snapshot is still alive. The children map is built once and
// the tree is walked breadth-first; a PID cycle guard keeps the walk
// finite. Descendants that cannot be opened are treated as alive,
// mirroring the leader semantics of processGoneWithOps.
func treeHasLiveDescendant(pid int, ops windowsProcessOps) bool {
	snapshot, err := ops.listProcesses()
	if err != nil {
		return false
	}

	children := make(map[int][]int, len(snapshot))
	for _, entry := range snapshot {
		children[entry.ppid] = append(children[entry.ppid], entry.pid)
	}

	visited := map[int]bool{pid: true}
	queue := []int{pid}
	for len(queue) > 0 {
		parent := queue[0]
		queue = queue[1:]

		for _, child := range children[parent] {
			if visited[child] {
				continue
			}
			visited[child] = true

			if !processGoneWithOps(child, ops) {
				return true
			}

			queue = append(queue, child)
		}
	}

	return false
}
