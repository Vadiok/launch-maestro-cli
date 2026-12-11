//go:build windows

package launcher

import (
	"errors"
	"os"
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

// Windows doesn't has POSIX signals & process groups - finishing the process directly
func killProcessGroup(pid int, _ syscall.Signal) error { return terminateProcess(pid) }
func terminateProcess(pid int) error                   { return killWindows(pid) }
func forceKillProcess(pid int) error                   { return killWindows(pid) }

func killWindows(pid int) error {
	h, err := windows.OpenProcess(
		windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION,
		false, uint32(pid))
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
