//go:build unix && !linux && !darwin

package launcher

// isZombie reports whether the process with the given PID is a zombie, that
// is a process that exited but was not reaped by its parent yet. The state
// of the process cannot be read on this platform, so a zombie is reported as
// running until its parent reaps it.
func isZombie(_ int) bool { return false }

// groupHasLiveProcess reports whether the process group led by pid has at
// least one process that is not a zombie.
func groupHasLiveProcess(pid int) bool {
	return true
}
