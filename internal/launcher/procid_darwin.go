//go:build darwin

package launcher

import (
	"strconv"

	"golang.org/x/sys/unix"
)

// processHandle cannot pin a process instance on this platform, so the
// comparison of the start time is the only protection against a process
// identifier that was taken over by an unrelated process.
type processHandle struct {
	// ok reports whether the instance was pinned. It is always false on
	// this platform, which leaves the start-time comparison as the only
	// protection.
	ok bool
}

// openProcessHandle does not pin the process instance on this platform.
func openProcessHandle(_ int) processHandle {
	return processHandle{ok: false}
}

// confirmed reports that the identity of the pinned process cannot be
// confirmed on this platform.
func (h processHandle) confirmed(_ uint64) bool {
	return false
}

// signalTermination reports that the pinned process cannot be signaled on
// this platform.
func (h processHandle) signalTermination() bool {
	return false
}

// forceTermination reports that the pinned process cannot be killed on this
// platform.
func (h processHandle) forceTermination() bool {
	return false
}

// close releases the pinned instance. There is none on this platform.
func (h processHandle) close() {}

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
