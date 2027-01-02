//go:build windows

package testutil

import (
	"os/exec"
	"syscall"
)

// applySysProcAttr starts the child in its own process group so the
// test owns the whole group via PGID, mirroring the unix behavior as
// closely as the platform allows.
func applySysProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP,
	}
}

// alive reports whether the trapped process is still running. Windows
// has no signal-based probe, so liveness is observed through the exec
// handle: once the process has been reaped by the background Wait, it
// is gone.
func (p *TrappedProcess) alive() bool {
	return p.cmd != nil && p.cmd.Process != nil && p.cmd.ProcessState == nil
}

// kill terminates exactly the trapped process through its exec handle.
// Windows process groups are not POSIX groups; PGID mirrors PID and
// group teardown degrades to terminating the leader.
func (p *TrappedProcess) kill() {
	if p.PID <= 0 || p.killed {
		return
	}
	p.killed = true

	if p.cmd != nil && p.cmd.Process != nil {
		// Best effort teardown: cleanup must never panic, and
		// killing an already-dead process is fine.
		_ = p.cmd.Process.Kill()
	}
}
