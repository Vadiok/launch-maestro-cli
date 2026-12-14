//go:build !linux && !darwin && !windows

package launcher

// processStartTime cannot be determined on this platform, so the identity of
// a tracked process cannot be verified and only its liveness is checked.
func processStartTime(_ int) (uint64, bool) {
	return 0, false
}
