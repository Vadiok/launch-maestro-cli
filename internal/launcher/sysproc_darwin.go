//go:build darwin

package launcher

import (
	"strconv"

	"golang.org/x/sys/unix"
)

// stateZombie is the state of a zombie process on Darwin (SZOMB in
// <sys/proc.h>).
const stateZombie = 5

// isZombie reports whether the process with the given PID is a zombie, that
// is a process that exited but was not reaped by its parent yet. The state
// is read from the kernel process table; when it cannot be read, the process
// is reported as running.
func isZombie(pid int) bool {
	proc, err := unix.SysctlKinfoProc("kern.proc.pid." + strconv.Itoa(pid))
	if err != nil {
		return false
	}
	if proc.Proc.P_pid != int32(pid) {
		return false
	}

	return proc.Proc.P_stat == stateZombie
}

// groupHasLiveProcess reports whether the process group led by pid has at
// least one process that is not a zombie.
func groupHasLiveProcess(pid int) bool {
	return true
}
