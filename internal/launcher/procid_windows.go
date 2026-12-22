//go:build windows

package launcher

import (
	"golang.org/x/sys/windows"
)

// processHandle pins one process instance, so that a process identifier that
// is taken over by an unrelated process after the handle was opened can never
// receive the signal.
type processHandle struct {
	// handle is the handle of the pinned process.
	handle windows.Handle
	// ok reports whether the instance was pinned.
	ok bool
}

// openProcessHandle pins the process instance of the given PID. The handle
// is not ok when the instance could not be pinned, which leaves the
// comparison of the start time as the only protection.
func openProcessHandle(pid int) processHandle {
	handle, err := windows.OpenProcess(
		windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.PROCESS_TERMINATE,
		false,
		uint32(pid),
	)
	if err != nil {
		return processHandle{}
	}

	return processHandle{handle: handle, ok: true}
}

// confirmed reports whether the pinned process is still the one that was
// recorded, by comparing its creation time with the recorded start time. The
// creation time is read from the pinned handle, so that the answer belongs
// to the process that the signal will reach.
func (h processHandle) confirmed(startTime uint64) bool {
	if !h.ok {
		return false
	}

	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(h.handle, &creation, &exit, &kernel, &user); err != nil {
		return false
	}

	return uint64(creation.HighDateTime)<<32|uint64(creation.LowDateTime) == startTime
}

// signalTermination reports that the graceful termination of the pinned
// process is not possible on this platform: the process tree is stopped with
// taskkill, which sends the close request to the windows of the process.
func (h processHandle) signalTermination() bool {
	return false
}

// forceTermination kills the pinned process and reports whether it was
// killed.
func (h processHandle) forceTermination() bool {
	if !h.ok {
		return false
	}

	return windows.TerminateProcess(h.handle, 1) == nil
}

// close releases the pinned instance.
func (h processHandle) close() {
	if h.ok {
		_ = windows.CloseHandle(h.handle)
	}
}

// processStartTime returns the creation time of the process with the given
// PID, in 100-nanosecond intervals since the Windows epoch. The value
// identifies the process instance, so a PID that was reused by another
// process yields a different value. It returns false when the process does
// not exist or when its creation time cannot be read.
func processStartTime(pid int) (uint64, bool) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0, false
	}
	defer windows.CloseHandle(handle)

	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &creation, &exit, &kernel, &user); err != nil {
		return 0, false
	}

	return uint64(creation.HighDateTime)<<32 | uint64(creation.LowDateTime), true
}
