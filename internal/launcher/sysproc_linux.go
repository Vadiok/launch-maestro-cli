//go:build linux

package launcher

import "syscall"

// sysProcAttr returns SysProcAttr that starts the process in its own
// process group, so detached commands outlive the CLI. Linux-specific.
func sysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		Setpgid: true,
		Pgid:    0,
	}
}
