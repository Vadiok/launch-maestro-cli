//go:build linux

package launcher

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"strings"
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

	if err := killProcessGroup(cmd.Process.Pid, syscall.SIGTERM); err != nil {
		t.Fatalf("killProcessGroup: %v", err)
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

	// No orphaned sleep 300 processes must remain.
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !processCommandRunning("sleep 300") {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("orphaned sleep 300 processes still running after killing the process group")
}

// processCommandRunning reports whether a process whose command line
// contains command is present in /proc.
func processCommandRunning(command string) bool {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return false
	}

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if _, err := strconv.Atoi(entry.Name()); err != nil {
			continue
		}
		data, err := os.ReadFile("/proc/" + entry.Name() + "/cmdline")
		if err != nil {
			continue
		}
		cmdline := strings.ReplaceAll(string(data), "\x00", " ")
		if strings.Contains(cmdline, command) {
			return true
		}
	}

	return false
}
