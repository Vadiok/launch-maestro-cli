//go:build linux

package launcher

import (
	"context"
	"os/exec"
	"syscall"
	"testing"
	"time"
)

// TestKillProcessGroup_KillsChildProcesses verifies that killing a process
// group kills the shell and its children, so shell children do not become
// orphans on timeout or cancellation.
func TestKillProcessGroup_KillsChildProcesses(t *testing.T) {
	cmd := exec.CommandContext(context.Background(), "sh", "-c", "sleep 300 & sleep 300 & wait")
	cmd.SysProcAttr = sysProcAttr(false)
	if err := cmd.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if err := signalGroup(cmd.Process.Pid, syscall.SIGTERM); err != nil {
		t.Fatalf("signalGroup: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case <-done:
		// The shell terminated after receiving the signal.
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("process group was not killed: child processes may have been orphaned")
	}

	// No orphaned member of the killed process group may remain; the wait
	// is scoped to the exact group, never to a command pattern.
	waitForGroupGone(t, cmd.Process.Pid)
}
