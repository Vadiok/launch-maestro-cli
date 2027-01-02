//go:build unix

package testutil

import (
	"errors"
	"os/exec"
	"syscall"
)

// applySysProcAttr starts the child in its own process group so the
// test owns the whole group via PGID and background children spawned
// by the payload script stay in that group.
func applySysProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

// alive reports whether the process or any member of its process group
// is still live. Reaped processes are observed as gone because the
// child is reaped by a background Wait as soon as it exits.
func (p *TrappedProcess) alive() bool {
	if p.PID <= 0 {
		return false
	}

	// A live leader keeps the process alive even when its group is
	// otherwise empty.
	if err := syscall.Kill(p.PID, 0); err == nil {
		return true
	}

	// The leader may have exited while background children keep the
	// group alive; the trapped process counts as alive until the
	// whole group is gone.
	return p.groupAlive()
}

// groupAlive reports whether any process remains in the group led by
// PGID. Permission errors count as alive: the members exist.
func (p *TrappedProcess) groupAlive() bool {
	if p.PGID <= 0 {
		return false
	}

	err := syscall.Kill(-p.PGID, 0)

	return err == nil || errors.Is(err, syscall.EPERM)
}

// kill sends SIGKILL to the process group and then to the leader
// itself, both scoped to the ids this test created. Errors from
// already-dead targets are ignored; killing twice is a no-op.
func (p *TrappedProcess) kill() {
	if p.PID <= 0 || p.killed {
		return
	}
	p.killed = true

	_ = syscall.Kill(-p.PGID, syscall.SIGKILL)
	_ = syscall.Kill(p.PID, syscall.SIGKILL)
}
