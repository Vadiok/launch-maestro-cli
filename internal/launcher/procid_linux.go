//go:build linux

package launcher

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

// processHandle pins one process instance, so that a process identifier that
// is taken over by an unrelated process after the handle was opened can never
// receive the signal.
type processHandle struct {
	// pidfd is the descriptor of the pinned process, or -1 when the
	// instance could not be pinned.
	pidfd int
	// pid is the process identifier of the pinned process.
	pid int
	// ok reports whether the instance was pinned.
	ok bool
}

// openProcessHandle pins the process instance of the given PID. The handle
// is not ok when the instance could not be pinned, which leaves the
// comparison of the start time as the only protection.
func openProcessHandle(pid int) processHandle {
	pidfd, err := unix.PidfdOpen(pid, 0)
	if err != nil {
		return processHandle{pidfd: -1, pid: pid}
	}

	return processHandle{pidfd: pidfd, pid: pid, ok: true}
}

// confirmed reports whether the pinned process is still the one that was
// recorded, by comparing its start time with the recorded one.
func (h processHandle) confirmed(startTime uint64) bool {
	if !h.ok {
		return false
	}

	current, ok := processStartTime(h.pid)
	if !ok {
		return false
	}

	return current == startTime
}

// signalTermination sends the termination signal to the pinned process and
// reports whether it was delivered.
func (h processHandle) signalTermination() bool {
	if !h.ok {
		return false
	}

	return unix.PidfdSendSignal(h.pidfd, unix.SIGTERM, nil, 0) == nil
}

// forceTermination kills the pinned process and reports whether the signal
// was delivered.
func (h processHandle) forceTermination() bool {
	if !h.ok {
		return false
	}

	return unix.PidfdSendSignal(h.pidfd, unix.SIGKILL, nil, 0) == nil
}

// close releases the pinned instance.
func (h processHandle) close() {
	if h.ok {
		_ = unix.Close(h.pidfd)
	}
}

// processStartTime returns the start time of the process with the given PID,
// as reported by field 22 of /proc/<pid>/stat (clock ticks since boot). The
// value identifies the process instance, so a PID that was reused by another
// process yields a different value. It returns false when the process does
// not exist or when its start time cannot be read.
func processStartTime(pid int) (uint64, bool) {
	fields, ok := readProcStatFields(pid)
	if !ok {
		return 0, false
	}

	// The fields start at field 3 (state), so the start time (field 22) is
	// the 20th field of the slice.
	const startTimeIndex = 19
	if len(fields) <= startTimeIndex {
		return 0, false
	}

	startTime, err := strconv.ParseUint(fields[startTimeIndex], 10, 64)
	if err != nil {
		return 0, false
	}

	return startTime, true
}

// readProcStatFields reads /proc/<pid>/stat and returns its fields, starting
// with the process state (field 3). The executable name (field 2) is skipped,
// because it is wrapped in parentheses and may contain spaces and
// parentheses itself. It returns false when the file cannot be read.
func readProcStatFields(pid int) ([]string, bool) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return nil, false
	}

	closeParen := strings.LastIndex(string(data), ")")
	if closeParen < 0 {
		return nil, false
	}

	return strings.Fields(string(data[closeParen+1:])), true
}
