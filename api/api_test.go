package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/launcher"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

func TestApi_LoadConfig(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	yamlContent := `
commands:
  - name: "sleep-1"
    cmd: "sleep"
    args: ["1"]
    detach: true
`
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}

	if len(cfg.Commands) != 1 {
		t.Errorf("expected 1 command, got %d", len(cfg.Commands))
	}
	if cfg.Commands[0].Name != "sleep-1" {
		t.Errorf("expected command name 'sleep-1', got %q", cfg.Commands[0].Name)
	}
}

func TestApi_LoadConfig_NotFound(t *testing.T) {
	_, err := LoadConfig("/nonexistent/path/config.yaml")
	if err == nil {
		t.Fatal("expected error for missing config file")
	}
}

// TestApi_LoadConfig_RejectsOutOfRangeDuration verifies that a program
// reading a configuration through the public library receives the same
// explicit rejection as the command-line tool.
func TestApi_LoadConfig_RejectsOutOfRangeDuration(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.yaml")
	yamlContent := `
commands:
  - name: "api"
    cmd: "sleep"
    args: ["1"]
    delay: 1e10
`
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	_, err := LoadConfig(configPath)
	if err == nil {
		t.Fatal("expected an error for an out-of-range duration")
	}
	if !errors.Is(err, config.ErrSecondsOutOfRange) {
		t.Errorf("expected config.ErrSecondsOutOfRange, got %v", err)
	}
	for _, want := range []string{"delay", "1e10", "api"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("expected the error to contain %q, got %v", want, err)
		}
	}
}

func TestApi_NewConfig(t *testing.T) {
	cfg := NewConfig()
	if cfg == nil {
		t.Fatal("NewConfig returned nil")
	}
	if len(cfg.Commands) != 0 {
		t.Errorf("expected empty config, got %d commands", len(cfg.Commands))
	}
}

func TestApi_SaveConfig(t *testing.T) {
	cfg := NewConfig()
	err := AddCommand(cfg, config.Command{
		Name:   "sleep-1",
		Cmd:    "sleep",
		Args:   config.StringOrList{"1"},
		Detach: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	if err = SaveConfig(cfg, configPath); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}

	loaded, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig after save: %v", err)
	}

	if len(loaded.Commands) != 1 {
		t.Errorf("expected 1 command after reload, got %d", len(loaded.Commands))
	}
	if loaded.Commands[0].Name != "sleep-1" {
		t.Errorf("expected command name 'sleep-1', got %q", loaded.Commands[0].Name)
	}
}

func TestApi_AddCommand(t *testing.T) {
	cfg := NewConfig()

	err := AddCommand(cfg, config.Command{
		Name:   "first",
		Cmd:    "sleep",
		Args:   config.StringOrList{"1"},
		Detach: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("AddCommand first: %v", err)
	}

	if len(cfg.Commands) != 1 {
		t.Errorf("expected 1 command, got %d", len(cfg.Commands))
	}

	err = AddCommand(cfg, config.Command{
		Name:      "second",
		Cmd:       "sleep",
		Args:      config.StringOrList{"2"},
		DependsOn: config.StringOrList{"first"},
		Detach:    boolPtr(true),
	})
	if err != nil {
		t.Fatalf("AddCommand second: %v", err)
	}

	if len(cfg.Commands) != 2 {
		t.Errorf("expected 2 commands, got %d", len(cfg.Commands))
	}
}

func TestApi_AddCommand_DuplicateName(t *testing.T) {
	cfg := NewConfig()

	err := AddCommand(cfg, config.Command{
		Name:   "dup",
		Cmd:    "sleep",
		Args:   config.StringOrList{"1"},
		Detach: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("AddCommand first: %v", err)
	}

	err = AddCommand(cfg, config.Command{
		Name:   "dup",
		Cmd:    "sleep",
		Args:   config.StringOrList{"2"},
		Detach: boolPtr(true),
	})
	if err == nil {
		t.Fatal("expected error for duplicate command name")
	}
}

func TestApi_AddCommand_EmptyName(t *testing.T) {
	cfg := NewConfig()

	err := AddCommand(cfg, config.Command{
		Name:   "",
		Cmd:    "sleep",
		Detach: boolPtr(true),
	})
	if err == nil {
		t.Fatal("expected error for empty command name")
	}
}

func TestApi_AddCommand_EmptyCmd(t *testing.T) {
	cfg := NewConfig()

	err := AddCommand(cfg, config.Command{
		Name:   "nocmd",
		Cmd:    "",
		Detach: boolPtr(true),
	})
	if err == nil {
		t.Fatal("expected error for empty cmd")
	}
}

func TestApi_RemoveCommand(t *testing.T) {
	cfg := NewConfig()

	err := AddCommand(cfg, config.Command{
		Name:   "to-remove",
		Cmd:    "sleep",
		Args:   config.StringOrList{"1"},
		Detach: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	if len(cfg.Commands) != 1 {
		t.Fatalf("expected 1 command before removal, got %d", len(cfg.Commands))
	}

	err = RemoveCommand(cfg, "to-remove", false)
	if err != nil {
		t.Fatalf("RemoveCommand: %v", err)
	}

	if len(cfg.Commands) != 0 {
		t.Errorf("expected 0 commands after removal, got %d", len(cfg.Commands))
	}
}

func TestApi_RemoveCommand_NotFound(t *testing.T) {
	cfg := NewConfig()

	err := RemoveCommand(cfg, "nonexistent", false)
	if err == nil {
		t.Fatal("expected error for removing nonexistent command")
	}
}

// TestApi_RemoveCommand_CyclicCascadeReturnsError verifies that a cyclic
// hand-built configuration is refused by a cascade removal with a
// defined error and without mutation (BUG-21).
func TestApi_RemoveCommand_CyclicCascadeReturnsError(t *testing.T) {
	cfg := NewConfig()
	cfg.Commands = []Command{
		{Name: "a", Cmd: "echo", DependsOn: []string{"b"}},
		{Name: "b", Cmd: "echo", DependsOn: []string{"a"}},
	}

	err := RemoveCommand(cfg, "a", true)
	if err == nil {
		t.Fatal("expected an error for a cyclic configuration")
	}
	if !strings.Contains(err.Error(), "dependency cycle detected") {
		t.Errorf("expected the cycle error, got %v", err)
	}
	if len(cfg.Commands) != 2 {
		t.Errorf("expected the commands to stay unchanged, got %d", len(cfg.Commands))
	}
}

// TestApi_RemoveCommand_NonCascadeDependentsErrorUnchanged verifies
// that removing a command with direct dependents without cascade returns
// the existing error and leaves the configuration unchanged.
func TestApi_RemoveCommand_NonCascadeDependentsErrorUnchanged(t *testing.T) {
	cfg := NewConfig()
	cfg.Commands = []Command{
		{Name: "a", Cmd: "echo"},
		{Name: "b", Cmd: "echo", DependsOn: []string{"a"}},
	}

	err := RemoveCommand(cfg, "a", false)
	if err == nil {
		t.Fatal("expected an error for a command with dependents")
	}
	if !strings.Contains(err.Error(), "command cannot be removed") {
		t.Errorf("expected the dependents error, got %v", err)
	}
	if len(cfg.Commands) != 2 {
		t.Errorf("expected the commands to stay unchanged, got %d", len(cfg.Commands))
	}
}

// TestApi_RemoveCommand_RefreshesWarnings verifies that a successful
// removal recomputes the warnings: the removed command's warning is gone
// and the unrelated warning remains.
func TestApi_RemoveCommand_RefreshesWarnings(t *testing.T) {
	cfg := NewConfig()
	cfg.Commands = []Command{
		{Name: "a", Cmd: "echo", ShellPath: "/bin/bash"},
		{Name: "b", Cmd: "echo", ShellPath: "/bin/bash"},
	}

	if err := RemoveCommand(cfg, "a", false); err != nil {
		t.Fatalf("RemoveCommand: %v", err)
	}

	if len(cfg.Warnings) != 1 {
		t.Fatalf("expected 1 warning, got %v", cfg.Warnings)
	}
	if !strings.Contains(cfg.Warnings[0], `"b"`) {
		t.Errorf("expected the warning of command b, got %q", cfg.Warnings[0])
	}
	if strings.Contains(cfg.Warnings[0], `"a"`) {
		t.Errorf("expected the removed command's warning to be gone, got %q", cfg.Warnings[0])
	}
}

func TestApi_Runner_Run(t *testing.T) {
	cfg := NewConfig()
	err := AddCommand(cfg, Command{
		Name:   "sleep-1",
		Cmd:    "sleep",
		Args:   StringOrList{"1"},
		Detach: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	runner, _ := NewRunner(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := runner.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}

	pids := runner.GetPIDs()
	if len(pids) != 1 {
		t.Errorf("expected 1 PID, got %d", len(pids))
	}
	if _, ok := pids["sleep-1"]; !ok {
		t.Error("missing PID for sleep-1")
	}
}

func TestApi_Runner_WithDelay(t *testing.T) {
	cfg := NewConfig()
	err := AddCommand(cfg, Command{
		Name:   "first",
		Cmd:    "sleep",
		Args:   StringOrList{"1"},
		Detach: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("AddCommand first: %v", err)
	}

	err = AddCommand(cfg, Command{
		Name:   "second",
		Cmd:    "sleep",
		Args:   StringOrList{"1"},
		Delay:  DelaySeconds{Duration: 500 * time.Millisecond},
		Detach: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("AddCommand second: %v", err)
	}

	runner, _ := NewRunner(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	start := time.Now()
	if err := runner.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
	elapsed := time.Since(start)

	if elapsed < 500*time.Millisecond {
		t.Errorf("expected at least 500ms delay, got %v", elapsed)
	}
}

func TestApi_Runner_ContextCancelled(t *testing.T) {
	cfg := NewConfig()
	err := AddCommand(cfg, Command{
		Name:   "sleep-long",
		Cmd:    "sleep",
		Args:   StringOrList{"100"},
		Detach: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	runner, _ := NewRunner(cfg)
	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		time.Sleep(10 * time.Millisecond)
		cancel()
	}()

	if err := runner.Run(ctx); err == nil {
		t.Fatal("expected error from canceled context")
	}
}

func TestApi_Validate(t *testing.T) {
	cfg := NewConfig()
	if err := Validate(cfg); err != nil {
		t.Fatalf("expected valid empty config, got %v", err)
	}

	err := AddCommand(cfg, Command{Name: "", Cmd: "sleep"})
	if err == nil {
		t.Fatal("expected error for missing command name")
	}
	cfg.Commands = append(cfg.Commands, Command{Name: "", Cmd: "sleep"})
	if err := Validate(cfg); err == nil {
		t.Fatal("expected validation to fail for config with invalid command")
	}
}

func TestApi_Order(t *testing.T) {
	cfg := NewConfig()
	for _, cmd := range []Command{
		{Name: "first", Cmd: "sleep", Args: StringOrList{"1"}},
		{Name: "second", Cmd: "sleep", Args: StringOrList{"1"}, DependsOn: StringOrList{"first"}},
		{Name: "third", Cmd: "sleep", Args: StringOrList{"1"}, DependsOn: StringOrList{"second"}},
	} {
		if err := AddCommand(cfg, cmd); err != nil {
			t.Fatalf("AddCommand: %v", err)
		}
	}

	order, err := Order(cfg)
	if err != nil {
		t.Fatalf("Order: %v", err)
	}
	if len(order) != 3 {
		t.Fatalf("expected 3 ordered commands, got %d", len(order))
	}
	if order[0] != "first" || order[1] != "second" || order[2] != "third" {
		t.Errorf("unexpected order: %v", order)
	}

	cyclic := NewConfig()
	cyclic.Commands = []Command{
		{Name: "a", Cmd: "sleep", DependsOn: StringOrList{"b"}},
		{Name: "b", Cmd: "sleep", DependsOn: StringOrList{"a"}},
	}
	if _, err := Order(cyclic); err == nil {
		t.Fatal("expected error for cyclic dependencies")
	}
}

// TestApi_Runner_StopAndStopAll verifies that a consumer of the public API
// can stop the processes it started, and that a command that is not tracked
// is reported as an error so that it can tell "stopped" from "never
// tracked".
func TestApi_Runner_StopAndStopAll(t *testing.T) {
	tmpDir := t.TempDir()
	pidFile := filepath.Join(tmpDir, "pids.json")

	cfg := NewConfig()
	if err := AddCommand(cfg, Command{
		Name:   "sleeper",
		Cmd:    "sleep",
		Args:   StringOrList{"100"},
		Detach: boolPtr(true),
	}); err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	var logs bytes.Buffer
	runner, _ := NewRunner(cfg, WithPIDStore(pidFile), WithLogger(logger.New(logger.WithWriter(&logs))))
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := runner.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}

	pids := runner.GetPIDs()
	pid, ok := pids["sleeper"]
	if !ok {
		t.Fatal("missing PID for sleeper")
	}

	// A command that is not tracked is an error for the library, even
	// though the CLI reports it as a warning.
	if err := runner.Stop(ctx, "unknown"); err == nil {
		t.Error("expected an error for a command that is not tracked")
	}

	if err := runner.Stop(ctx, "sleeper"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if launcher.IsProcessRunning(pid) {
		t.Error("the stopped process is still running")
	}

	// The entry is gone, so stopping it again reports that it is not
	// tracked anymore.
	if err := runner.Stop(ctx, "sleeper"); err == nil {
		t.Error("expected an error when stopping an already stopped command")
	}

	// Stopping everything with nothing tracked ends successfully.
	if err := runner.StopAll(ctx); err != nil {
		t.Errorf("StopAll: %v", err)
	}
}

func TestApi_Runner_WithWriter(t *testing.T) {
	cfg := NewConfig()
	err := AddCommand(cfg, Command{
		Name:   "sleep-1",
		Cmd:    "sleep",
		Args:   StringOrList{"0.1"},
		Detach: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	var buf bytes.Buffer
	runner, _ := NewRunner(cfg, WithWriter(&buf))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := runner.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}

	got := buf.String()
	if !strings.Contains(got, "sleep-1") {
		t.Errorf("expected logs to mention the command, got %q", got)
	}
}

func TestApi_Runner_DefaultLoggerDiscards(t *testing.T) {
	cfg := NewConfig()
	err := AddCommand(cfg, Command{
		Name:   "sleep-1",
		Cmd:    "sleep",
		Args:   StringOrList{"0.1"},
		Detach: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	runner, _ := NewRunner(cfg)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := runner.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestApi_Runner_Callbacks(t *testing.T) {
	cfg := NewConfig()
	for _, name := range []string{"first", "second"} {
		if err := AddCommand(cfg, Command{
			Name:   name,
			Cmd:    "sh",
			Args:   StringOrList{"-c", "exit 0"},
			Detach: boolPtr(false),
		}); err != nil {
			t.Fatalf("AddCommand: %v", err)
		}
	}

	var mutex sync.Mutex
	var started, stopped []string
	runner, _ := NewRunner(cfg,
		WithStartCallback(func(name string) {
			mutex.Lock()
			started = append(started, name)
			mutex.Unlock()
		}),
		WithStopCallback(func(name string) {
			mutex.Lock()
			stopped = append(stopped, name)
			mutex.Unlock()
		}),
	)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := runner.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}

	mutex.Lock()
	defer mutex.Unlock()
	if len(started) != 2 || len(stopped) != 2 {
		t.Fatalf("expected 2 start and 2 stop events, got %d and %d", len(started), len(stopped))
	}
	for _, name := range []string{"first", "second"} {
		if !containsString(started, name) {
			t.Errorf("missing start event for %q, got %v", name, started)
		}
		if !containsString(stopped, name) {
			t.Errorf("missing stop event for %q, got %v", name, stopped)
		}
	}
}

func TestApi_Runner_ConfigCopy(t *testing.T) {
	cfg := NewConfig()
	err := AddCommand(cfg, Command{
		Name:   "sleep-1",
		Cmd:    "sleep",
		Args:   StringOrList{"0.1"},
		Detach: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	runner, _ := NewRunner(cfg)

	// Changes to the caller's configuration after NewRunner must not affect
	// the runner.
	if err := AddCommand(cfg, Command{
		Name:   "sleep-2",
		Cmd:    "sleep",
		Args:   StringOrList{"1"},
		Detach: boolPtr(false),
	}); err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := runner.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}

	pids := runner.GetPIDs()
	if len(pids) != 1 {
		t.Errorf("expected 1 PID, got %d", len(pids))
	}
	if _, ok := pids["sleep-1"]; !ok {
		t.Error("missing PID for sleep-1")
	}
	if _, ok := pids["sleep-2"]; ok {
		t.Error("unexpected PID for sleep-2")
	}
}

func TestApi_LoadConfigRaw_KeepsPlaceholders(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	yamlContent := `
commands:
  - name: "server"
    cmd: "my-server"
    args: ["--port", "${APP_PORT}"]
    env:
      TOKEN: "${APP_TOKEN}"
`
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	t.Setenv("APP_PORT", "8080")
	t.Setenv("APP_TOKEN", "secret")

	// The raw load keeps the placeholders of the file, so that editing and
	// saving the config does not bake the values of the current environment
	// into it.
	cfg, err := LoadConfigRaw(configPath)
	if err != nil {
		t.Fatalf("LoadConfigRaw: %v", err)
	}
	if got := cfg.Commands[0].Args[1]; got != "${APP_PORT}" {
		t.Errorf("arg: got %q, want %q", got, "${APP_PORT}")
	}
	if got := cfg.Commands[0].Env["TOKEN"]; got != "${APP_TOKEN}" {
		t.Errorf("env: got %q, want %q", got, "${APP_TOKEN}")
	}

	if addErr := AddCommand(cfg, Command{
		Name:   "worker",
		Cmd:    "my-worker",
		Detach: boolPtr(true),
	}); addErr != nil {
		t.Fatalf("AddCommand: %v", addErr)
	}

	if saveErr := SaveConfig(cfg, configPath); saveErr != nil {
		t.Fatalf("SaveConfig: %v", saveErr)
	}

	saved, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	if !strings.Contains(string(saved), "${APP_PORT}") || !strings.Contains(string(saved), "${APP_TOKEN}") {
		t.Errorf("the placeholders were replaced in the saved config:\n%s", saved)
	}
}

func TestApi_CommandWithHealthCheck(t *testing.T) {
	cfg := NewConfig()

	err := AddCommand(cfg, Command{
		Name:   "database",
		Cmd:    "postgres",
		Detach: boolPtr(true),
		HealthCheck: &HealthCheck{
			Command:  StringOrList{"pg_isready", "-h", "localhost"},
			Interval: DelaySeconds{Duration: 500 * time.Millisecond},
			Timeout:  TimeoutSeconds{Duration: 5 * time.Second},
		},
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	healthCheck := cfg.Commands[0].HealthCheck
	if healthCheck == nil {
		t.Fatal("missing health check")
	}
	if len(healthCheck.Command) != 3 || healthCheck.Command[0] != "pg_isready" {
		t.Errorf("health check command: got %v", healthCheck.Command)
	}
	if healthCheck.Interval.Duration != 500*time.Millisecond {
		t.Errorf("health check interval: got %v", healthCheck.Interval.Duration)
	}
	if healthCheck.Timeout.Duration != 5*time.Second {
		t.Errorf("health check timeout: got %v", healthCheck.Timeout.Duration)
	}
}

func boolPtr(b bool) *bool {
	return &b
}

func containsString(haystack []string, needle string) bool {
	for _, item := range haystack {
		if item == needle {
			return true
		}
	}

	return false
}

// TestApi_Runner_StopUnverified verifies that a tracked process whose
// identity cannot be verified is left untouched by Stop and is signaled only
// when the caller asks for it explicitly, so the library never kills a
// process it cannot prove it started.
func TestApi_Runner_StopUnverified(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	pidFile := filepath.Join(t.TempDir(), "pids.json")

	cmd := exec.CommandContext(context.Background(), "sleep", "100")
	// The process becomes its own process group leader, so that the
	// group signal of a stop with the unverified override reaches it.
	setProcessGroupLeader(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	// An entry written by an older version of the tool: it carries no start
	// time, so the identity of the process cannot be confirmed.
	content := fmt.Sprintf(`{"legacy":%d}`, cmd.Process.Pid)
	if err := os.WriteFile(pidFile, []byte(content), 0o644); err != nil {
		t.Fatalf("write pid store: %v", err)
	}

	var logs bytes.Buffer
	runner, _ := NewRunner(NewConfig(),
		WithPIDStore(pidFile),
		WithLogger(logger.New(logger.WithWriter(&logs))),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := runner.Stop(ctx, "legacy"); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if !launcher.IsProcessRunning(cmd.Process.Pid) {
		t.Fatal("Stop signaled a process whose identity cannot be verified")
	}
	if !strings.Contains(logs.String(), "cannot verify the process identity") {
		t.Errorf("expected a warning about the unverified identity, got %q", logs.String())
	}

	if err := runner.StopUnverified(ctx, "legacy"); err != nil {
		t.Fatalf("StopUnverified: %v", err)
	}
	if launcher.IsProcessRunning(cmd.Process.Pid) {
		t.Error("StopUnverified did not stop the process")
	}
	if !strings.Contains(logs.String(), "cannot be verified, stopping it anyway") {
		t.Errorf("expected a loud warning before the signal, got %q", logs.String())
	}
}

// TestApiTypedRefusalReExports verifies that the typed launch refusal and
// its sentinel are re-exported from the api package.
func TestApiTypedRefusalReExports(t *testing.T) {
	if !errors.Is(ErrCommandsAlreadyRunning, launcher.ErrCommandsAlreadyRunning) {
		t.Error("ErrCommandsAlreadyRunning must alias the launcher sentinel")
	}

	refusal := &RunningCommandsError{Names: []string{"cmd"}}
	if !errors.Is(refusal, ErrCommandsAlreadyRunning) {
		t.Error("the refusal must wrap the ErrCommandsAlreadyRunning sentinel")
	}

	var target *RunningCommandsError
	if !errors.As(refusal, &target) {
		t.Fatalf("expected *RunningCommandsError, got %T", refusal)
	}
}

// waitForRunnerPID waits for the first run of the runner to record the
// PID of its command and returns it.
func waitForRunnerPID(t *testing.T, runner *Runner) int {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if pids := runner.GetPIDs(); len(pids) > 0 {
			return pids["sleeper"]
		}
		time.Sleep(5 * time.Millisecond)
	}

	t.Fatal("the first run did not record the PID of its command")

	return 0
}

// requireConcurrentLaunchRefusal verifies that err is the typed launch
// refusal of the shared guard.
func requireConcurrentLaunchRefusal(t *testing.T, err error) {
	t.Helper()

	var target *RunningCommandsError
	if !errors.As(err, &target) {
		t.Fatalf("expected *RunningCommandsError, got %T", err)
	}
	if !errors.Is(err, ErrCommandsAlreadyRunning) {
		t.Errorf("expected the ErrCommandsAlreadyRunning sentinel, got %v", err)
	}
}

// TestRunnerRun_ConcurrentSameStoreAtMostOneSucceeds verifies that two
// concurrent Runner.Run calls on the same store path produce at most one
// successful launch: the second is refused with the typed launch refusal,
// and the PID store entries are not overwritten.
func TestRunnerRun_ConcurrentSameStoreAtMostOneSucceeds(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	yamlContent := `
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["30"]
    detach: true
`
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	pidFile := filepath.Join(tmpDir, "pids.json")
	runner, _ := NewRunner(cfg, WithPIDStore(pidFile))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- runner.Run(ctx)
	}()

	// Wait for the first run to record the PID of its command.
	firstPID := waitForRunnerPID(t, runner)

	// A second runner with the same store is refused by the shared guard.
	second, _ := NewRunner(cfg, WithPIDStore(pidFile))
	secondErr := second.Run(ctx)
	if secondErr == nil {
		t.Fatal("expected the second run to be refused")
	}
	requireConcurrentLaunchRefusal(t, secondErr)

	// The first launch's PID must not be overwritten.
	pids := runner.GetPIDs()
	if pid, ok := pids["sleeper"]; !ok || pid != firstPID {
		t.Errorf("the PID of the first launch was overwritten: expected %d, got %v", firstPID, pid)
	}

	// Clean up the launched process.
	if launcher.IsProcessRunning(firstPID) {
		killTestProcessForTest(firstPID)
	}
}

// TestNewRunner_ExpandsRawEnvOnceAndDoesNotMutateCaller verifies that
// NewRunner expands a raw (LoadConfigRaw-like) configuration exactly
// once on its copy, and that the caller's configuration is not
// mutated (T033).
func TestNewRunner_ExpandsRawEnvOnceAndDoesNotMutateCaller(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the test uses the POSIX shell")
	}

	t.Setenv("LM_API_TEST_VAR", "expanded-value")

	cfg := NewConfig()
	err := AddCommand(cfg, Command{
		Name:   "check",
		Cmd:    "sh",
		Args:   StringOrList{"-c", "test \"$GREETING\" = expanded-value"},
		Env:    map[string]string{"GREETING": "${LM_API_TEST_VAR}"},
		Detach: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	runner, _ := NewRunner(cfg)

	// The caller config is not mutated: the placeholder is still raw.
	if got := cfg.Commands[0].Env["GREETING"]; got != "${LM_API_TEST_VAR}" {
		t.Errorf("caller env: got %q, want the raw placeholder", got)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// The runner's copy was expanded once, so the command sees the
	// expanded value and passes.
	if err := runner.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

// TestNewRunner_AppliesDefaults verifies that NewRunner applies the
// defaults: detach defaults to true, so the run returns while the
// command is still running (T033).
func TestNewRunner_AppliesDefaults(t *testing.T) {
	cfg := NewConfig()
	err := AddCommand(cfg, Command{
		Name: "sleeper",
		Cmd:  "sleep",
		Args: StringOrList{"5"},
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	runner, _ := NewRunner(cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	// Detach defaults to true, so the run must not wait for the
	// five second command.
	if err := runner.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}

	pids := runner.GetPIDs()
	if len(pids) != 1 {
		t.Fatalf("expected 1 PID, got %v", pids)
	}
	if _, ok := pids["sleeper"]; !ok {
		t.Errorf("missing PID for sleeper: %v", pids)
	}
}

// TestNewRunner_ExpansionErrorReturnedFromRun verifies that a
// configuration with a failing expansion produces a prepareErr that
// Run returns before launching anything (T033).
func TestNewRunner_ExpansionErrorReturnedFromRun(t *testing.T) {
	cfg := NewConfig()
	err := AddCommand(cfg, Command{
		Name:   "bad",
		Cmd:    "true",
		Args:   StringOrList{"${LM_API_TEST_MISSING_VAR:?required variable}"},
		Detach: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	runner, _ := NewRunner(cfg)

	// The caller config is not mutated.
	if got := cfg.Commands[0].Args[0]; got != "${LM_API_TEST_MISSING_VAR:?required variable}" {
		t.Errorf("caller arg: got %q, want the raw placeholder", got)
	}

	if err := runner.Run(context.Background()); err == nil {
		t.Fatal("expected the preparation error")
	}
}

// TestNewRunner_LoadConfigResultNotDoubleExpanded verifies that a
// configuration from LoadConfig (already expanded and marked resolved)
// is not expanded again by NewRunner, and that the caller's config is
// not mutated (T033).
func TestNewRunner_LoadConfigResultNotDoubleExpanded(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")

	yamlContent := `
commands:
  - name: "check"
    cmd: "sh"
    args: ["-c", "test \"$GREETING\" = expanded-value"]
    env:
      GREETING: "${LM_API_TEST_VAR}"
`
	t.Setenv("LM_API_TEST_VAR", "expanded-value")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := LoadConfig(configPath)
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if got := cfg.Commands[0].Env["GREETING"]; got != "expanded-value" {
		t.Fatalf("LoadConfig env: got %q, want %q", got, "expanded-value")
	}

	runner, _ := NewRunner(cfg)

	// The caller config is not mutated.
	if got := cfg.Commands[0].Env["GREETING"]; got != "expanded-value" {
		t.Errorf("caller env: got %q, want %q", got, "expanded-value")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := runner.Run(ctx); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

// TestNewRunner_HealthCheckTimeoutDefault verifies that a programmatic
// configuration whose HealthCheck leaves Timeout at zero receives the
// default 10 s health check timeout from PrepareForRun, so a hanging
// probe is bounded instead of probing forever (BUG-16, T064, FR-022).
// The default is asserted on the prepared configuration, so the test does
// not have to wait out the 10 s timeout.
func TestNewRunner_HealthCheckTimeoutDefault(t *testing.T) {
	cfg := NewConfig()
	err := AddCommand(cfg, Command{
		Name:   "db",
		Cmd:    "sh",
		Args:   StringOrList{"-c", "exit 0"},
		Detach: boolPtr(true),
		HealthCheck: &HealthCheck{
			Command: StringOrList{"sleep", "100"},
			// Timeout stays at zero on purpose: PrepareForRun must
			// apply the default 10 s health check timeout (BUG-16).
			Timeout: TimeoutSeconds{},
		},
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	runner, _ := NewRunner(cfg, WithPIDStore(filepath.Join(t.TempDir(), "pids.json")))
	if runner.launcher == nil {
		t.Fatal("missing launcher on the runner")
	}
	prepared := runner.launcher.Config()
	if prepared == nil {
		t.Fatal("missing prepared configuration on the launcher")
	}
	if len(prepared.Commands) != 1 {
		t.Fatalf("prepared commands: got %d, want 1", len(prepared.Commands))
	}
	healthCheck := prepared.Commands[0].HealthCheck
	if healthCheck == nil {
		t.Fatal("missing health check in the prepared configuration")
	}
	if healthCheck.Timeout.Duration != 10*time.Second {
		t.Errorf("health check timeout: got %v, want 10s", healthCheck.Timeout.Duration)
	}
}

// TestNewRunner_HealthCheckTimeoutBoundsRun verifies end to end that a
// hanging health check probe is bounded by its timeout: Run returns the
// health check timeout error instead of probing until the caller context
// expires (BUG-16, FR-022). It uses a short explicit timeout, so the test
// stays fast.
func TestNewRunner_HealthCheckTimeoutBoundsRun(t *testing.T) {
	tmpDir := t.TempDir()
	pidFile := filepath.Join(tmpDir, "pids.json")

	cfg := NewConfig()
	err := AddCommand(cfg, Command{
		Name:   "db",
		Cmd:    "sh",
		Args:   StringOrList{"-c", "exit 0"},
		Detach: boolPtr(true),
		HealthCheck: &HealthCheck{
			Command: StringOrList{"sleep", "100"},
			Timeout: TimeoutSeconds{Duration: 200 * time.Millisecond},
		},
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	runner, _ := NewRunner(cfg, WithPIDStore(pidFile))

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	start := time.Now()
	err = runner.Run(ctx)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected the health check timeout error")
	}
	if !strings.Contains(err.Error(), "health check timeout") {
		t.Errorf("expected the health check timeout error, got %v", err)
	}
	// The configured timeout must bound the hanging probe: without the
	// bound the probing loop would never end and only stop when the
	// caller context expires (30 s here).
	if elapsed > 5*time.Second {
		t.Errorf("the health check timeout was not enforced, the run took %v", elapsed)
	}

	// Clean up the tracked detached process.
	stopCtx, stopCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer stopCancel()
	if stopErr := runner.StopAll(stopCtx); stopErr != nil {
		t.Errorf("StopAll cleanup: %v", stopErr)
	}
}

// TestNewRunner_NilConfig verifies that a nil configuration is rejected at
// creation with a clear error and a nil runner, with no panic.
func TestNewRunner_NilConfig(t *testing.T) {
	cases := []struct {
		name string
		opts []RunnerOption
	}{
		{name: "no options"},
		{name: "with logger", opts: []RunnerOption{WithLogger(slog.New(slog.DiscardHandler))}},
		{name: "with PID store", opts: []RunnerOption{WithPIDStore(filepath.Join(t.TempDir(), "pids.json"))}},
		{name: "with callbacks", opts: []RunnerOption{
			WithStartCallback(func(string) {}),
			WithStopCallback(func(string) {}),
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runner, err := NewRunner(nil, tc.opts...)

			if err == nil {
				t.Fatal("expected an error for a nil configuration, got nil")
			}
			if !strings.Contains(err.Error(), "nil") {
				t.Errorf("error should mention the nil configuration, got: %v", err)
			}
			if runner != nil {
				t.Errorf("expected a nil runner, got %+v", runner)
			}
		})
	}
}
