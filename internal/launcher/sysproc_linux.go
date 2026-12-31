//go:build linux

package launcher

import (
	"os"
	"strconv"
)

func isZombie(pid int) bool {
	fields, ok := readProcStatFields(pid)
	if !ok {
		return false
	}

	return len(fields) > 0 && fields[0] == "Z"
}

// groupHasLiveProcess reports whether the process group led by pid has at
// least one process that is not a zombie.
func groupHasLiveProcess(pid int) bool {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		// The processes cannot be inspected, so the group is
		// conservatively reported as alive.
		return true
	}

	for _, entry := range entries {
		p, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}

		fields, ok := readProcStatFields(p)
		if !ok || len(fields) < 3 {
			continue
		}

		pgrp, err := strconv.Atoi(fields[2])
		if err != nil || pgrp != pid {
			continue
		}

		if fields[0] != "Z" {
			return true
		}
	}

	return false
}
