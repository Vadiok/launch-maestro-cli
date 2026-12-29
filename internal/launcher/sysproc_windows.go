//go:build windows

package launcher

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"

	"golang.org/x/sys/windows"
)

func sysProcAttr(detached bool) *syscall.SysProcAttr {
	flags := uint32(windows.CREATE_NEW_PROCESS_GROUP)
	if detached {
		flags |= windows.DETACHED_PROCESS
	}
	return &syscall.SysProcAttr{CreationFlags: flags}
}

// killProcessGroup terminates the process and its descendants. Windows has
// no POSIX process groups, so the whole tree is terminated with taskkill.
func killProcessGroup(pid int, _ syscall.Signal) error { return killProcessTree(pid, false) }

// terminateProcess terminates the process and all of its descendants.
func terminateProcess(pid int) error { return killProcessTree(pid, false) }

// forceKillProcess terminates the process and all of its descendants without
// giving them a chance to clean up.
func forceKillProcess(pid int) error { return killProcessTree(pid, true) }

// killProcessGroupWithWatchdog terminates the process tree on Windows. Since
// taskkill with /T already terminates the whole tree, this is equivalent to
// forceKillProcess when force is true, and to killProcessGroup otherwise.
func killProcessGroupWithWatchdog(pid int, force bool) error {
	if force {
		return forceKillProcess(pid)
	}
	return killProcessGroup(pid, 0)
}

// killProcessTree terminates the process with pid and all of its descendants
// using taskkill. When taskkill is not available, the process itself is
// terminated directly.
func killProcessTree(pid int, force bool) error {
	args := []string{"/PID", strconv.Itoa(pid), "/T"}
	if force {
		args = append(args, "/F")
	}

	//nolint:gosec,noctx // The command is a fixed executable and the only
	// variable argument is the PID of the process to terminate. The context
	// must not be canceled: the kill has to be carried out.
	cmd := exec.CommandContext(context.Background(), "taskkill", args...)
	output, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}

	// Fall back to terminating the process itself when taskkill failed.
	killErr := killWindows(pid)
	if killErr == nil {
		return nil
	}
	if errors.Is(killErr, os.ErrProcessDone) {
		return os.ErrProcessDone
	}

	return fmt.Errorf("taskkill failed: %w: %s", err, strings.TrimSpace(string(output)))
}

func killWindows(pid int) error {
	h, err := windows.OpenProcess(
		windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION,
		false, uint32(pid),
	)
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return os.ErrProcessDone
		}

		return err
	}
	defer windows.CloseHandle(h)

	return windows.TerminateProcess(h, 1)
}

// stillActive — Win32 exit code STILL_ACTIVE (259): GetExitCodeProcess
const stillActive = 259

func processGone(pid int) bool {
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return false // Process belongs to another user
		}

		return true
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return true
	}

	return code != stillActive
}

// processGroupAlive reports whether the process with pid is still running.
// Windows has no POSIX process groups, so the liveness of the leader is the
// best available approximation; taskkill /T terminates the whole tree.
func processGroupAlive(pid int) bool {
	return pid > 0 && !processGone(pid)
}
