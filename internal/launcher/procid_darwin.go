//go:build darwin

package launcher

import (
	"strconv"

	"golang.org/x/sys/unix"
)

// processStartTime returns the start time of the process with the given PID,
// as reported by the kernel process table. The value identifies the process
// instance, so a PID that was reused by another process yields a different
// value. It returns false when the process does not exist or when its start
// time cannot be read.
func processStartTime(pid int) (uint64, bool) {
	proc, err := unix.SysctlKinfoProc("kern.proc.pid." + strconv.Itoa(pid))
	if err != nil {
		return 0, false
	}
	if proc.Proc.P_pid != int32(pid) {
		return 0, false
	}

	start := proc.Proc.P_starttime

	return uint64(start.Sec)*1_000_000 + uint64(start.Usec), true
}
