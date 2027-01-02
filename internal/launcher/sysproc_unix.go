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

// signalGroup sends sig to the process group led by pid. It never
// falls back to signaling the single process with pid: when the group
// does not exist, it returns os.ErrProcessDone.
func signalGroup(pid int, sig syscall.Signal) error {
	if err := syscall.Kill(-pid, sig); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}

		return err
	}

	return nil
}

// forceKillGroup sends SIGKILL to the process group led by pid. It does
// not wait for the processes to exit; the caller owns the wait.
func forceKillGroup(pid int) error { return signalGroup(pid, syscall.SIGKILL) }

func processGone(pid int) bool {
	if err := syscall.Kill(pid, 0); err != nil {
		return errors.Is(err, syscall.ESRCH)
	}

	return isZombie(pid)
}

// processGroupAlive reports whether the process group led by pid still has
// live members, even when the leader itself has already exited. Processes
// that are zombies do not count: they are dead, so the group is gone when
// it has no live member left.
func processGroupAlive(pid int) bool {
	if pid <= 0 {
		return false
	}

	err := syscall.Kill(-pid, 0)
	if err != nil {
		return errors.Is(err, syscall.EPERM)
	}

	return groupHasLiveProcess(pid)
}
