//go:build linux

package launcher

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

// TestLauncher_Stop_KillsProcessGroup verifies that stopping a detached
// command also stops the children it spawned, so that no processes are
// orphaned.
func TestLauncher_Stop_KillsProcessGroup(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	yamlContent := `
commands:
  - name: "parent"
    cmd: "sh"
    args: ["-c", "sleep 300 & sleep 300 & wait"]
    detach: true
`
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	launch := New(logger.New(), cfg, WithPIDStore(filepath.Join(tmpDir, "pids.json")))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := launch.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	if !waitForCommandRunning(t, "sleep 300", 5*time.Second) {
		t.Fatal("the child processes were not started")
	}

	stopCtx, cancelStop := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelStop()

	if _, err := launch.Stop(stopCtx, "parent", StopOptions{}); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	// Force kill any remaining sleep processes that might not have been stopped
	defer func() {
		if processCommandRunning("sleep 300") {
			runShellCommand("pkill -f 'sleep 300' || true")
		}
	}()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !processCommandRunning("sleep 300") {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the child processes survived the stop of their parent")
}

// TestLauncher_HealthCheck_KillsHangingProbe verifies that a health check
// probe that hangs is killed when the health check times out.
func TestLauncher_HealthCheck_KillsHangingProbe(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	yamlContent := `
commands:
  - name: "db"
    cmd: "sh"
    args: ["-c", "exit 0"]
    detach: true
    health_check:
      command: ["sleep", "301"]
      interval: 0.05
      timeout: 0.5
`
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	launch := New(logger.New(), cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := launch.LaunchAll(ctx); err == nil {
		t.Fatal("expected health check timeout error")
	}

	// Force kill any hanging sleep processes that might not have been stopped
	defer func() {
		// Kill any sleep processes that might still be running
		if processCommandRunning("sleep 301") {
			runShellCommand("pkill -f 'sleep 301' || true")
		}
	}()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !processCommandRunning("sleep 301") {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the hanging health check probe was not killed")
}

// waitForCommandRunning waits until a process whose command line contains
// command is present in /proc.
func waitForCommandRunning(t *testing.T, command string, timeout time.Duration) bool {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if processCommandRunning(command) {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}

	return false
}

// runShellCommand executes a shell command and returns any error.
func runShellCommand(cmd string) error {
	execCmd := exec.CommandContext(context.Background(), "bash", "-c", cmd)

	return execCmd.Run()
}
