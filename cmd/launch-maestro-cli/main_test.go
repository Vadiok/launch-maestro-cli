package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/launcher"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

// TestRun_RefusesSecondLaunch verifies that a configuration whose processes
// are still running is not launched a second time, because that would
// overwrite the PID store and orphan the running processes.
func TestRun_RefusesSecondLaunch(t *testing.T) {
	configPath := writeSleeperConfig(t)
	defer stopTrackedProcesses(t, configPath)

	if err := run(configPath, false); err != nil {
		t.Fatalf("first run: %v", err)
	}
	firstPID := trackedPID(t, configPath)

	err := run(configPath, false)
	if err == nil {
		t.Fatal("expected the second run to be refused")
	}
	if !errors.Is(err, errConfigAlreadyRunning) {
		t.Errorf("expected errConfigAlreadyRunning, got %v", err)
	}
	if !strings.Contains(err.Error(), "sleeper") {
		t.Errorf("expected the error to name the running command, got %v", err)
	}
	if !launcher.IsProcessRunning(firstPID) {
		t.Error("the refused run terminated the running process")
	}

	// With restart the running processes are stopped and the configuration
	// is launched again.
	if err := run(configPath, true); err != nil {
		t.Fatalf("run with restart: %v", err)
	}
	secondPID := trackedPID(t, configPath)
	if secondPID == firstPID {
		t.Errorf("expected a new process, got pid %d", secondPID)
	}
	if launcher.IsProcessRunning(firstPID) {
		t.Error("the process of the first run survived the restart")
	}
	if !launcher.IsProcessRunning(secondPID) {
		t.Error("the process of the restarted run is not running")
	}
}

func TestBuildCommand_DelayAndTimeout(t *testing.T) {
	tests := []struct {
		name        string
		delay       string
		timeout     string
		wantDelay   time.Duration
		wantTimeout time.Duration
		wantErr     bool
	}{
		{"empty", "", "", 0, 0, false},
		{"fraction", "0.5", "1.25", 500 * time.Millisecond, 1250 * time.Millisecond, false},
		{"sub-millisecond", "0.0005", "", 500 * time.Microsecond, 0, false},
		{"invalid delay", "abc", "", 0, 0, true},
		{"negative delay", "-5", "", 0, 0, true},
		{"not a number delay", "NaN", "", 0, 0, true},
		{"infinite delay", "Inf", "", 0, 0, true},
		{"invalid timeout", "", "abc", 0, 0, true},
		{"negative timeout", "", "-1", 0, 0, true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			cmd, err := buildCommand("test", "echo", "", testCase.delay, testCase.timeout, true, false, "", "", "")
			if testCase.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}

				return
			}
			if err != nil {
				t.Fatalf("buildCommand: %v", err)
			}
			if cmd.Delay.Duration != testCase.wantDelay {
				t.Errorf("delay: got %v, want %v", cmd.Delay.Duration, testCase.wantDelay)
			}
			if cmd.Timeout.Duration != testCase.wantTimeout {
				t.Errorf("timeout: got %v, want %v", cmd.Timeout.Duration, testCase.wantTimeout)
			}
		})
	}
}

// writeSleeperConfig writes a configuration with a detached command that
// keeps running and returns its path.
func writeSleeperConfig(t *testing.T) string {
	t.Helper()

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    detach: true
`
	if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return configPath
}

// trackedPID returns the PID of the process tracked for the given config.
func trackedPID(t *testing.T, configPath string) int {
	t.Helper()

	store := launcher.NewPIDStore(configPath+".pids.json", logger.New())
	if err := store.Load(); err != nil {
		t.Fatalf("load pid store: %v", err)
	}
	pid, ok := store.Get("sleeper")
	if !ok {
		t.Fatal("no tracked process")
	}

	return pid
}

// stopTrackedProcesses stops the processes tracked for the given config.
func stopTrackedProcesses(t *testing.T, configPath string) {
	t.Helper()

	store := launcher.NewPIDStore(configPath+".pids.json", logger.New())
	if err := store.Load(); err != nil {
		t.Fatalf("load pid store: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if err := store.StopAll(ctx); err != nil {
		t.Errorf("stop tracked processes: %v", err)
	}
}
