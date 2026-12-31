//go:build !windows

package api

import (
	"os/exec"
	"syscall"
)

// setProcessGroupLeader makes cmd a process group leader, so that group
// signals reach the process even when it is not the session leader.
func setProcessGroupLeader(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// killTestProcessForTest sends SIGKILL to the process with the given pid,
// best effort; it is a no-op on platforms without POSIX signals.
func killTestProcessForTest(pid int) {
	_ = syscall.Kill(pid, syscall.SIGKILL)
}
