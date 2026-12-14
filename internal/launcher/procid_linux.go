//go:build linux

package launcher

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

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
