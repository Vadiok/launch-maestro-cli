//go:build unix

package launcher

import (
	"errors"
	"os"
	"syscall"
	"time"
)

var errProcessGroupNotTerminatedGracefully = errors.New("process group did not terminate gracefully")

func sysProcAttr(detached bool) *syscall.SysProcAttr {
	if detached {
		return &syscall.SysProcAttr{Setsid: true}
	}

	return &syscall.SysProcAttr{Setpgid: true, Pgid: 0}
}

// killProcessGroup sends sig to the process group led by pid.
func killProcessGroup(pid int, sig syscall.Signal) error { return signalPid(-pid, sig) }

// terminateProcess sends SIGTERM to the process group led by pid, falling
// back to the single process when the group no longer exists.
func terminateProcess(pid int) error { return signalProcessGroup(pid, syscall.SIGTERM) }

// killProcessGroupWithWatchdog terminates the process group with a more
// robust approach that ensures all processes are killed.
func killProcessGroupWithWatchdog(pid int, force bool) error {
	// Send signal to the process group
	sig := syscall.SIGTERM
	if force {
		sig = syscall.SIGKILL
	}

	err := signalProcessGroup(pid, sig)
	if err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}

	// Give processes a moment to exit
	time.Sleep(50 * time.Millisecond)

	// Check if the process is still gone
	if processGone(pid) {
		return nil
	}

	// If still alive, try again with SIGKILL
	if force {
		return signalProcessGroup(pid, syscall.SIGKILL)
	}

	return errProcessGroupNotTerminatedGracefully
}

// signalProcessGroup sends sig to the process group led by pid. Processes
// started by launch-maestro are group leaders, so the whole group is
// signaled and the children of the process die as well. When the group does
// not exist, the signal is sent to the single process instead.
func signalProcessGroup(pid int, sig syscall.Signal) error {
	err := syscall.Kill(-pid, sig)
	if err == nil {
		return nil
	}
	if !errors.Is(err, syscall.ESRCH) {
		return err
	}

	return signalPid(pid, sig)
}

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

// processGroupAlive reports whether the process group led by pid still has
// members, even when the leader itself has already exited.
func processGroupAlive(pid int) bool {
	if pid <= 0 {
		return false
	}

	err := syscall.Kill(-pid, 0)
	if err == nil {
		return true
	}

	return errors.Is(err, syscall.EPERM)
}
