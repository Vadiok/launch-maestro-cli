package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/launcher"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
	"github.com/vadiok/launch-maestro-cli/internal/testutil"
)

// acceptedDurationRangeText is the range of durations the tool honors, as the
// rejection message states it.
const acceptedDurationRangeText = "accepted range: 0.000000001s to 9223372036.854775s"

// requireActiveCommandsRefusal verifies that err is the typed refusal for
// active commands: a *RunningCommandsError that wraps
// launcher.ErrCommandsAlreadyRunning, names the given command and contains
// each of the given hints.
func requireActiveCommandsRefusal(t *testing.T, err error, name string, hints ...string) {
	t.Helper()

	var target *launcher.RunningCommandsError
	if !errors.As(err, &target) {
		t.Fatalf("expected *launcher.RunningCommandsError, got %T", err)
	}
	if !errors.Is(err, launcher.ErrCommandsAlreadyRunning) {
		t.Errorf("expected launcher.ErrCommandsAlreadyRunning, got %v", err)
	}
	if !strings.Contains(err.Error(), name) {
		t.Errorf("expected the error to name %q, got %v", name, err.Error())
	}
	for _, hint := range hints {
		if !strings.Contains(err.Error(), hint) {
			t.Errorf("expected the error to contain %q, got %v", hint, err.Error())
		}
	}
}

// TestRun_RefusesSecondLaunch verifies that a configuration whose processes
// are still running is not launched a second time, because that would
// overwrite the PID store and orphan the running processes.
func TestRun_RefusesSecondLaunch(t *testing.T) {
	configPath := writeSleeperConfig(t)
	defer stopTrackedProcesses(t, configPath)

	if err := run(context.Background(), configPath, false); err != nil {
		t.Fatalf("first run: %v", err)
	}
	firstPID := trackedPID(t, configPath)

	err := run(context.Background(), configPath, false)
	if err == nil {
		t.Fatal("expected the second run to be refused")
	}
	requireActiveCommandsRefusal(t, err, "sleeper", "stop-all", "stop sleeper")
	if !launcher.IsProcessRunning(firstPID) {
		t.Error("the refused run terminated the running process")
	}

	// With restart the running processes are stopped and the configuration
	// is launched again.
	if err := run(context.Background(), configPath, true); err != nil {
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

// TestRunCommand_RejectsRestartWithSubcommand verifies that -restart used
// together with an explicit subcommand is rejected with a clear usage error
// (BUG-11, FR-8).
func TestRunCommand_RejectsRestartWithSubcommand(t *testing.T) {
	err := runCommand(context.Background(), []string{"list"}, "", true)
	if err == nil {
		t.Fatal("expected an error for -restart with a subcommand")
	}
	if !errors.Is(err, errRestartWithSubcommand) {
		t.Errorf("expected errRestartWithSubcommand, got %v", err)
	}
	if !strings.Contains(err.Error(), "-restart can only be used with the main command") {
		t.Errorf("expected the error to name the -restart restriction, got %q", err.Error())
	}
	if !isUsageError(err) {
		t.Errorf("the -restart with subcommand error should be a usage error, got %v", err)
	}
}

// TestRunCommand_UnknownSubcommandIsUsage verifies that an unknown
// subcommand is classified as a usage error (exit code 2).
func TestRunCommand_UnknownSubcommandIsUsage(t *testing.T) {
	err := runCommand(context.Background(), []string{"bogus"}, "", false)
	if err == nil {
		t.Fatal("expected an error for an unknown subcommand")
	}
	if !isUsageError(err) {
		t.Errorf("expected a usage error, got %v", err)
	}
	if !errors.Is(err, errUnknownCommand) {
		t.Errorf("expected errUnknownCommand, got %v", err)
	}
}

// TestIsUsageError_RawFlagParseErrorIsNotUsage verifies that a raw flag
// parse error is not itself a usage error: parse errors are wrapped with
// newUsageError at their call sites (BUG-19).
func TestIsUsageError_RawFlagParseErrorIsNotUsage(t *testing.T) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.String("name", "", "a name")

	err := fs.Parse([]string{"-unknown-flag"})
	if err == nil {
		t.Fatal("expected flag.Parse to return an error for an unknown flag")
	}

	if isUsageError(err) {
		t.Errorf("a raw flag parse error should not be classified as a usage error, got %v", err)
	}
}

// TestIsUsageError_FlagParseWrappedIsUsage verifies that wrapping a flag
// parse error with newUsageError classifies it as a usage error.
func TestIsUsageError_FlagParseWrappedIsUsage(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"unknown flag", []string{"-unknown-flag"}},
		{"missing argument", []string{"-name"}},
		{"invalid boolean value", []string{"-detach=maybe"}},
		{"bad flag syntax", []string{"---bad"}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			fs := flag.NewFlagSet("test", flag.ContinueOnError)
			fs.String("name", "", "a name")
			fs.Bool("detach", true, "a bool")

			err := fs.Parse(testCase.args)
			if err == nil {
				t.Fatal("expected flag.Parse to return an error")
			}

			if !isUsageError(newUsageError(err)) {
				t.Errorf("flag parse error should be a usage error after wrapping, got %v", err)
			}
		})
	}
}

// errFlagPrefixNonUsage is an operational error whose message starts with
// "flag" but is not produced by the flag package.
var errFlagPrefixNonUsage = errors.New("flagrant violation")

// errInvalidValuePrefixNonUsage is an operational error whose message
// starts with "invalid value " but is not a flag parse error.
var errInvalidValuePrefixNonUsage = errors.New("invalid value must be a number")

// TestIsUsageError_NonUsageError verifies that an operational error is not
// classified as a usage error (exit code 1).
func TestIsUsageError_NonUsageError(t *testing.T) {
	if isUsageError(launcher.ErrPIDStoreLoad) {
		t.Error("operational error should not be a usage error")
	}
	if isUsageError(errFlagPrefixNonUsage) {
		t.Error("an error starting with flag but unrelated to flag parsing should not be a usage error")
	}
	if isUsageError(errInvalidValuePrefixNonUsage) {
		t.Error("an operational error starting with \"invalid value \" should not be a usage error")
	}
	if isUsageError(nil) {
		t.Error("nil should not be a usage error")
	}
}

// TestIsUsageError_WrappedSentinels verifies that wrapping the usage
// sentinel errors with newUsageError classifies them as usage errors while
// preserving the sentinels.
func TestIsUsageError_WrappedSentinels(t *testing.T) {
	tests := []struct {
		err  error
		want error
	}{
		{newUsageError(errRestartWithSubcommand), errRestartWithSubcommand},
		{newUsageError(errUnknownCommand), errUnknownCommand},
		{newUsageError(errNameFlagRequired), errNameFlagRequired},
		{newUsageError(errCmdFlagRequired), errCmdFlagRequired},
		{newUsageError(errInvalidEnvVar), errInvalidEnvVar},
	}

	for _, testCase := range tests {
		if !isUsageError(testCase.err) {
			t.Errorf("wrapped sentinel %v should be a usage error", testCase.err)
		}
		if !errors.Is(testCase.err, testCase.want) {
			t.Errorf("wrapped sentinel should preserve %v, got %v", testCase.want, testCase.err)
		}
	}
}

// TestAddCmd_MissingNameIsUsage verifies that a missing required flag is
// classified as a usage error (exit code 2).
func TestAddCmd_MissingNameIsUsage(t *testing.T) {
	configPath := writeEmptyConfig(t)

	err := addCmd(context.Background(), []string{"-config", configPath}, "")
	if err == nil {
		t.Fatal("expected an error for a missing required flag")
	}
	if !isUsageError(err) {
		t.Errorf("expected a usage error, got %v", err)
	}
	if !errors.Is(err, errNameFlagRequired) {
		t.Errorf("expected errNameFlagRequired, got %v", err)
	}
}

// TestAddCmd_MissingCmdIsUsage verifies that a missing required cmd flag is
// classified as a usage error (exit code 2).
func TestAddCmd_MissingCmdIsUsage(t *testing.T) {
	configPath := writeEmptyConfig(t)

	err := addCmd(context.Background(), []string{"-config", configPath, "-name", "x"}, "")
	if err == nil {
		t.Fatal("expected an error for a missing required cmd flag")
	}
	if !isUsageError(err) {
		t.Errorf("expected a usage error, got %v", err)
	}
	if !errors.Is(err, errCmdFlagRequired) {
		t.Errorf("expected errCmdFlagRequired, got %v", err)
	}
}

// TestAddCmd_MalformedEnvKeyIsUsage verifies that a malformed env key is
// classified as a usage error (exit code 2) and wraps errInvalidEnvVar.
func TestAddCmd_MalformedEnvKeyIsUsage(t *testing.T) {
	configPath := writeEmptyConfig(t)

	err := addCmd(context.Background(), []string{"-config", configPath, "-name", "x", "-cmd", "echo", "--env", "A B=1"}, "")
	if err == nil {
		t.Fatal("expected an error for a malformed env key")
	}
	if !isUsageError(err) {
		t.Errorf("expected a usage error, got %v", err)
	}
	if !errors.Is(err, errInvalidEnvVar) {
		t.Errorf("expected errInvalidEnvVar, got %v", err)
	}
}

// TestAddCmd_FlagParseErrorIsUsage verifies that a flag parse error of the
// add subcommand is classified as a usage error (exit code 2).
func TestAddCmd_FlagParseErrorIsUsage(t *testing.T) {
	err := addCmd(context.Background(), []string{"-unknown-flag"}, "")
	if err == nil {
		t.Fatal("expected an error for an unknown flag")
	}
	if !isUsageError(err) {
		t.Errorf("expected a usage error, got %v", err)
	}
	var usage *usageError
	if !errors.As(err, &usage) {
		t.Errorf("expected *usageError, got %T", err)
	}
}

// TestRemoveCmd_MissingNameIsUsage verifies that a missing required name
// flag on remove is classified as a usage error (exit code 2).
func TestRemoveCmd_MissingNameIsUsage(t *testing.T) {
	err := removeCmd(context.Background(), []string{"-config", writeEmptyConfig(t)}, "")
	if err == nil {
		t.Fatal("expected an error for a missing required name flag")
	}
	if !isUsageError(err) {
		t.Errorf("expected a usage error, got %v", err)
	}
	if !errors.Is(err, errNameFlagRequired) {
		t.Errorf("expected errNameFlagRequired, got %v", err)
	}
}

// TestStopCmd_MissingNameIsUsage verifies that a missing required name
// flag on stop is classified as a usage error (exit code 2).
func TestStopCmd_MissingNameIsUsage(t *testing.T) {
	err := stopCmd(context.Background(), []string{"-config", writeEmptyConfig(t)}, "")
	if err == nil {
		t.Fatal("expected an error for a missing required name flag")
	}
	if !isUsageError(err) {
		t.Errorf("expected a usage error, got %v", err)
	}
	if !errors.Is(err, errNameFlagRequired) {
		t.Errorf("expected errNameFlagRequired, got %v", err)
	}
}

// TestRun_RefusesOutOfRangeDuration verifies that a configuration with a
// duration outside the representable range is refused before any command is
// started: no process runs and no tracking file is created.
func TestRun_RefusesOutOfRangeDuration(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	markerPath := filepath.Join(dir, "started")
	content := `
commands:
  - name: "sleeper"
    cmd: "touch"
    args: ["` + markerPath + `"]
    detach: true
    delay: 1e10
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	err := run(context.Background(), configPath, false)
	if err == nil {
		t.Fatal("expected the run to be refused")
	}
	if !errors.Is(err, config.ErrSecondsOutOfRange) {
		t.Errorf("expected ErrSecondsOutOfRange, got %v", err)
	}
	for _, want := range []string{"delay", "1e10", "sleeper"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("expected the error to contain %q, got %v", want, err)
		}
	}

	pidFile := configPath + ".pids.json"
	if _, err := os.Stat(pidFile); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected the tracking file to stay absent, got %v", err)
	}

	// The command is never started, so the file it would create must
	// stay absent. The marker is watched over a short window instead of
	// sleeping a fixed interval, so an unexpected start fails the test
	// immediately.
	watchDeadline := time.Now().Add(200 * time.Millisecond)
	for time.Now().Before(watchDeadline) {
		if _, statErr := os.Stat(markerPath); statErr == nil {
			t.Fatalf("expected the command to stay unstarted, but %s was created", markerPath)
		}

		time.Sleep(10 * time.Millisecond)
	}
	if _, err := os.Stat(markerPath); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected the command to stay unstarted, got %v", err)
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
			cmd, err := buildCommand("test", "echo", "", testCase.delay, testCase.timeout, true, false, "", "", "", "")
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

// TestAddCmd_RejectsOutOfRangeDuration verifies that a command-line duration
// outside the representable range is refused and that the configuration file
// on disk is left exactly as it was.
func TestAddCmd_RejectsOutOfRangeDuration(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"delay", []string{"--delay", "1e10"}},
		{"timeout", []string{"--timeout", "1e10"}},
		{"delay below one nanosecond", []string{"--delay", "0.0000000005"}},
		{"delay underflowed to zero", []string{"--delay", "1e-400"}},
		{"timeout underflowed to zero", []string{"--timeout", "1e-400"}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			configPath := writeSleeperConfig(t)
			before, err := os.ReadFile(configPath)
			if err != nil {
				t.Fatalf("read config: %v", err)
			}

			args := append([]string{"-config", configPath, "-name", "other", "-cmd", "echo"}, testCase.args...)
			err = addCmd(context.Background(), args, "")
			if err == nil {
				t.Fatal("expected an error for an out-of-range duration")
			}
			if !strings.Contains(err.Error(), "out of range") {
				t.Errorf("expected the error to report the range, got %v", err)
			}
			if !strings.Contains(err.Error(), acceptedDurationRangeText) {
				t.Errorf("expected the error to state the accepted range, got %v", err)
			}

			after, err := os.ReadFile(configPath)
			if err != nil {
				t.Fatalf("read config: %v", err)
			}
			if !bytes.Equal(before, after) {
				t.Errorf("expected the configuration file to stay unchanged, got %q", after)
			}
		})
	}
}

// TestAddCmd_RefusesOutOfRangeConfig verifies that the add command refuses a
// configuration file that already holds a duration outside the representable
// range and leaves the file unchanged.
func TestAddCmd_RefusesOutOfRangeConfig(t *testing.T) {
	configPath := writeOutOfRangeConfig(t)

	assertOutOfRangeConfigRefused(t, configPath, func() error {
		return addCmd(context.Background(), []string{"-config", configPath, "-name", "other", "-cmd", "echo"}, "")
	})
}

// TestAddCmd_WritesShellPath verifies that the shell path given on the command
// line is written to the configuration file.
func TestAddCmd_WritesShellPath(t *testing.T) {
	configPath := writeEmptyConfig(t)

	_, _ = captureOutput(t, func() {
		if err := addCmd(context.Background(), []string{"-config", configPath, "-name", "shelled", "-cmd", "echo", "--shell", "--shell_path", "/bin/bash"}, ""); err != nil {
			t.Errorf("add: %v", err)
		}
	})

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(cfg.Commands) != 1 {
		t.Fatalf("expected one command, got %d", len(cfg.Commands))
	}
	command := cfg.Commands[0]
	if !command.Shell {
		t.Error("expected the command to run through the shell")
	}
	if command.ShellPath != "/bin/bash" {
		t.Errorf("shell_path: got %q, want %q", command.ShellPath, "/bin/bash")
	}
}

// TestAddCmd_WarnsShellPathWithoutShell verifies that adding a shell path
// without the shell reports the setting that has no effect.
func TestAddCmd_WarnsShellPathWithoutShell(t *testing.T) {
	configPath := writeEmptyConfig(t)

	stdout, _ := captureOutput(t, func() {
		if err := addCmd(context.Background(), []string{"-config", configPath, "-name", "shelled", "-cmd", "echo", "--shell_path", "/bin/bash"}, ""); err != nil {
			t.Errorf("add: %v", err)
		}
	})

	if !strings.Contains(stdout, `command "shelled": shell_path has no effect unless shell is true`) {
		t.Errorf("expected the warning about the shell path that has no effect, got %q", stdout)
	}
	if !strings.Contains(stdout, `command "shelled" added to`) {
		t.Errorf("expected the success line, got %q", stdout)
	}
}

// TestRemoveCmd_RefusesOutOfRangeConfig verifies that the remove command
// refuses a configuration file that already holds a duration outside the
// representable range and leaves the file unchanged.
func TestRemoveCmd_RefusesOutOfRangeConfig(t *testing.T) {
	configPath := writeOutOfRangeConfig(t)

	assertOutOfRangeConfigRefused(t, configPath, func() error {
		return removeCmd(context.Background(), []string{"-config", configPath, "-name", "sleeper"}, "")
	})
}

// assertOutOfRangeConfigRefused checks that the given editing command refuses
// a configuration file that holds a duration outside the representable range,
// names the refused setting and value, and leaves the file byte-for-byte
// unchanged.
func assertOutOfRangeConfigRefused(t *testing.T, configPath string, edit func() error) {
	t.Helper()

	before, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}

	err = edit()
	if err == nil {
		t.Fatal("expected the configuration to be refused")
	}
	if !errors.Is(err, config.ErrSecondsOutOfRange) {
		t.Errorf("expected ErrSecondsOutOfRange, got %v", err)
	}
	for _, want := range []string{"delay", "1e10", "sleeper"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("expected the error to contain %q, got %v", want, err)
		}
	}

	after, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Errorf("expected the configuration file to stay unchanged, got %q", after)
	}
}

// TestStopAllCmd_StopsWithRefusedConfig verifies that a configuration with a
// duration outside the representable range does not prevent the operator from
// stopping the tracked processes, and that the refused value is reported as a
// warning.
func TestStopAllCmd_StopsWithRefusedConfig(t *testing.T) {
	configPath := writeSleeperConfig(t)
	defer stopTrackedProcesses(t, configPath)

	if err := run(context.Background(), configPath, false); err != nil {
		t.Fatalf("run: %v", err)
	}
	pid := trackedPID(t, configPath)

	content := `
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    detach: true
    delay: 1e10
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	var stopErr error
	_, stderr := captureOutput(t, func() {
		stopErr = stopAllCmd(context.Background(), []string{"-config", configPath}, "")
	})
	if stopErr != nil {
		t.Fatalf("stop-all: %v", stopErr)
	}
	if !strings.Contains(stderr, "1e10") {
		t.Errorf("expected the warning to name the refused value, got %q", stderr)
	}
	if launcher.IsProcessRunning(pid) {
		t.Error("the tracked process was not stopped")
	}
}

// TestRun_InterruptedReportsCommandsNotStarted verifies that an interrupted
// run ends with an error that names the commands it did not start, so that the
// tool exits with a non-zero status and prints no success line.
func TestRun_InterruptedReportsCommandsNotStarted(t *testing.T) {
	configPath := writeSleeperConfig(t)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, stderr := captureOutput(t, func() {
		err := run(ctx, configPath, false)
		if err == nil {
			t.Fatal("expected an error for the interrupted run")
		}
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected the error to wrap context.Canceled, got %v", err)
		}
		for _, want := range []string{"error running commands", "run interrupted", "sleeper"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("expected the error to contain %q, got %v", want, err)
			}
		}
	})

	if strings.Contains(stderr, "all commands started") {
		t.Errorf("expected no success line after an interruption, got %q", stderr)
	}
	if _, err := os.Stat(configPath + ".pids.json"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected no command to be tracked, got %v", err)
	}
}

// TestStopCmd_UntrackedCommand verifies that stopping a command that is not
// tracked is reported as a warning and ends successfully.
func TestStopCmd_UntrackedCommand(t *testing.T) {
	configPath := writeSleeperConfig(t)
	pidFile := configPath + ".pids.json"

	stdout, stderr := captureOutput(t, func() {
		if err := stopCmd(context.Background(), []string{"-config", configPath, "-name", "sleeper"}, ""); err != nil {
			t.Errorf("stop: %v", err)
		}
	})

	if strings.Contains(stdout, "stopped") {
		t.Errorf("expected no success line on standard output, got %q", stdout)
	}
	if !strings.Contains(stderr, "not tracked") {
		t.Errorf("expected a warning about the untracked command, got %q", stderr)
	}
	if _, err := os.Stat(pidFile); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected the tracking file to stay absent, got %v", err)
	}
}

// TestStopCmd_AlreadyGoneNoSuccessLine verifies that stopping a tracked
// process that has already exited does not report it as stopped (T090).
func TestStopCmd_AlreadyGoneNoSuccessLine(t *testing.T) {
	configPath := writeSleeperConfig(t)
	pidFile := configPath + ".pids.json"
	content := `{"gone":{"pid":` + strconv.Itoa(deadPID(t)) + `}}`
	if err := os.WriteFile(pidFile, []byte(content), 0o644); err != nil {
		t.Fatalf("write pid store: %v", err)
	}

	stdout, stderr := captureOutput(t, func() {
		if err := stopCmd(context.Background(), []string{"-config", configPath, "-name", "gone"}, ""); err != nil {
			t.Errorf("stop: %v", err)
		}
	})

	if strings.Contains(stdout, "stopped") {
		t.Errorf("expected no success line for an already-gone process, got %q", stdout)
	}
	if !strings.Contains(stderr, "already stopped") {
		t.Errorf("expected the store to log that the process was already stopped, got %q", stderr)
	}
}

// TestStopAllCmd_NothingTracked verifies that stopping everything with
// nothing tracked reports it instead of claiming that all commands stopped.
func TestStopAllCmd_NothingTracked(t *testing.T) {
	configPath := writeSleeperConfig(t)

	stdout, stderr := captureOutput(t, func() {
		if err := stopAllCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("stop-all: %v", err)
		}
	})

	if strings.Contains(stdout, "all commands stopped") {
		t.Errorf("expected no success line on standard output, got %q", stdout)
	}
	if !strings.Contains(stderr, "nothing to stop") {
		t.Errorf("expected a report that there is nothing to stop, got %q", stderr)
	}
}

// TestStopCmd_BrokenPIDStore verifies that a broken tracking file is still
// refused with an explicit error.
func TestStopCmd_BrokenPIDStore(t *testing.T) {
	configPath := writeSleeperConfig(t)
	pidFile := configPath + ".pids.json"
	if err := os.WriteFile(pidFile, []byte("not json"), 0o644); err != nil {
		t.Fatalf("write pid store: %v", err)
	}

	var stopErr error
	_, _ = captureOutput(t, func() {
		stopErr = stopCmd(context.Background(), []string{"-config", configPath, "-name", "sleeper"}, "")
	})

	if stopErr == nil {
		t.Fatal("expected an error for a broken tracking file")
	}
	if !strings.Contains(stopErr.Error(), pidFile) {
		t.Errorf("expected the error to name the file %q, got %v", pidFile, stopErr)
	}
}

// TestInitCmd_CreatesConfig verifies that the init command creates a
// configuration file and refuses to overwrite an existing one.
func TestInitCmd_CreatesConfig(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")

	stdout, _ := captureOutput(t, func() {
		if err := initCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("init: %v", err)
		}
	})
	if !strings.Contains(stdout, "created config file") {
		t.Errorf("expected the created file to be reported, got %q", stdout)
	}
	if _, err := os.Stat(configPath); err != nil {
		t.Fatalf("expected the config file to exist: %v", err)
	}

	// An existing file is not overwritten without --force.
	if err := initCmd(context.Background(), []string{"-config", configPath}, ""); !errors.Is(err, errConfigFileExists) {
		t.Errorf("expected errConfigFileExists, got %v", err)
	}

	// With --force the file is overwritten.
	if err := initCmd(context.Background(), []string{"-config", configPath, "-force"}, ""); err != nil {
		t.Errorf("init with force: %v", err)
	}
}

// TestRemoveCmd_RemovesCommand verifies that the remove command takes a
// command out of the configuration file.
func TestRemoveCmd_RemovesCommand(t *testing.T) {
	configPath := writeSleeperConfig(t)

	// A missing name is refused.
	if err := removeCmd(context.Background(), []string{"-config", configPath}, ""); !errors.Is(err, errNameFlagRequired) {
		t.Errorf("expected errNameFlagRequired, got %v", err)
	}

	stdout, _ := captureOutput(t, func() {
		if err := removeCmd(context.Background(), []string{"-config", configPath, "-name", "sleeper"}, ""); err != nil {
			t.Errorf("remove: %v", err)
		}
	})
	if !strings.Contains(stdout, "removed from") {
		t.Errorf("expected the removal to be reported, got %q", stdout)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if len(cfg.Commands) != 0 {
		t.Errorf("expected the command to be removed, got %d commands", len(cfg.Commands))
	}

	// A command that is not in the configuration is refused.
	if err := removeCmd(context.Background(), []string{"-config", configPath, "-name", "sleeper"}, ""); err == nil {
		t.Error("expected an error for a command that is not in the configuration")
	}
}

// TestListCmd_ListsCommands verifies that the list command reports the
// commands of the configuration.
func TestListCmd_ListsCommands(t *testing.T) {
	emptyPath := filepath.Join(t.TempDir(), "empty.yaml")
	if err := os.WriteFile(emptyPath, []byte("commands: []\n"), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	stdout, _ := captureOutput(t, func() {
		if err := listCmd(context.Background(), []string{"-config", emptyPath}, ""); err != nil {
			t.Errorf("list: %v", err)
		}
	})
	if !strings.Contains(stdout, "no commands") {
		t.Errorf("expected the empty configuration to be reported, got %q", stdout)
	}

	configPath := writeSleeperConfig(t)
	stdout, _ = captureOutput(t, func() {
		if err := listCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("list: %v", err)
		}
	})
	for _, want := range []string{"NAME", "sleeper", "sleep", "100", "true"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("expected the table to contain %q, got %q", want, stdout)
		}
	}

	// A configuration that cannot be read is refused.
	missingPath := filepath.Join(t.TempDir(), "missing.yaml")
	if err := listCmd(context.Background(), []string{"-config", missingPath}, ""); err == nil {
		t.Error("expected an error for a configuration that cannot be read")
	}
}

// TestListCmd_ShowsFileAsWritten verifies that list loads the
// configuration with LoadRaw: ${VAR} placeholders are shown as written and
// resolved secret values are never printed (BUG-18, T039).
func TestListCmd_ShowsFileAsWritten(t *testing.T) {
	t.Setenv("LM_TEST_SECRET", "s3cr3t")

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "show"
    cmd: "echo ${LM_TEST_SECRET}"
    args: ["${LM_TEST_SECRET}"]
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	stdout, _ := captureOutput(t, func() {
		if err := listCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("list: %v", err)
		}
	})

	for _, want := range []string{"NAME", "CMD", "ARGS", "DELAY", "TIMEOUT", "DEPENDS_ON", "DETACH", "SHELL", "HEALTH_CHECK"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("expected the table header to contain %q, got %q", want, stdout)
		}
	}
	for _, want := range []string{"echo ${LM_TEST_SECRET}", "${LM_TEST_SECRET}"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("expected the table to contain %q, got %q", want, stdout)
		}
	}
	if strings.Contains(stdout, "s3cr3t") {
		t.Errorf("expected the resolved secret not to be printed, got %q", stdout)
	}
	if !strings.Contains(stdout, "true") {
		t.Errorf("expected the DETACH default to render true, got %q", stdout)
	}
}

// TestValidateCmd_ExpandsEnv verifies that validate still uses Load, so
// an unset variable reference is expanded to a warning (BUG-18, T039).
func TestValidateCmd_ExpandsEnv(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "show"
    cmd: "echo ${LM_TEST_UNSET_VAR}"
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	stdout, _ := captureOutput(t, func() {
		if err := validateCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("validate: %v", err)
		}
	})

	if !strings.Contains(stdout, "configuration is valid") {
		t.Errorf("expected the valid configuration to be reported, got %q", stdout)
	}
	if !strings.Contains(stdout, "LM_TEST_UNSET_VAR") {
		t.Errorf("expected the expansion warning to name the variable, got %q", stdout)
	}
}

// TestStatusCmd_ReportsTrackedProcesses verifies that the status command
// reports the tracked processes.
func TestStatusCmd_ReportsTrackedProcesses(t *testing.T) {
	configPath := writeSleeperConfig(t)

	stdout, _ := captureOutput(t, func() {
		if err := statusCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("status: %v", err)
		}
	})
	if !strings.Contains(stdout, "no running processes") {
		t.Errorf("expected the empty store to be reported, got %q", stdout)
	}

	if err := run(context.Background(), configPath, false); err != nil {
		t.Fatalf("run: %v", err)
	}
	defer stopTrackedProcesses(t, configPath)

	stdout, _ = captureOutput(t, func() {
		if err := statusCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("status: %v", err)
		}
	})
	if !strings.Contains(stdout, "sleeper") || !strings.Contains(stdout, "running") {
		t.Errorf("expected the tracked process to be reported, got %q", stdout)
	}
}

// TestStatusCmd_PrunesStoppedProcesses verifies that the status command
// drops the entries of the processes that are gone or whose identifier
// was reused, and does not report them.
func TestStatusCmd_PrunesStoppedProcesses(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	configPath := writeSleeperConfig(t)
	pidFile := configPath + ".pids.json"
	livePID := startStatusLiveProcess(t)
	content := fmt.Sprintf(`{"gone":{"pid":%d},"reused":{"pid":%d,"startTime":1}}`, deadPID(t), livePID)
	if err := os.WriteFile(pidFile, []byte(content), 0o644); err != nil {
		t.Fatalf("write pid store: %v", err)
	}

	stdout, _ := captureOutput(t, func() {
		if err := statusCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("status: %v", err)
		}
	})
	if strings.Contains(stdout, "gone") || strings.Contains(stdout, "reused") {
		t.Errorf("gone and reused entries must not be reported, got %q", stdout)
	}
	if !strings.Contains(stdout, "no running processes") {
		t.Errorf("expected the empty status report, got %q", stdout)
	}

	store := launcher.NewPIDStore(pidFile, logger.New())
	if err := store.Load(); err != nil {
		t.Fatalf("load pid store: %v", err)
	}
	if _, ok := store.Get("gone"); ok {
		t.Error("expected the entry of the gone process to be pruned")
	}
	if _, ok := store.Get("reused"); ok {
		t.Error("expected the entry of the reused process to be pruned")
	}
}

// TestValidateCmd_ReportsValidConfig verifies that the validate command
// reports a valid configuration together with its warnings.
func TestValidateCmd_ReportsValidConfig(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    detach: true
    env:
      TOKEN: "${MISSING_TOKEN}"
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	stdout, _ := captureOutput(t, func() {
		if err := validateCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("validate: %v", err)
		}
	})
	if !strings.Contains(stdout, "configuration is valid") {
		t.Errorf("expected the valid configuration to be reported, got %q", stdout)
	}
	if !strings.Contains(stdout, "MISSING_TOKEN") {
		t.Errorf("expected the warning to be reported, got %q", stdout)
	}

	// A configuration that is not valid is refused.
	invalidPath := filepath.Join(t.TempDir(), "invalid.yaml")
	if err := os.WriteFile(invalidPath, []byte("commands:\n  - name: \"\"\n    cmd: \"echo\"\n"), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	if err := validateCmd(context.Background(), []string{"-config", invalidPath}, ""); err == nil {
		t.Error("expected an error for an invalid configuration")
	}
}

// TestVersionCmd_PrintsVersion verifies that the version command reports the
// version of the build.
func TestVersionCmd_PrintsVersion(t *testing.T) {
	stdout, _ := captureOutput(t, func() {
		if err := versionCmd(); err != nil {
			t.Errorf("version: %v", err)
		}
	})
	if !strings.Contains(stdout, "launch-maestro-cli") {
		t.Errorf("expected the version to be reported, got %q", stdout)
	}
}

// TestParseStringList verifies how the comma-separated lists of the command
// line are split: items are trimmed and empty items are dropped.
func TestParseStringList(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{"empty", "", nil},
		{"single", "one", []string{"one"}},
		{"single with spaces", " one ", []string{"one"}},
		{"several", "one,two", []string{"one", "two"}},
		{"spaces", " one , two ", []string{"one", "two"}},
		{"empty entries", "one,,two,", []string{"one", "two"}},
		{"only commas", ",", nil},
		{"whitespace only", "   ", nil},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got := parseStringList(testCase.input)
			if len(got) != len(testCase.want) {
				t.Fatalf("parseStringList(%q): got %v, want %v", testCase.input, got, testCase.want)
			}
			for i, want := range testCase.want {
				if got[i] != want {
					t.Errorf("parseStringList(%q)[%d]: got %q, want %q", testCase.input, i, got[i], want)
				}
			}
		})
	}
}

// TestParseEnv verifies how the environment variables of the command line
// are parsed: items are trimmed, values are trimmed, malformed items are
// rejected with a usage error wrapping errInvalidEnvVar.
func TestParseEnv(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    map[string]string
		wantErr bool
	}{
		{"empty", "", map[string]string{}, false},
		{"single", "A=1", map[string]string{"A": "1"}, false},
		{"several", "A=1,B=2", map[string]string{"A": "1", "B": "2"}, false},
		{"value with equals", "A=1=2", map[string]string{"A": "1=2"}, false},
		{"spaces around items", " A =1 , B= 2 ", map[string]string{"A": "1", "B": "2"}, false},
		{"value trimming", "A= 1 ", map[string]string{"A": "1"}, false},
		{"trailing comma", "A=1,", map[string]string{"A": "1"}, false},
		{"duplicate keys last wins", "A=1,A=2", map[string]string{"A": "2"}, false},
		{"missing equals", "A", nil, true},
		{"missing equals with spaces", "A B", nil, true},
		{"missing key", "=1", nil, true},
		{"empty key after trim", " =1", nil, true},
		{"whitespace in key", "A B=1", nil, true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := parseEnv(testCase.input)
			if testCase.wantErr {
				if err == nil {
					t.Fatal("expected an error")
				}
				if !isUsageError(err) {
					t.Errorf("parseEnv(%q): expected a usage error, got %v", testCase.input, err)
				}
				if !errors.Is(err, errInvalidEnvVar) {
					t.Errorf("parseEnv(%q): expected errInvalidEnvVar, got %v", testCase.input, err)
				}

				return
			}
			if err != nil {
				t.Fatalf("parseEnv(%q): %v", testCase.input, err)
			}
			if len(got) != len(testCase.want) {
				t.Fatalf("parseEnv(%q): got %v, want %v", testCase.input, got, testCase.want)
			}
			for key, want := range testCase.want {
				if got[key] != want {
					t.Errorf("parseEnv(%q)[%q]: got %q, want %q", testCase.input, key, got[key], want)
				}
			}
		})
	}
}

// TestFormatSecondsAndBool verifies the formatting of the table cells.
func TestFormatSecondsAndBool(t *testing.T) {
	if got := formatSeconds(0); got != "-" {
		t.Errorf("formatSeconds(0): got %q, want %q", got, "-")
	}
	if got := formatSeconds(1500 * time.Millisecond); got != "1.5" {
		t.Errorf("formatSeconds(1.5s): got %q, want %q", got, "1.5")
	}
	if got := formatBool(true); got != "true" {
		t.Errorf("formatBool(true): got %q, want %q", got, "true")
	}
	if got := formatBool(false); got != "false" {
		t.Errorf("formatBool(false): got %q, want %q", got, "false")
	}
}

// TestPrintTable verifies the rendering of a text table.
func TestPrintTable(t *testing.T) {
	var out bytes.Buffer
	printTable(&out, [][]string{{"NAME", "PID"}, {"api", "1"}})

	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected a header, a separator and a row, got %q", out.String())
	}
	if !strings.HasPrefix(lines[0], "NAME") || !strings.Contains(lines[0], "PID") {
		t.Errorf("expected the header row, got %q", lines[0])
	}
	if !strings.HasPrefix(lines[1], "---") {
		t.Errorf("expected the separator row, got %q", lines[1])
	}
	if !strings.HasPrefix(lines[2], "api") {
		t.Errorf("expected the data row, got %q", lines[2])
	}

	// An empty table prints nothing.
	var empty bytes.Buffer
	printTable(&empty, nil)
	if empty.Len() != 0 {
		t.Errorf("expected an empty table to print nothing, got %q", empty.String())
	}
}

// TestColumnWidths verifies the column widths of a text table.
func TestColumnWidths(t *testing.T) {
	widths := columnWidths([][]string{{"NAME", "PID"}, {"sleeper", "1234"}})
	if len(widths) != 2 {
		t.Fatalf("expected two widths, got %v", widths)
	}
	if widths[0] != len("sleeper") {
		t.Errorf("expected the first width to be %d, got %d", len("sleeper"), widths[0])
	}
	if widths[1] != len("1234") {
		t.Errorf("expected the second width to be %d, got %d", len("1234"), widths[1])
	}
}

// deadPID returns the PID of a process that has already exited.
// procStartTimeOfTest reads the start time of the process with pid from
// /proc/<pid>/stat (field 22), for tests that need a launch-time identity
// snapshot outside the launcher package. It returns 0 when the start time
// cannot be read.
func procStartTimeOfTest(pid int) uint64 {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0
	}

	closeParen := strings.LastIndex(string(data), ")")
	if closeParen < 0 {
		return 0
	}

	fields := strings.Fields(string(data[closeParen+1:]))
	if len(fields) < 20 {
		return 0
	}

	startTime, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil {
		return 0
	}

	return startTime
}

func deadPID(t *testing.T) int {
	t.Helper()

	cmd := exec.CommandContext(context.Background(), "sleep", "0.01")
	if err := cmd.Run(); err != nil {
		t.Fatalf("run sleep: %v", err)
	}

	return cmd.Process.Pid
}

// captureOutput runs the given function with the standard output and the
// standard error redirected to pipes and returns what was written to them.
func captureOutput(t *testing.T, runFn func()) (string, string) {
	t.Helper()

	outReader, outWriter, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}
	errReader, errWriter, err := os.Pipe()
	if err != nil {
		t.Fatalf("pipe: %v", err)
	}

	origStdout, origStderr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outWriter, errWriter

	stdoutCh := make(chan string, 1)
	stderrCh := make(chan string, 1)
	go func() {
		data, _ := io.ReadAll(outReader)
		stdoutCh <- string(data)
	}()
	go func() {
		data, _ := io.ReadAll(errReader)
		stderrCh <- string(data)
	}()

	runFn()

	os.Stdout, os.Stderr = origStdout, origStderr
	_ = outWriter.Close()
	_ = errWriter.Close()
	stdout := <-stdoutCh
	stderr := <-stderrCh
	_ = outReader.Close()
	_ = errReader.Close()

	return stdout, stderr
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
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return configPath
}

// writeEmptyConfig writes a configuration without commands and returns its
// path.
func writeEmptyConfig(t *testing.T) string {
	t.Helper()

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(configPath, []byte("commands: []\n"), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	return configPath
}

// writeOutOfRangeConfig writes a configuration with a duration outside the
// representable range and returns its path.
func writeOutOfRangeConfig(t *testing.T) string {
	t.Helper()

	configPath := filepath.Join(t.TempDir(), "config.yaml")
	content := `
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    detach: true
    delay: 1e10
`
	if err := os.WriteFile(configPath, []byte(content), 0o644); err != nil {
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

	if _, err := store.StopAll(ctx, launcher.StopOptions{}); err != nil {
		t.Errorf("stop tracked processes: %v", err)
	}
}

// writeLegacyPIDStore starts a process that the tool did not launch and
// records it the way an older version of the tool did: without a start time,
// so its identity cannot be verified.
func writeLegacyPIDStore(t *testing.T, configPath string) *exec.Cmd {
	t.Helper()

	cmd := exec.CommandContext(context.Background(), "sleep", "100")
	// The process becomes its own process group leader, so that the
	// group signal of a stop with the unverified override reaches it.
	setProcessGroupLeader(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	content := fmt.Sprintf(`{"legacy":%d}`, cmd.Process.Pid)
	if err := os.WriteFile(configPath+".pids.json", []byte(content), 0o644); err != nil {
		t.Fatalf("write pid store: %v", err)
	}

	return cmd
}

// TestStopCmd_LeavesUnverifiedProcessUntouched verifies that the tool never
// reports a process as stopped when it left it untouched because its identity
// cannot be verified, and that the override stops it with the success line.
func TestStopCmd_LeavesUnverifiedProcessUntouched(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	configPath := writeSleeperConfig(t)
	cmd := writeLegacyPIDStore(t, configPath)

	stdout, stderr := captureOutput(t, func() {
		if err := stopCmd(context.Background(), []string{"-config", configPath, "-name", "legacy"}, ""); err != nil {
			t.Errorf("stop: %v", err)
		}
	})

	if strings.Contains(stdout, "stopped") {
		t.Errorf("expected no success line on standard output, got %q", stdout)
	}
	if !strings.Contains(stderr, "cannot verify the process identity") {
		t.Errorf("expected a warning about the unverified identity, got %q", stderr)
	}
	if !launcher.IsProcessRunning(cmd.Process.Pid) {
		t.Fatal("stop signaled a process whose identity cannot be verified")
	}

	stdout, _ = captureOutput(t, func() {
		if err := stopCmd(context.Background(), []string{"-config", configPath, "-name", "legacy", "-force-unverified"}, ""); err != nil {
			t.Errorf("stop with override: %v", err)
		}
	})

	if !strings.Contains(stdout, `command "legacy" stopped`) {
		t.Errorf("expected the success line with the override, got %q", stdout)
	}
	if launcher.IsProcessRunning(cmd.Process.Pid) {
		t.Error("the override did not stop the process")
	}
}

// TestStopAllCmd_ReportsProcessesLeftUntouched verifies that stop-all does
// not claim that all commands stopped when one of them was left untouched.
func TestStopAllCmd_ReportsProcessesLeftUntouched(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	configPath := writeSleeperConfig(t)
	cmd := writeLegacyPIDStore(t, configPath)

	stdout, _ := captureOutput(t, func() {
		if err := stopAllCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("stop-all: %v", err)
		}
	})

	if strings.Contains(stdout, "all commands stopped") {
		t.Errorf("expected no claim that all commands stopped, got %q", stdout)
	}
	if !strings.Contains(stdout, "1 of 1 commands were not stopped") {
		t.Errorf("expected the report of the untouched command, got %q", stdout)
	}
	if !launcher.IsProcessRunning(cmd.Process.Pid) {
		t.Error("stop-all signaled a process whose identity cannot be verified")
	}
}

// TestRun_ConcurrentLaunchRefused verifies that two concurrent launches of the
// same config refuse the second one, because the running-check and the launch
// are protected by one inter-process lock (BUG-05, FR-2).
func TestRun_ConcurrentLaunchRefused(t *testing.T) {
	configPath := writeSleeperConfig(t)
	defer stopTrackedProcesses(t, configPath)

	var waitGroup sync.WaitGroup
	errCh := make(chan error, 2)

	for range 2 {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			errCh <- run(context.Background(), configPath, false)
		}()
	}
	waitGroup.Wait()
	close(errCh)

	successCount := 0
	refusedCount := 0
	for err := range errCh {
		if err == nil {
			successCount++
		} else if errors.Is(err, launcher.ErrCommandsAlreadyRunning) {
			refusedCount++
		}
	}
	if successCount != 1 {
		t.Errorf("expected exactly one successful launch, got %d", successCount)
	}
	if refusedCount != 1 {
		t.Errorf("expected exactly one refused launch, got %d", refusedCount)
	}
}

// TestStopAllCmd_AllStopped verifies that when all tracked processes are
// actually stopped, the success line "all commands stopped" is printed
// (BUG-08).
func TestStopAllCmd_AllStopped(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	configPath := writeSleeperConfig(t)
	defer stopTrackedProcesses(t, configPath)

	if err := run(context.Background(), configPath, false); err != nil {
		t.Fatalf("run: %v", err)
	}

	stdout, _ := captureOutput(t, func() {
		if err := stopAllCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("stop-all: %v", err)
		}
	})

	if !strings.Contains(stdout, "all commands stopped") {
		t.Errorf("expected the success line for all-stopped, got %q", stdout)
	}
}

// TestStopAllCmd_PartialStopped verifies that when some processes are stopped
// and some are already gone, the partial report is accurate (BUG-08).
func TestStopAllCmd_PartialStopped(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	configPath := writeSleeperConfig(t)
	defer stopTrackedProcesses(t, configPath)

	if err := run(context.Background(), configPath, false); err != nil {
		t.Fatalf("run: %v", err)
	}

	// Add an already-gone entry to the store, so stop-all sees one
	// stopped and one gone.
	pidFile := configPath + ".pids.json"
	content, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("read pid store: %v", err)
	}
	var entries map[string]json.RawMessage
	unmarshalErr := json.Unmarshal(content, &entries)
	if unmarshalErr != nil {
		t.Fatalf("decode pid store: %v", unmarshalErr)
	}
	entries["gone"] = json.RawMessage(fmt.Sprintf(`{"pid":%d}`, deadPID(t)))
	updated, err := json.Marshal(entries)
	if err != nil {
		t.Fatalf("encode pid store: %v", err)
	}
	if err := os.WriteFile(pidFile, updated, 0o644); err != nil {
		t.Fatalf("write pid store: %v", err)
	}

	stdout, _ := captureOutput(t, func() {
		if err := stopAllCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("stop-all: %v", err)
		}
	})

	if !strings.Contains(stdout, "were already stopped") {
		t.Errorf("expected a partial stop report, got %q", stdout)
	}
}

// TestStopAllOutput_LeftUntouchedWithStoppedAndGone verifies that when some
// processes were stopped, some were already gone, and some were left untouched,
// all three counts are reported together instead of only the LeftUntouched
// count (T060, BUG-08).
func TestStopAllOutput_LeftUntouchedWithStoppedAndGone(t *testing.T) {
	report := launcher.StopAllReport{Stopped: 2, Gone: 1, LeftUntouched: 1}
	stdout, _ := captureOutput(t, func() {
		if err := stopAllOutput(logger.New(), report); err != nil {
			t.Errorf("stopAllOutput: %v", err)
		}
	})
	out := stdout
	for _, want := range []string{"2 commands stopped", "1 were already stopped", "1 of 4 commands were not stopped"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected output to contain %q, got %q", want, out)
		}
	}
}

// TestStopAllOutput_LeftUntouchedWithStopped verifies that when some processes
// were stopped and some were left untouched, both counts are reported (T060).
func TestStopAllOutput_LeftUntouchedWithStopped(t *testing.T) {
	report := launcher.StopAllReport{Stopped: 3, LeftUntouched: 2}
	stdout, _ := captureOutput(t, func() {
		if err := stopAllOutput(logger.New(), report); err != nil {
			t.Errorf("stopAllOutput: %v", err)
		}
	})
	out := stdout
	for _, want := range []string{"3 commands stopped", "2 of 5 commands were not stopped"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected output to contain %q, got %q", want, out)
		}
	}
}

// TestStopAllOutput_LeftUntouchedWithGone verifies that when some processes
// were already gone and some were left untouched, both counts are reported
// (T060).
func TestStopAllOutput_LeftUntouchedWithGone(t *testing.T) {
	report := launcher.StopAllReport{Gone: 2, LeftUntouched: 1}
	stdout, _ := captureOutput(t, func() {
		if err := stopAllOutput(logger.New(), report); err != nil {
			t.Errorf("stopAllOutput: %v", err)
		}
	})
	out := stdout
	for _, want := range []string{"2 were already stopped", "1 of 3 commands were not stopped"} {
		if !strings.Contains(out, want) {
			t.Errorf("expected output to contain %q, got %q", want, out)
		}
	}
}

// TestStopAllOutput_LeftUntouchedOnly verifies that when only some processes
// were left untouched, just that count is reported (T060).
func TestStopAllOutput_LeftUntouchedOnly(t *testing.T) {
	report := launcher.StopAllReport{LeftUntouched: 2}
	stdout, _ := captureOutput(t, func() {
		if err := stopAllOutput(logger.New(), report); err != nil {
			t.Errorf("stopAllOutput: %v", err)
		}
	})
	out := stdout
	if !strings.Contains(out, "2 of 2 commands were not stopped") {
		t.Errorf("expected output to contain LeftUntouched-only message, got %q", out)
	}
}

// TestStopAllOutput_AllGone verifies the exact all-gone report when every
// tracked process has already exited (BUG-08, T082).
func TestStopAllOutput_AllGone(t *testing.T) {
	const want = "nothing to stop, all tracked processes already exited"
	report := launcher.StopAllReport{Gone: 2}
	stdout, _ := captureOutput(t, func() {
		if err := stopAllOutput(logger.New(), report); err != nil {
			t.Errorf("stopAllOutput: %v", err)
		}
	})
	if got := strings.TrimSpace(stdout); got != want {
		t.Errorf("expected exact all-gone report %q, got %q", want, got)
	}
}

// TestStopAllCmd_HelpDoesNotTouchPIDStore verifies that -h and -help on
// stop-all print usage and return cleanly without running the command or
// touching any PID store (BUG-11, T084).
func TestStopAllCmd_HelpDoesNotTouchPIDStore(t *testing.T) {
	for _, arg := range []string{"-h", "-help"} {
		t.Run(arg, func(t *testing.T) {
			parent := t.TempDir()
			workDir := filepath.Join(parent, "work")
			if err := os.Mkdir(workDir, 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			t.Chdir(workDir)

			stdout, stderr := captureOutput(t, func() {
				if err := stopAllCmd(context.Background(), []string{arg}, ""); err != nil {
					t.Errorf("stop-all %s: %v", arg, err)
				}
			})

			if !strings.Contains(stderr, "Usage of stop-all:") {
				t.Errorf("expected stop-all usage on stderr, got %q", stderr)
			}
			if strings.Contains(stderr, "no tracked processes") {
				t.Errorf("stop-all %s ran the command and touched the PID store: %q", arg, stderr)
			}
			if stdout != "" {
				t.Errorf("expected no stdout for stop-all %s, got %q", arg, stdout)
			}

			// The old behavior derived a PID file from the current directory.
			pidFile := workDir + ".pids.json"
			if _, err := os.Stat(pidFile); !os.IsNotExist(err) {
				t.Errorf("stop-all %s created PID store %s (stat err: %v)", arg, pidFile, err)
			}
		})
	}
}

// TestAddCmd_HelpDoesNotTouchConfig verifies that -h and -help on add print
// usage and return cleanly (exit 0) without touching the configuration file or
// PID store (T093).
func TestAddCmd_HelpDoesNotTouchConfig(t *testing.T) {
	for _, arg := range []string{"-h", "-help"} {
		t.Run(arg, func(t *testing.T) {
			parent := t.TempDir()
			workDir := filepath.Join(parent, "work")
			if err := os.Mkdir(workDir, 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			t.Chdir(workDir)

			configPath := filepath.Join(parent, "config.yaml")
			if err := os.WriteFile(configPath, []byte("commands: []\n"), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}
			before, err := os.ReadFile(configPath)
			if err != nil {
				t.Fatalf("read config: %v", err)
			}

			stdout, stderr := captureOutput(t, func() {
				if err = addCmd(context.Background(), []string{"-config", configPath, arg}, ""); err != nil {
					t.Errorf("add %s: %v", arg, err)
				}
			})

			if !strings.Contains(stderr, "Usage of add:") {
				t.Errorf("expected add usage on stderr, got %q", stderr)
			}
			if stdout != "" {
				t.Errorf("expected no stdout for add %s, got %q", arg, stdout)
			}

			// The configuration file must be left exactly as it was.
			after, err := os.ReadFile(configPath)
			if err != nil {
				t.Fatalf("read config: %v", err)
			}
			if !bytes.Equal(before, after) {
				t.Errorf("expected the configuration file to stay unchanged, got %q", after)
			}
		})
	}
}

// TestPrintTable_NonASCIINames verifies that table columns stay aligned for
// non-ASCII names (padded by rune count, not byte count), and that ASCII
// output is byte-for-byte unchanged (BUG-14).
func TestPrintTable_NonASCIINames(t *testing.T) {
	// "слово" is 5 runes but 10 bytes; columnWidths must use rune count.
	widths := columnWidths([][]string{{"NAME", "PID"}, {"слово", "1"}})
	if widths[0] != utf8.RuneCountInString("слово") {
		t.Errorf("expected width %d runes, got %d", utf8.RuneCountInString("слово"), widths[0])
	}

	// printTable must pad non-ASCII cells so columns stay aligned:
	// "слово" (10 bytes) + 2 spaces padding, then "1234" at byte index 12.
	var out bytes.Buffer
	printTable(&out, [][]string{{"NAME", "PID"}, {"слово", "1234"}})
	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	dataRow := lines[2]
	pidIdx := strings.Index(dataRow, "1234")
	wantPidIdx := len("слово") + 2 // 10 bytes + 2 spaces
	if pidIdx != wantPidIdx {
		t.Errorf("expected PID at byte index %d, got %d (padding may use byte count instead of rune count)", wantPidIdx, pidIdx)
	}

	// ASCII output is byte-for-byte unchanged.
	var asciiBuf bytes.Buffer
	printTable(&asciiBuf, [][]string{{"NAME", "PID"}, {"sleeper", "1234"}})
	const wantASCII = "NAME     PID \n-------  ----\nsleeper  1234\n"
	if asciiBuf.String() != wantASCII {
		t.Errorf("ASCII output changed: got %q, want %q", asciiBuf.String(), wantASCII)
	}
}

// TestStopAllCmd_CanceledContext aborts promptly when the context is canceled
// before stop-all begins, returning an interruption error wrapping
// context.Canceled (BUG-04, FR-4).
func TestStopAllCmd_CanceledContext(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	configPath := writeSleeperConfig(t)

	// Start a trapped process that ignores SIGTERM and record it in the
	// PID store with its start time, so that its identity is verified and
	// stop-all proceeds to wait for it. The helper starts it as its own
	// process group leader and returns only after the trap is installed,
	// so the stop always reaches a prepared process and the canceled
	// context aborts the wait for the process to exit.
	trapped := testutil.StartTrappedProcess(t, "while :; do :; done")

	pidFile := configPath + ".pids.json"
	content := fmt.Sprintf(`{"sleeper":{"pid":%d,"startTime":%d}}`, trapped.PID, procStartTimeOfTest(trapped.PID))
	if err := os.WriteFile(pidFile, []byte(content), 0o644); err != nil {
		t.Fatalf("write pid store: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	stopErr := stopAllCmd(ctx, []string{"-config", configPath}, "")
	if stopErr == nil {
		t.Fatal("expected an error for the canceled stop-all")
	}
	if !errors.Is(stopErr, context.Canceled) {
		t.Errorf("expected the error to wrap context.Canceled, got %v", stopErr)
	}
}

// startStatusLiveProcess starts a detached sleep process and returns its
// PID.
func startStatusLiveProcess(t *testing.T) int {
	t.Helper()

	cmd := exec.CommandContext(context.Background(), "sleep", "100")
	setProcessGroupLeader(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	return cmd.Process.Pid
}

// TestStatusCmd_UnverifiableRenderedAndRetained verifies that status
// renders a live legacy entry as unverifiable and keeps the entry.
func TestStatusCmd_UnverifiableRenderedAndRetained(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	configPath := writeSleeperConfig(t)
	cmd := writeLegacyPIDStore(t, configPath)

	stdout, _ := captureOutput(t, func() {
		if err := statusCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("status: %v", err)
		}
	})

	if !strings.Contains(stdout, "legacy") {
		t.Errorf("expected the unverifiable command to be reported, got %q", stdout)
	}
	if !strings.Contains(stdout, "unverifiable") {
		t.Errorf("expected the unverifiable status, got %q", stdout)
	}
	if strings.Contains(stdout, "stopped") {
		t.Errorf("unverifiable must be rendered distinctly from stopped, got %q", stdout)
	}

	store := launcher.NewPIDStore(configPath+".pids.json", logger.New())
	if err := store.Load(); err != nil {
		t.Fatalf("load pid store: %v", err)
	}
	if _, ok := store.Get("legacy"); !ok {
		t.Error("the unverifiable entry must be kept by status")
	}
	if !launcher.IsProcessRunning(cmd.Process.Pid) {
		t.Error("the process of the unverifiable entry must stay alive")
	}
}

// TestStatusCmd_PrunesGoneAndReused verifies that status prunes the
// entries of gone and reused processes and does not report them.
func TestStatusCmd_PrunesGoneAndReused(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	configPath := writeSleeperConfig(t)
	pidFile := configPath + ".pids.json"
	livePID := startStatusLiveProcess(t)
	gonePID := deadPID(t)
	content := fmt.Sprintf(`{"gone":{"pid":%d},"reused":{"pid":%d,"startTime":1}}`, gonePID, livePID)
	if err := os.WriteFile(pidFile, []byte(content), 0o644); err != nil {
		t.Fatalf("write pid store: %v", err)
	}

	stdout, _ := captureOutput(t, func() {
		if err := statusCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("status: %v", err)
		}
	})

	if strings.Contains(stdout, "gone") || strings.Contains(stdout, "reused") {
		t.Errorf("gone and reused entries must not be reported, got %q", stdout)
	}

	store := launcher.NewPIDStore(pidFile, logger.New())
	if err := store.Load(); err != nil {
		t.Fatalf("load pid store: %v", err)
	}
	if _, ok := store.Get("gone"); ok {
		t.Error("the gone entry must be pruned")
	}
	if _, ok := store.Get("reused"); ok {
		t.Error("the reused entry must be pruned")
	}
}

// TestRun_RefusesWhenUnverifiableLiveEntryExists verifies that a plain
// run is refused when a legacy entry with a live PID exists.
func TestRun_RefusesWhenUnverifiableLiveEntryExists(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	configPath := writeSleeperConfig(t)
	cmd := writeLegacyPIDStore(t, configPath)

	err := run(context.Background(), configPath, false)
	if err == nil {
		t.Fatal("expected the run to be refused")
	}
	for _, want := range []string{"legacy", "stop-all", "--force-unverified", "stop legacy --force-unverified"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error message %q must contain %q", err.Error(), want)
		}
	}
	if !launcher.IsProcessRunning(cmd.Process.Pid) {
		t.Error("the process of the unverifiable entry must stay alive")
	}

	store := launcher.NewPIDStore(configPath+".pids.json", logger.New())
	if err := store.Load(); err != nil {
		t.Fatalf("load pid store: %v", err)
	}
	if _, ok := store.Get("legacy"); !ok {
		t.Error("the unverifiable entry must be preserved")
	}
}

// TestRun_RestartRefusesWhenUnverifiableRemains verifies that -restart
// stops nothing verifiable and refuses the launch naming the legacy
// command, preserving the entry.
func TestRun_RestartRefusesWhenUnverifiableRemains(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	configPath := writeSleeperConfig(t)
	cmd := writeLegacyPIDStore(t, configPath)

	err := run(context.Background(), configPath, true)
	if err == nil {
		t.Fatal("expected the run with -restart to be refused")
	}
	if !strings.Contains(err.Error(), "legacy") {
		t.Errorf("error message %q must name the command", err.Error())
	}
	for _, want := range []string{"stop legacy --force-unverified"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error message %q must contain %q", err.Error(), want)
		}
	}
	if !launcher.IsProcessRunning(cmd.Process.Pid) {
		t.Error("the process of the unverifiable entry must stay alive")
	}

	store := launcher.NewPIDStore(configPath+".pids.json", logger.New())
	if err := store.Load(); err != nil {
		t.Fatalf("load pid store: %v", err)
	}
	if _, ok := store.Get("legacy"); !ok {
		t.Error("the unverifiable entry must be preserved by the restart refusal")
	}
}

// TestRun_GoneAndReusedEntriesDoNotBlock verifies that verified
// gone/reused entries do not block a launch.
func TestRun_GoneAndReusedEntriesDoNotBlock(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	configPath := writeSleeperConfig(t)
	pidFile := configPath + ".pids.json"
	livePID := startStatusLiveProcess(t)
	gonePID := deadPID(t)
	content := fmt.Sprintf(`{"gone":{"pid":%d},"reused":{"pid":%d,"startTime":1}}`, gonePID, livePID)
	if err := os.WriteFile(pidFile, []byte(content), 0o644); err != nil {
		t.Fatalf("write pid store: %v", err)
	}

	if err := run(context.Background(), configPath, false); err != nil {
		t.Fatalf("run: %v", err)
	}
	defer stopTrackedProcesses(t, configPath)
}

// TestRun_RefusalForUnverifiableWithHints verifies that run() delegates
// the running-command check to the launcher guard and reports the typed
// refusal with its hints.
func TestRun_RefusalForUnverifiableWithHints(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	configPath := writeSleeperConfig(t)
	cmd := writeLegacyPIDStore(t, configPath)

	err := run(context.Background(), configPath, false)
	if err == nil {
		t.Fatal("expected the run to be refused")
	}
	requireActiveCommandsRefusal(t, err, "legacy", "stop-all", "stop legacy --force-unverified")
	if !launcher.IsProcessRunning(cmd.Process.Pid) {
		t.Error("the refused run terminated the process of the unverifiable entry")
	}
}

// TestRun_RestartRefusalForUnverifiableWithHint verifies that a restart
// that cannot stop an unverifiable command reports the restart refusal
// with the unverified stop hint.
func TestRun_RestartRefusalForUnverifiableWithHint(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	configPath := writeSleeperConfig(t)
	cmd := writeLegacyPIDStore(t, configPath)

	err := run(context.Background(), configPath, true)
	if err == nil {
		t.Fatal("expected the restart to be refused")
	}

	var target *launcher.RunningCommandsError
	if !errors.As(err, &target) {
		t.Fatalf("expected *launcher.RunningCommandsError, got %T", err)
	}
	if !strings.Contains(err.Error(), "legacy") {
		t.Errorf("the error must name the command, got %v", err)
	}
	for _, hint := range []string{"stop legacy --force-unverified"} {
		if !strings.Contains(err.Error(), hint) {
			t.Errorf("the error must contain %q, got %v", hint, err)
		}
	}
	if !launcher.IsProcessRunning(cmd.Process.Pid) {
		t.Error("the unverifiable process must stay alive after the restart refusal")
	}
}
