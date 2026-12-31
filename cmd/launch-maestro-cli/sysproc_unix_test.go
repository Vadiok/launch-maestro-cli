//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// setProcessGroupLeader makes cmd a process group leader, so that group
// signals reach the process even when it is not the session leader.
func setProcessGroupLeader(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
