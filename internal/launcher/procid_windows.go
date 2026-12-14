//go:build windows

package launcher

import (
	"golang.org/x/sys/windows"
)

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
