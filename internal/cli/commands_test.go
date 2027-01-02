package cli

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vadiok/launch-maestro-cli/internal/launcher"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

// captureStdout captures everything the callback prints to standard
// output.
func captureStdout(t *testing.T, run func()) string {
	t.Helper()

	original := os.Stdout
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stdout = writer

	done := make(chan string, 1)
	go func() {
		var builder strings.Builder
		buffer := make([]byte, 4096)
		for {
			read, err := reader.Read(buffer)
			if read > 0 {
				builder.Write(buffer[:read])
			}
			if err != nil {
				done <- builder.String()

				break
			}
		}
	}()

	run()

	os.Stdout = original
	if err := writer.Close(); err != nil {
		t.Fatalf("close pipe: %v", err)
	}

	return <-done
}

// TestInitCmd verifies the init subcommand: creation, the existing-file
// refusal, and the -force overwrite.
func TestInitCmd(t *testing.T) {
	t.Run("creates the config", func(t *testing.T) {
		configPath := filepath.Join(t.TempDir(), "c.yaml")

		stdout := captureStdout(t, func() {
			if err := InitCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
				t.Errorf("init: %v", err)
			}
		})

		if !strings.Contains(stdout, "created config file "+configPath) {
			t.Errorf("init: expected the created message, got %q", stdout)
		}
	})

	t.Run("refuses an existing file", func(t *testing.T) {
		configPath := filepath.Join(t.TempDir(), "c.yaml")
		if err := os.WriteFile(configPath, []byte("commands: []\n"), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}

		err := InitCmd(context.Background(), []string{"-config", configPath}, "")
		if !errors.Is(err, ErrConfigFileExists) {
			t.Errorf("init: expected ErrConfigFileExists, got %v", err)
		}
		if Classify(err) != ExitOperational {
			t.Errorf("init: expected exit code 1, got %d", Classify(err))
		}
	})

	t.Run("force overwrites", func(t *testing.T) {
		configPath := filepath.Join(t.TempDir(), "c.yaml")
		if err := os.WriteFile(configPath, []byte("commands: []\n"), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}

		if err := InitCmd(context.Background(), []string{"-config", configPath, "-force"}, ""); err != nil {
			t.Errorf("init -force: %v", err)
		}
	})

	t.Run("bad flag is usage", func(t *testing.T) {
		err := InitCmd(context.Background(), []string{"-nope"}, "")
		if Classify(err) != ExitUsage {
			t.Errorf("init: expected exit code 2, got %d (%v)", Classify(err), err)
		}
	})
}

// TestRemoveCmd verifies the remove subcommand.
func TestRemoveCmd(t *testing.T) {
	t.Run("removes a command", func(t *testing.T) {
		configPath := filepath.Join(t.TempDir(), "c.yaml")
		if err := os.WriteFile(configPath, []byte("commands:\n  - name: a\n    cmd: echo\n"), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}

		stdout := captureStdout(t, func() {
			if err := RemoveCmd(context.Background(), []string{"-config", configPath, "-name", "a"}, ""); err != nil {
				t.Errorf("remove: %v", err)
			}
		})

		if !strings.Contains(stdout, `"a" removed from `+configPath) {
			t.Errorf("remove: expected the removed message, got %q", stdout)
		}
	})

	t.Run("missing name is usage", func(t *testing.T) {
		err := RemoveCmd(context.Background(), []string{"-config", "unused.yaml"}, "")
		if !errors.Is(err, ErrNameFlagRequired) || Classify(err) != ExitUsage {
			t.Errorf("remove: expected a usage error, got %v", err)
		}
	})

	t.Run("missing command is operational", func(t *testing.T) {
		configPath := filepath.Join(t.TempDir(), "c.yaml")
		if err := os.WriteFile(configPath, []byte("commands: []\n"), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}

		err := RemoveCmd(context.Background(), []string{"-config", configPath, "-name", "a"}, "")
		if err == nil || Classify(err) != ExitOperational {
			t.Errorf("remove: expected an operational error, got %v", err)
		}
	})
}

// TestListCmd verifies the list subcommand.
func TestListCmd(t *testing.T) {
	t.Run("empty config", func(t *testing.T) {
		configPath := filepath.Join(t.TempDir(), "c.yaml")
		if err := os.WriteFile(configPath, []byte("commands: []\n"), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}

		stdout := captureStdout(t, func() {
			if err := ListCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
				t.Errorf("list: %v", err)
			}
		})

		if stdout != "no commands\n" {
			t.Errorf("list: got %q, want %q", stdout, "no commands\n")
		}
	})

	t.Run("table layout", func(t *testing.T) {
		configPath := filepath.Join(t.TempDir(), "c.yaml")
		if err := os.WriteFile(configPath, []byte("commands:\n  - name: api\n    cmd: serve\n"), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}

		stdout := captureStdout(t, func() {
			if err := ListCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
				t.Errorf("list: %v", err)
			}
		})

		for _, want := range []string{"NAME  CMD", "api   serve", "true    false"} {
			if !strings.Contains(stdout, want) {
				t.Errorf("list: expected %q in the table, got %q", want, stdout)
			}
		}
	})

	t.Run("missing config is operational", func(t *testing.T) {
		err := ListCmd(context.Background(), []string{"-config", filepath.Join(t.TempDir(), "no.yaml")}, "")
		if err == nil || Classify(err) != ExitOperational {
			t.Errorf("list: expected an operational error, got %v", err)
		}
	})
}

// TestStatusCmd verifies the status subcommand against a config without a
// PID store: nothing is tracked, nothing is running.
func TestStatusCmd(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "c.yaml")
	if err := os.WriteFile(configPath, []byte("commands: []\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	stdout := captureStdout(t, func() {
		if err := StatusCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("status: %v", err)
		}
	})

	if stdout != "no running processes\n" {
		t.Errorf("status: got %q, want %q", stdout, "no running processes\n")
	}
}

// TestValidateCmd verifies the validate subcommand.
func TestValidateCmd(t *testing.T) {
	t.Run("valid config", func(t *testing.T) {
		configPath := filepath.Join(t.TempDir(), "c.yaml")
		if err := os.WriteFile(configPath, []byte("commands:\n  - name: a\n    cmd: echo\n"), 0o600); err != nil {
			t.Fatalf("write config: %v", err)
		}

		stdout := captureStdout(t, func() {
			if err := ValidateCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
				t.Errorf("validate: %v", err)
			}
		})

		if !strings.Contains(stdout, "configuration is valid") {
			t.Errorf("validate: got %q", stdout)
		}
	})

	t.Run("missing config is operational", func(t *testing.T) {
		err := ValidateCmd(context.Background(), []string{"-config", filepath.Join(t.TempDir(), "no.yaml")}, "")
		if err == nil || Classify(err) != ExitOperational {
			t.Errorf("validate: expected an operational error, got %v", err)
		}
	})
}

// TestVersionCmd verifies the version output.
func TestVersionCmd(t *testing.T) {
	stdout := captureStdout(t, func() {
		if err := VersionCmd(BuildInfo{Version: "1.2.3", Commit: "abc", Date: "today"}); err != nil {
			t.Errorf("version: %v", err)
		}
	})

	if !strings.HasPrefix(stdout, "launch-maestro-cli 1.2.3 (commit: abc, built: today)") {
		t.Errorf("version: got %q", stdout)
	}
}

// TestStopCmd verifies the stop subcommand: a missing -name is a usage
// error, and an untracked command with no PID store reports nothing and
// succeeds.
func TestStopCmd(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "c.yaml")
	if err := os.WriteFile(configPath, []byte("commands: []\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Run("missing name is usage", func(t *testing.T) {
		err := StopCmd(context.Background(), []string{"-config", configPath}, "")
		if !errors.Is(err, ErrNameFlagRequired) || Classify(err) != ExitUsage {
			t.Errorf("stop: expected a usage error, got %v", err)
		}
	})

	t.Run("untracked command succeeds", func(t *testing.T) {
		stdout := captureStdout(t, func() {
			if err := StopCmd(context.Background(), []string{"-config", configPath, "-name", "a"}, ""); err != nil {
				t.Errorf("stop: %v", err)
			}
		})

		if strings.Contains(stdout, "stopped") {
			t.Errorf("stop: expected no stopped message, got %q", stdout)
		}
	})
}

// TestStopAllOutput verifies the stop-all reporting paths.
func TestStopAllOutput(t *testing.T) {
	tests := []struct {
		name   string
		report launcher.StopAllReport
		want   string
	}{
		{
			name:   "nothing tracked prints nothing",
			report: launcher.StopAllReport{},
			want:   "",
		},
		{
			name:   "all stopped",
			report: launcher.StopAllReport{Stopped: 2},
			want:   "all commands stopped\n",
		},
		{
			name:   "stopped and gone",
			report: launcher.StopAllReport{Stopped: 1, Gone: 1},
			want:   "1 commands stopped, 1 were already stopped\n",
		},
		{
			name:   "all gone",
			report: launcher.StopAllReport{Gone: 2},
			want:   "nothing to stop, all tracked processes already exited\n",
		},
		{
			name:   "left untouched with stopped",
			report: launcher.StopAllReport{Stopped: 1, LeftUntouched: 1},
			want:   "1 commands stopped, 1 of 2 commands were not stopped\n",
		},
		{
			name:   "left untouched only",
			report: launcher.StopAllReport{LeftUntouched: 2},
			want:   "2 of 2 commands were not stopped\n",
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			stdout := captureStdout(t, func() {
				if err := StopAllOutput(logger.New(), testCase.report); err != nil {
					t.Errorf("StopAllOutput: %v", err)
				}
			})

			if stdout != testCase.want {
				t.Errorf("StopAllOutput: got %q, want %q", stdout, testCase.want)
			}
		})
	}
}

// TestStopAllCmd_NothingTracked verifies the stop-all subcommand against a
// config without a PID store.
func TestStopAllCmd_NothingTracked(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "c.yaml")
	if err := os.WriteFile(configPath, []byte("commands: []\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	stdout := captureStdout(t, func() {
		if err := StopAllCmd(context.Background(), []string{"-config", configPath}, ""); err != nil {
			t.Errorf("stop-all: %v", err)
		}
	})

	if stdout != "" {
		t.Errorf("stop-all: expected no output, got %q", stdout)
	}
}

// TestSubcommands_Registry verifies the dispatch map registry: every
// documented subcommand is registered, and the version entry wraps the
// build information.
func TestSubcommands_Registry(t *testing.T) {
	commands := subcommands(BuildInfo{Version: "test"})

	want := []string{"init", "add", "remove", "stop", "stop-all", "list", "status", "validate", "version"}
	if len(commands) != len(want) {
		t.Fatalf("subcommands: got %d entries, want %d", len(commands), len(want))
	}
	for _, name := range want {
		if _, ok := commands[name]; !ok {
			t.Errorf("subcommands: expected %q to be registered", name)
		}
	}

	if err := commands["version"](context.Background(), nil, ""); err != nil {
		t.Errorf("version: %v", err)
	}
}

// TestRunSubcommand_UnknownIsUsage verifies the dispatch of an unregistered
// subcommand.
func TestRunSubcommand_UnknownIsUsage(t *testing.T) {
	err := runSubcommand(context.Background(), "bogus", nil, "", BuildInfo{})
	if !errors.Is(err, ErrUnknownCommand) {
		t.Errorf("runSubcommand: expected ErrUnknownCommand, got %v", err)
	}
	if Classify(err) != ExitUsage {
		t.Errorf("runSubcommand: expected exit code 2, got %d", Classify(err))
	}
}

// TestRunConfig_MissingConfigIsOperational verifies the run path reports a
// configuration load failure as an operational error.
func TestRunConfig_MissingConfigIsOperational(t *testing.T) {
	err := RunConfig(context.Background(), filepath.Join(t.TempDir(), "missing.yaml"), false)
	if err == nil {
		t.Fatal("expected an error for a missing config")
	}
	if !strings.Contains(err.Error(), "failed to load config") {
		t.Errorf("RunConfig: expected the load failure, got %v", err)
	}
	if Classify(err) != ExitOperational {
		t.Errorf("RunConfig: expected exit code 1, got %d", Classify(err))
	}
}

// TestAddCmd_WarnsShellPathWithoutShell verifies the shell path warning of
// the add subcommand.
func TestAddCmd_WarnsShellPathWithoutShell(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "c.yaml")
	if err := os.WriteFile(configPath, []byte("commands: []\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	stdout := captureStdout(t, func() {
		err := AddCmd(context.Background(), []string{
			"-config", configPath, "-name", "a", "-cmd", "echo", "-shell_path", "/bin/sh",
		}, "")
		if err != nil {
			t.Errorf("add: %v", err)
		}
	})

	if !strings.Contains(stdout, "warning:") {
		t.Errorf("add: expected a warning, got %q", stdout)
	}
}

// TestDefaultConfigPathUsed verifies that subcommands fall back to the
// default config path when none is given.
func TestDefaultConfigPathUsed(t *testing.T) {
	t.Chdir(t.TempDir())

	if err := InitCmd(context.Background(), nil, ""); err != nil {
		t.Fatalf("init: %v", err)
	}

	if _, err := os.Stat(defaultConfigPath); err != nil {
		t.Errorf("expected the default config %q to be used: %v", defaultConfigPath, err)
	}
}
