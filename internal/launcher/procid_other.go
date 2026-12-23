//go:build !linux && !darwin && !windows

package launcher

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

// processStartTime cannot be determined on this platform, so the identity of
// a tracked process cannot be verified and only its liveness is checked.
func processStartTime(_ int) (uint64, bool) {
	return 0, false
}
