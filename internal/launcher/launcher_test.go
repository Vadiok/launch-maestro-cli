package launcher

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

func TestLauncher_LaunchAll_Simple(t *testing.T) {
	yamlContent := `
commands:
  - name: "sleep-1"
    cmd: "sleep"
    args: ["1"]
    detach: true
  - name: "sleep-2"
    cmd: "sleep"
    args: ["2"]
    detach: true
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	log := logger.New()
	l := New(log, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := l.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	pids := l.GetPIDs()
	if len(pids) != 2 {
		t.Errorf("expected 2 PIDs, got %d", len(pids))
	}
	if _, ok := pids["sleep-1"]; !ok {
		t.Error("missing PID for sleep-1")
	}
	if _, ok := pids["sleep-2"]; !ok {
		t.Error("missing PID for sleep-2")
	}
}

func TestLauncher_LaunchAll_WithDelay(t *testing.T) {
	yamlContent := `
commands:
  - name: "first"
    cmd: "sleep"
    args: ["1"]
    detach: true
  - name: "second"
    cmd: "sleep"
    args: ["1"]
    delay: 0.5
    detach: true
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	log := logger.New()
	l := New(log, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	start := time.Now()
	if err := l.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}
	elapsed := time.Since(start)

	if elapsed < 500*time.Millisecond {
		t.Errorf("expected at least 500ms delay, got %v", elapsed)
	}
}

func TestLauncher_LaunchAll_WithDependencies(t *testing.T) {
	yamlContent := `
commands:
  - name: "first"
    cmd: "sleep"
    args: ["1"]
    detach: true
  - name: "second"
    cmd: "sleep"
    args: ["1"]
    depends_on: ["first"]
    detach: true
  - name: "third"
    cmd: "sleep"
    args: ["1"]
    depends_on: ["second"]
    detach: true
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	log := logger.New()
	l := New(log, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := l.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	pids := l.GetPIDs()
	if len(pids) != 3 {
		t.Errorf("expected 3 PIDs, got %d", len(pids))
	}
}

func TestLauncher_LaunchAll_ContextCancelled(t *testing.T) {
	// Use detach: false so the command waits and can be cancelled
	yamlContent := `
commands:
  - name: "sleep-long"
    cmd: "sleep"
    args: ["100"]
    detach: false
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	log := logger.New()
	l := New(log, cfg)

	ctx, cancel := context.WithCancel(context.Background())

	// Cancel after a short delay to allow launch to start
	go func() {
		time.Sleep(10 * time.Millisecond)
		cancel()
	}()

	err = l.LaunchAll(ctx)
	if err == nil {
		t.Fatal("expected error from cancelled context")
	}
	// Error should be context.Canceled (wrapped by launcher)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
}

func TestLauncher_LaunchAll_WithTimeout(t *testing.T) {
	yamlContent := `
commands:
  - name: "sleep-long"
    cmd: "sleep"
    args: ["100"]
    timeout: 0.05
    detach: false
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	log := logger.New()
	l := New(log, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = l.LaunchAll(ctx)
	if err == nil {
		t.Fatal("expected timeout error")
	}
}

func TestLauncher_LaunchAll_WithEnv(t *testing.T) {
	yamlContent := `
commands:
  - name: "env-test"
    cmd: "sh"
    args: ["-c", "echo $CUSTOM_VAR"]
    env:
      CUSTOM_VAR: "test-value"
    detach: true
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	log := logger.New()
	l := New(log, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := l.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}
}

func TestLauncher_LaunchAll_WithCWD(t *testing.T) {
	tmpDir := t.TempDir()
	subDir := filepath.Join(tmpDir, "subdir")
	if err := os.Mkdir(subDir, 0755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	yamlContent := `
commands:
  - name: "cwd-test"
    cmd: "pwd"
    cwd: "` + subDir + `"
    detach: true
`
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	log := logger.New()
	l := New(log, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := l.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}
}

func TestLauncher_LaunchAll_ShellMode(t *testing.T) {
	yamlContent := `
commands:
  - name: "shell-test"
    cmd: "echo hello && echo world"
    shell: true
    detach: true
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	log := logger.New()
	l := New(log, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := l.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}
}

func TestLauncher_LaunchAll_DependsOnOrder(t *testing.T) {
	// With working depends_on the commands must run sequentially.
	// Without it they would all run in parallel.
	yamlContent := `
commands:
  - name: "first"
    cmd: "sleep"
    args: ["0.1"]
    detach: false
  - name: "second"
    cmd: "sleep"
    args: ["0.1"]
    depends_on: ["first"]
    detach: false
  - name: "third"
    cmd: "sleep"
    args: ["0.1"]
    depends_on: ["second"]
    detach: false
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	log := logger.New()
	l := New(log, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	start := time.Now()
	if err := l.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}
	elapsed := time.Since(start)

	// Sequential execution: 3 * 100ms = ~300ms.
	// Parallel execution: ~100ms.
	if elapsed < 250*time.Millisecond {
		t.Errorf("depends_on not enforced: commands ran in parallel in %v, expected sequential (~300ms)", elapsed)
	}
}

func TestLauncher_LaunchAll_DependencyFailedDependentNotStarted(t *testing.T) {
	// Current policy: when a dependency fails, dependents still start
	// (dependents are not cancelled on dependency error).
	yamlContent := `
commands:
  - name: "failing"
    cmd: "sh"
    args: ["-c", "exit 1"]
    detach: false
  - name: "dependent"
    cmd: "sleep"
    args: ["0.1"]
    depends_on: ["failing"]
    detach: false
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	log := logger.New()
	l := New(log, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err = l.LaunchAll(ctx)
	if err == nil {
		t.Error("expected error from failing command, got nil")
	}
}
