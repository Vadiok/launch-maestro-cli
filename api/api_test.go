package api

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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

	runner := NewRunner(cfg)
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

	runner := NewRunner(cfg)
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

	runner := NewRunner(cfg)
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
	runner := NewRunner(cfg, WithPIDStore(pidFile), WithLogger(logger.New(logger.WithWriter(&logs))))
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
		Args:   StringOrList{"1"},
		Detach: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	var buf bytes.Buffer
	runner := NewRunner(cfg, WithWriter(&buf))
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
		Args:   StringOrList{"1"},
		Detach: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	runner := NewRunner(cfg)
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
	runner := NewRunner(cfg,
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
		Args:   StringOrList{"1"},
		Detach: boolPtr(false),
	})
	if err != nil {
		t.Fatalf("AddCommand: %v", err)
	}

	runner := NewRunner(cfg)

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
	runner := NewRunner(NewConfig(),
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
