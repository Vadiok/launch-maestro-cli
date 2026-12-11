//go:build unix

package launcher

import (
	"errors"
	"os"
	"syscall"
)

func sysProcAttr(detached bool) *syscall.SysProcAttr {
	if detached {
		return &syscall.SysProcAttr{Setsid: true}
	}

	return &syscall.SysProcAttr{Setpgid: true, Pgid: 0}
}

func killProcessGroup(pid int, sig syscall.Signal) error { return signalPid(-pid, sig) }
func terminateProcess(pid int) error                     { return signalPid(pid, syscall.SIGTERM) }
func forceKillProcess(pid int) error                     { return signalPid(pid, syscall.SIGKILL) }

func signalPid(pid int, sig syscall.Signal) error {
	if err := syscall.Kill(pid, sig); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}

		return err
	}

	return nil
}

func processGone(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return errors.Is(err, syscall.ESRCH)
	}

	return isZombie(pid)
}
