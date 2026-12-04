//go:build !linux

package launcher

import (
	"errors"
	"syscall"
)

// sysProcAttr returns a zero SysProcAttr on platforms where starting a new
// session is not supported via these fields.
func sysProcAttr(detached bool) *syscall.SysProcAttr {
	return &syscall.SysProcAttr{}
}

// killProcessGroup sends sig to the process with pid. On non-Linux
// platforms killing a whole process group is not supported here, so only
// the process itself is signaled.
func killProcessGroup(pid int, sig syscall.Signal) error {
	return syscall.Kill(pid, sig)
}

// processGone reports whether the process with pid no longer exists.
func processGone(pid int) bool {
	err := syscall.Kill(pid, syscall.Signal(0))

	return errors.Is(err, syscall.ESRCH)
}
