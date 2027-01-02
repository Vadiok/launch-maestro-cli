package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/config"
)

// TestCommandSpec_Durations verifies that duration parsing failures keep
// today's exact messages (data-model.md §commandSpec: commandSpec.delay
// and commandSpec.timeout are the constrained inputs).
func TestCommandSpec_Durations(t *testing.T) {
	tests := []struct {
		name      string
		delay     string
		timeout   string
		wantDelay time.Duration
		wantErr   string
	}{
		{"empty", "", "", 0, ""},
		{"fraction", "0.5", "1.25", 500 * time.Millisecond, ""},
		{"invalid delay", "abc", "", 0, `invalid delay "abc": invalid seconds format`},
		{"negative delay", "-5", "", 0, `invalid delay "-5": seconds must be non-negative`},
		{"infinite delay", "Inf", "", 0, `invalid delay "Inf": seconds must be finite`},
		{"invalid timeout", "", "abc", 0, `invalid timeout "abc": invalid seconds format`},
		{"out of range delay", "1e10", "", 0, "out of range"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			spec := CommandSpec{Delay: testCase.delay, Timeout: testCase.timeout}

			delay, timeout, err := spec.durations()
			if testCase.wantErr != "" {
				if err == nil {
					t.Fatal("expected an error")
				}
				if !strings.Contains(err.Error(), testCase.wantErr) {
					t.Errorf("durations: got %q, want it to contain %q", err.Error(), testCase.wantErr)
				}

				return
			}
			if err != nil {
				t.Fatalf("durations: %v", err)
			}
			if delay != testCase.wantDelay {
				t.Errorf("delay: got %v, want %v", delay, testCase.wantDelay)
			}
			if testCase.timeout != "" && timeout == 0 {
				t.Errorf("timeout: got %v, want a non-zero duration", timeout)
			}
		})
	}
}

// TestCommandSpec_Environment verifies that a malformed environment item
// produces the wrapped usage error of today, wrapping ErrInvalidEnvVar and
// classifying as exit code 2.
func TestCommandSpec_Environment(t *testing.T) {
	spec := CommandSpec{Env: "KEY"}

	_, err := spec.environment()
	if err == nil {
		t.Fatal("expected an error for a malformed environment item")
	}
	if !errors.Is(err, ErrInvalidEnvVar) {
		t.Errorf("environment: expected ErrInvalidEnvVar, got %v", err)
	}
	if Classify(err) != ExitUsage {
		t.Errorf("environment: expected exit code 2, got %d", Classify(err))
	}
}

// TestBuildCommand_FieldByFieldConstruction verifies that a command is
// built from the named fields of the spec: adding a field to CommandSpec
// cannot misorder arguments, because there are none (SC-004, acceptance
// 2.2 of the user story).
//
//nolint:gocyclo,cyclop // The complexity is the sum of the small table checkers below.
func TestBuildCommand_FieldByFieldConstruction(t *testing.T) {
	spec := CommandSpec{
		Name:      "web",
		Cmd:       "serve",
		Args:      `-p 80 --verbose`,
		Delay:     "0.5",
		Timeout:   "2",
		Detach:    false,
		Shell:     true,
		ShellPath: "/bin/sh",
		Env:       "A=1,B=2",
		CWD:       "/tmp",
		DependsOn: "db, cache",
	}

	cmd, err := BuildCommand(spec)
	if err != nil {
		t.Fatalf("BuildCommand: %v", err)
	}

	tests := []struct {
		name  string
		check func(t *testing.T, cmd *config.Command)
	}{
		{"identity fields", func(t *testing.T, cmd *config.Command) {
			t.Helper()

			if cmd.Name != "web" || cmd.Cmd != "serve" || cmd.CWD != "/tmp" {
				t.Errorf("identity: got %+v", cmd)
			}
		}},
		{"parsed args", func(t *testing.T, cmd *config.Command) {
			t.Helper()

			want := []string{"-p", "80", "--verbose"}
			if len(cmd.Args) != len(want) {
				t.Fatalf("args: got %v, want %v", cmd.Args, want)
			}
			for i := range want {
				if cmd.Args[i] != want[i] {
					t.Errorf("args[%d]: got %q, want %q", i, cmd.Args[i], want[i])
				}
			}
		}},
		{"durations", func(t *testing.T, cmd *config.Command) {
			t.Helper()

			if cmd.Delay.Duration != 500*time.Millisecond || cmd.Timeout.Duration != 2*time.Second {
				t.Errorf("durations: got %v/%v", cmd.Delay.Duration, cmd.Timeout.Duration)
			}
		}},
		{"flags", func(t *testing.T, cmd *config.Command) {
			t.Helper()

			if cmd.Detach == nil || *cmd.Detach {
				t.Errorf("detach: got %v", cmd.Detach)
			}
			if !cmd.Shell || cmd.ShellPath != "/bin/sh" {
				t.Errorf("shell: got %v/%v", cmd.Shell, cmd.ShellPath)
			}
		}},
		{"environment", func(t *testing.T, cmd *config.Command) {
			t.Helper()

			if len(cmd.Env) != 2 || cmd.Env["A"] != "1" || cmd.Env["B"] != "2" {
				t.Errorf("env: got %v", cmd.Env)
			}
		}},
		{"dependencies", func(t *testing.T, cmd *config.Command) {
			t.Helper()

			if len(cmd.DependsOn) != 2 || cmd.DependsOn[0] != "db" || cmd.DependsOn[1] != "cache" {
				t.Errorf("dependsOn: got %v", cmd.DependsOn)
			}
		}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			testCase.check(t, cmd)
		})
	}
}

// TestAddCmd_WritesCommand verifies the add subcommand end to end on a
// scratch configuration file.
func TestAddCmd_WritesCommand(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "c.yaml")

	if err := InitCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
		t.Fatalf("init: %v", err)
	}

	err := AddCmd(context.Background(), []string{
		"-config", configPath, "-name", "echoer", "-cmd", "echo", "-args", "hello world",
		"-env", "A=1", "-delay", "0.25",
	}, "")
	if err != nil {
		t.Fatalf("add: %v", err)
	}

	cfg, err := config.LoadRaw(configPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}
	if len(cfg.Commands) != 1 {
		t.Fatalf("expected one command, got %d", len(cfg.Commands))
	}
	added := cfg.Commands[0]
	if added.Name != "echoer" || added.Cmd != "echo" || added.Delay.Duration != 250*time.Millisecond {
		t.Errorf("added command: got %+v", added)
	}
}

// TestAddCmd_MissingFlagsAreUsage verifies that missing required flags
// classify as usage errors (exit code 2).
func TestAddCmd_MissingFlagsAreUsage(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{"missing name", []string{"-cmd", "echo"}},
		{"missing cmd", []string{"-name", "x"}},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			configPath := filepath.Join(t.TempDir(), "missing.yaml")

			err := AddCmd(context.Background(), append([]string{"-config", configPath}, testCase.args...), "")
			if err == nil {
				t.Fatal("expected an error")
			}
			if Classify(err) != ExitUsage {
				t.Errorf("expected exit code 2, got %d (%v)", Classify(err), err)
			}
		})
	}
}

// TestAddCmd_HelpDoesNotTouchConfig verifies that a help request returns
// cleanly without touching the configuration file.
func TestAddCmd_HelpDoesNotTouchConfig(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "c.yaml")
	if err := os.WriteFile(configPath, []byte("commands: []\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	before, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}

	helpErr := AddCmd(context.Background(), []string{"-config", configPath, "-h"}, "")
	if helpErr != nil {
		t.Fatalf("add -h: %v", helpErr)
	}

	after, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if string(before) != string(after) {
		t.Errorf("expected the configuration to stay unchanged, got %q", after)
	}
}
