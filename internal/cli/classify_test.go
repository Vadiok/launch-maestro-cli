package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/launcher"
)

// TestClassify verifies the exit-code contract: nil is success (0), usage
// errors (UsageError, reachable through errors.As) are usage (2), and
// everything else is operational (1).
func TestClassify(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want int
	}{
		{"nil is success", nil, ExitSuccess},
		{"plain error is operational", ErrConfigFileExists, ExitOperational},
		{"usage error is usage", NewUsageError(ErrConfigFileExists), ExitUsage},
		{"double wrap stays usage", NewUsageError(NewUsageError(ErrConfigFileExists)), ExitUsage},
		{"wrapped usage error stays usage", fmt.Errorf("outer: %w", NewUsageError(ErrConfigFileExists)), ExitUsage},
		{"unknown command is usage", NewUsageError(ErrUnknownCommand), ExitUsage},
		{"restart with subcommand is usage", NewUsageError(ErrRestartWithSubcommand), ExitUsage},
		{"missing name is usage", NewUsageError(ErrNameFlagRequired), ExitUsage},
		{"missing cmd is usage", NewUsageError(ErrCmdFlagRequired), ExitUsage},
		{"malformed env var is usage", newEnvVarUsageError("KEY"), ExitUsage},
		{"config file exists is operational", ErrConfigFileExists, ExitOperational},
		{"wrapped config file exists is operational", fmt.Errorf("init: %w", ErrConfigFileExists), ExitOperational},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := Classify(testCase.err); got != testCase.want {
				t.Errorf("Classify(%v): got %d, want %d", testCase.err, got, testCase.want)
			}
		})
	}
}

// TestClassify_ExportedSentinelsAreOperational verifies the sentinel
// catalog: every exported sentinel error of internal/config and
// internal/launcher classifies as operational (exit 1), and no exported
// sentinel is a usage error.
func TestClassify_ExportedSentinelsAreOperational(t *testing.T) {
	sentinels := []struct {
		name  string
		err   error
		scope string
	}{
		{"config.ErrInvalidSecondsFormat", config.ErrInvalidSecondsFormat, "internal/config"},
		{"config.ErrSecondsNotANumber", config.ErrSecondsNotANumber, "internal/config"},
		{"config.ErrSecondsInfinite", config.ErrSecondsInfinite, "internal/config"},
		{"config.ErrSecondsNegative", config.ErrSecondsNegative, "internal/config"},
		{"config.ErrSecondsOutOfRange", config.ErrSecondsOutOfRange, "internal/config"},
		{"launcher.ErrPIDStoreLoad", launcher.ErrPIDStoreLoad, "internal/launcher"},
		{"launcher.ErrCommandsAlreadyRunning", launcher.ErrCommandsAlreadyRunning, "internal/launcher"},
		{"launcher.ErrCommandNotTracked", launcher.ErrCommandNotTracked, "internal/launcher"},
	}

	for _, sentinel := range sentinels {
		t.Run(sentinel.name, func(t *testing.T) {
			if got := Classify(sentinel.err); got != ExitOperational {
				t.Errorf("Classify(%s from %s): got %d, want %d", sentinel.name, sentinel.scope, got, ExitOperational)
			}
			if got := Classify(fmt.Errorf("wrapped: %w", sentinel.err)); got != ExitOperational {
				t.Errorf("Classify(wrapped %s): got %d, want %d", sentinel.name, got, ExitOperational)
			}
		})
	}
}

// TestExitCodes exercises every documented exit code through the real
// subcommand paths (SC-005, contracts/error-taxonomy.md): success is 0, a
// misuse of the command line is 2, and an operational failure is 1. The
// invalid -delay case pins the current behavior: the value came from the
// command line, and the failure resolves to the operational code 1,
// exactly as before the refactor (research.md R3: pinned, not invented).
func TestExitCodes(t *testing.T) {
	tests := []struct {
		name string
		code int
		run  func(t *testing.T) error
	}{
		{
			name: "success: init creates the config (0)",
			code: ExitSuccess,
			run: func(t *testing.T) error {
				t.Helper()

				return InitCmd(context.Background(), []string{"-config", filepath.Join(t.TempDir(), "c.yaml")}, "")
			},
		},
		{
			name: "success: version reports the build (0)",
			code: ExitSuccess,
			run: func(t *testing.T) error {
				t.Helper()

				return VersionCmd(BuildInfo{Version: "dev", Commit: "none", Date: "unknown"})
			},
		},
		{
			name: "usage: unknown subcommand (2)",
			code: ExitUsage,
			run: func(t *testing.T) error {
				t.Helper()

				return RunCommand(context.Background(), []string{"bogus-subcommand"}, "", false, BuildInfo{})
			},
		},
		{
			name: "usage: bad flag on add (2)",
			code: ExitUsage,
			run: func(t *testing.T) error {
				t.Helper()

				return AddCmd(context.Background(), []string{"-config", "unused.yaml", "-nope"}, "")
			},
		},
		{
			name: "operational: invalid -delay on add (1, pinned current behavior)",
			code: ExitOperational,
			run: func(t *testing.T) error {
				t.Helper()

				return AddCmd(context.Background(), []string{"-config", "unused.yaml", "-name", "a", "-cmd", "echo", "-delay", "abc"}, "")
			},
		},
		{
			name: "operational: missing config on validate (1)",
			code: ExitOperational,
			run: func(t *testing.T) error {
				t.Helper()

				return ValidateCmd(context.Background(), []string{"-config", filepath.Join(t.TempDir(), "missing.yaml")}, "")
			},
		},
		{
			name: "usage: -restart with a subcommand (2)",
			code: ExitUsage,
			run: func(t *testing.T) error {
				t.Helper()

				return RunCommand(context.Background(), []string{"list"}, "", true, BuildInfo{})
			},
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			err := testCase.run(t)
			if got := Classify(err); got != testCase.code {
				t.Errorf("expected exit code %d, got %d (error: %v)", testCase.code, got, err)
			}
		})
	}
}

// TestExitCodes_InterruptedRunIsOperational pins the interruption contract
// (T016, research.md R3): a canceled context reaches the run path through
// the launcher and resolves into an operational error, which exits 1, not
// a usage error.
func TestExitCodes_InterruptedRunIsOperational(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "c.yaml")
	if err := os.WriteFile(configPath, []byte("commands:\n  - name: sleeper\n    cmd: sleep\n    args: \"30\"\n"), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := RunConfig(ctx, configPath, false)
	if err == nil {
		t.Fatal("expected an error for an interrupted run")
	}
	if got := Classify(err); got != ExitOperational {
		t.Errorf("expected exit code 1 for an interrupted run, got %d (%v)", got, err)
	}
}

// TestNewUsageError verifies the constructor: nil stays nil and an
// existing usage wrapper is preserved.
func TestNewUsageError(t *testing.T) {
	if NewUsageError(nil) != nil {
		t.Error("NewUsageError(nil): expected nil")
	}

	first := NewUsageError(ErrConfigFileExists)
	if first == nil {
		t.Fatal("expected a wrapped error")
	}
	if rewrapped := NewUsageError(first); !errors.Is(rewrapped, ErrConfigFileExists) {
		t.Error("NewUsageError: expected an existing wrapper to be preserved")
	}
	if !errors.Is(first, ErrConfigFileExists) {
		t.Error("expected the wrapped error to unwrap to the original")
	}
}

// TestUsageError_NilMessage verifies the zero-value message.
func TestUsageError_NilMessage(t *testing.T) {
	var usage UsageError

	if usage.Error() != "" {
		t.Errorf("UsageError zero value: got %q, want %q", usage.Error(), "")
	}
}

// TestParseGlobalFlags verifies the global flag parsing and its usage
// classification.
func TestParseGlobalFlags(t *testing.T) {
	t.Helper()

	t.Run("defaults", func(t *testing.T) {
		configPath, restart, showVersion, rest, err := parseGlobalFlags([]string{"list"})
		if err != nil {
			t.Fatalf("parseGlobalFlags: %v", err)
		}
		if configPath != "" || restart || showVersion {
			t.Errorf("parseGlobalFlags: got %q/%v/%v", configPath, restart, showVersion)
		}
		if len(rest) != 1 || rest[0] != "list" {
			t.Errorf("parseGlobalFlags: got %v", rest)
		}
	})
}

// TestParseGlobalFlags_Values verifies the parsed global flag values.
func TestParseGlobalFlags_Values(t *testing.T) {
	t.Helper()

	configPath, restart, showVersion, rest, err := parseGlobalFlags([]string{"-config", "c.yaml", "-restart", "run"})
	if err != nil {
		t.Fatalf("parseGlobalFlags: %v", err)
	}
	if configPath != "c.yaml" || !restart {
		t.Errorf("parseGlobalFlags: got %q/%v", configPath, restart)
	}
	if showVersion {
		t.Error("parseGlobalFlags: unexpected -version")
	}
	if len(rest) != 1 || rest[0] != "run" {
		t.Errorf("parseGlobalFlags: got %v", rest)
	}
}

// TestParseGlobalFlags_BadFlagIsUsage verifies a bad global flag classifies
// as a usage error.
func TestParseGlobalFlags_BadFlagIsUsage(t *testing.T) {
	configPath, restart, showVersion, _, err := parseGlobalFlags([]string{"-nope"})
	if configPath != "" || restart || showVersion {
		t.Error("parseGlobalFlags: expected no parsed values for a bad global flag")
	}
	if err == nil {
		t.Fatal("expected an error for a bad global flag")
	}
	if Classify(err) != ExitUsage {
		t.Errorf("expected exit code 2, got %d (%v)", Classify(err), err)
	}
}

// TestConfigPathOrDefault verifies the default config path fallback.
func TestConfigPathOrDefault(t *testing.T) {
	if got := configPathOrDefault(""); got != defaultConfigPath {
		t.Errorf("configPathOrDefault: got %q, want %q", got, defaultConfigPath)
	}
	if got := configPathOrDefault("c.yaml"); got != "c.yaml" {
		t.Errorf("configPathOrDefault: got %q, want %q", got, "c.yaml")
	}
}

// TestParseDurationSeconds verifies the shared seconds parser wrapper.
func TestParseDurationSeconds(t *testing.T) {
	got, err := parseDurationSeconds("0.25")
	if err != nil {
		t.Fatalf("parseDurationSeconds: %v", err)
	}
	if got != 250*time.Millisecond {
		t.Errorf("parseDurationSeconds: got %v, want %v", got, 250*time.Millisecond)
	}
}

// TestParseEnv verifies the shared KEY=VAL parser, including the malformed
// item classification.
func TestParseEnv(t *testing.T) {
	t.Helper()

	t.Run("valid", func(t *testing.T) {
		env, err := ParseEnv("A=1, B=2 ,C=x y")
		if err != nil {
			t.Fatalf("ParseEnv: %v", err)
		}
		want := map[string]string{"A": "1", "B": "2", "C": "x y"}
		if len(env) != len(want) {
			t.Fatalf("ParseEnv: got %v, want %v", env, want)
		}
		for key, value := range want {
			if env[key] != value {
				t.Errorf("ParseEnv[%q]: got %q, want %q", key, env[key], value)
			}
		}
	})

	t.Run("empty", func(t *testing.T) {
		env, err := ParseEnv("")
		if err != nil {
			t.Fatalf("ParseEnv: %v", err)
		}
		if len(env) != 0 {
			t.Errorf("ParseEnv: got %v, want an empty map", env)
		}
	})
}

// TestParseEnv_MalformedItemsAreUsage verifies the malformed KEY=VAL items
// classify as usage errors.
func TestParseEnv_MalformedItemsAreUsage(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"item without a value", "KEY"},
		{"empty key", "=1"},
		{"whitespace in key", "A B=1"},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := ParseEnv(testCase.input)
			if !errors.Is(err, ErrInvalidEnvVar) {
				t.Errorf("ParseEnv(%q): expected ErrInvalidEnvVar, got %v", testCase.input, err)
			}
			if Classify(err) != ExitUsage {
				t.Errorf("ParseEnv(%q): expected exit code 2, got %d", testCase.input, Classify(err))
			}
		})
	}
}

// TestParseStringList verifies the shared comma-separated list parser.
func TestParseStringList(t *testing.T) {
	tests := []struct {
		input string
		want  []string
	}{
		{"", nil},
		{"a", []string{"a"}},
		{"a,b", []string{"a", "b"}},
		{" a , b ,", []string{"a", "b"}},
		{" , ", nil},
	}

	for _, testCase := range tests {
		got := ParseStringList(testCase.input)
		if len(got) != len(testCase.want) {
			t.Fatalf("ParseStringList(%q): got %v, want %v", testCase.input, got, testCase.want)
		}
		for i := range got {
			if got[i] != testCase.want[i] {
				t.Errorf("ParseStringList(%q)[%d]: got %q, want %q", testCase.input, i, got[i], testCase.want[i])
			}
		}
	}
}
