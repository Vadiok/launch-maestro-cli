package api

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/config"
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
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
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

	if err := SaveConfig(cfg, configPath); err != nil {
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

	err = RemoveCommand(cfg, "to-remove")
	if err != nil {
		t.Fatalf("RemoveCommand: %v", err)
	}

	if len(cfg.Commands) != 0 {
		t.Errorf("expected 0 commands after removal, got %d", len(cfg.Commands))
	}
}

func TestApi_RemoveCommand_NotFound(t *testing.T) {
	cfg := NewConfig()

	err := RemoveCommand(cfg, "nonexistent")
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
		t.Fatal("expected error from cancelled context")
	}
}

func boolPtr(b bool) *bool {
	return &b
}
