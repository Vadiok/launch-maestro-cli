package launcher

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

// launchTestFixture writes the given YAML configuration to a temporary file,
// loads it and returns a launcher ready to run it together with a canceling
// context. The caller must defer the cancel function.
func launchTestFixture(t *testing.T, yamlContent string, opts ...Option) (*Launcher, context.Context, context.CancelFunc) {
	t.Helper()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)

	return New(logger.New(), cfg, opts...), ctx, cancel
}

// TestEnvKeyPolicyFor_Windows verifies that the Windows policy normalizes
// environment keys to uppercase, because Windows environment keys are
// case-insensitive (BUG-09, T070).
func TestEnvKeyPolicyFor_Windows(t *testing.T) {
	policy := envKeyPolicyFor("windows")

	if policy.normalize("path") != "PATH" {
		t.Errorf("Windows policy should normalize to uppercase, got %q", policy.normalize("path"))
	}
	if policy.normalize("Path") != "PATH" {
		t.Errorf("Windows policy should normalize to uppercase, got %q", policy.normalize("Path"))
	}
}

// TestEnvKeyPolicyFor_Unix verifies that the Unix policy keeps keys as-is,
// because Unix environment keys are case-sensitive (BUG-09, T070).
func TestEnvKeyPolicyFor_Unix(t *testing.T) {
	policy := envKeyPolicyFor("linux")

	if policy.normalize("path") != "path" {
		t.Errorf("Unix policy should be the identity, got %q", policy.normalize("path"))
	}
	if policy.normalize("Path") != "Path" {
		t.Errorf("Unix policy should be the identity, got %q", policy.normalize("Path"))
	}
}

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
	launch, ctx, cancel := launchTestFixture(t, yamlContent)
	defer cancel()

	if err := launch.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	pids := launch.GetPIDs()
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
	launch, ctx, cancel := launchTestFixture(t, yamlContent)
	defer cancel()

	start := time.Now()
	if err := launch.LaunchAll(ctx); err != nil {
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
	launch, ctx, cancel := launchTestFixture(t, yamlContent)
	defer cancel()

	if err := launch.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	pids := launch.GetPIDs()
	if len(pids) != 3 {
		t.Errorf("expected 3 PIDs, got %d", len(pids))
	}
}

func TestLauncher_LaunchAll_ContextCancelled(t *testing.T) {
	// Use detach: false so the command waits and can be canceled
	yamlContent := `
commands:
  - name: "sleep-long"
    cmd: "sleep"
    args: ["100"]
    detach: false
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	launch := New(logger.New(), cfg)

	ctx, cancel := context.WithCancel(context.Background())

	// Cancel after a short delay to allow launch to start
	go func() {
		time.Sleep(10 * time.Millisecond)
		cancel()
	}()

	err = launch.LaunchAll(ctx)
	if err == nil {
		t.Fatal("expected error from canceled context")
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
	launch, ctx, cancel := launchTestFixture(t, yamlContent)
	defer cancel()

	if err := launch.LaunchAll(ctx); err == nil {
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
	launch, ctx, cancel := launchTestFixture(t, yamlContent)
	defer cancel()

	if err := launch.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}
}

func TestLauncher_LaunchAll_WithCWD(t *testing.T) {
	tmpDir := t.TempDir()
	subDir := filepath.Join(tmpDir, "subdir")
	if err := os.Mkdir(subDir, 0o755); err != nil {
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
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	launch := New(logger.New(), cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := launch.LaunchAll(ctx); err != nil {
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
	launch, ctx, cancel := launchTestFixture(t, yamlContent)
	defer cancel()

	if err := launch.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}
}

func TestLauncher_LaunchAll_ShellModeQuotesArgs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell quoting test uses a POSIX shell")
	}

	// The argument contains a space, so it must reach printf as a single
	// word. Without quoting printf would receive two words and print only
	// the first one.
	outFile := filepath.Join(t.TempDir(), "out.txt")
	yamlContent := `
commands:
  - name: "shell-test"
    cmd: "printf '%s' > ` + outFile + `"
    args: ["hello world"]
    shell: true
    detach: false
`
	launch, ctx, cancel := launchTestFixture(t, yamlContent)
	defer cancel()

	if err := launch.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	content, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if string(content) != "hello world" {
		t.Errorf("output: got %q, want %q", content, "hello world")
	}
}

func TestLauncher_LaunchAll_WithHealthCheck(t *testing.T) {
	// The health check probe is not ready immediately, so the dependent
	// command must wait for the probe to pass before it is launched.
	yamlContent := `
commands:
  - name: "db"
    cmd: "sh"
    args: ["-c", "exit 0"]
    detach: true
    health_check:
      command: ["sh", "-c", "sleep 0.2 && exit 0"]
      interval: 0.05
      timeout: 2
  - name: "migrations"
    cmd: "sh"
    args: ["-c", "exit 0"]
    depends_on: ["db"]
    detach: true
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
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

	start := time.Now()
	if err := launch.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}
	elapsed := time.Since(start)

	if elapsed < 200*time.Millisecond {
		t.Errorf("dependent started before health check passed: %v", elapsed)
	}

	pids := launch.GetPIDs()
	if len(pids) != 2 {
		t.Errorf("expected 2 PIDs, got %d", len(pids))
	}
	if _, ok := pids["migrations"]; !ok {
		t.Error("dependent was not started after health check passed")
	}
}

func TestLauncher_LaunchAll_HealthCheckFails(t *testing.T) {
	yamlContent := `
commands:
  - name: "db"
    cmd: "sh"
    args: ["-c", "exit 0"]
    detach: true
    health_check:
      command: ["sh", "-c", "exit 1"]
      interval: 0.05
      timeout: 0.3
  - name: "migrations"
    cmd: "sleep"
    args: ["100"]
    depends_on: ["db"]
    detach: false
`
	launch, ctx, cancel := launchTestFixture(t, yamlContent)
	defer cancel()

	err := launch.LaunchAll(ctx)
	if err == nil {
		t.Fatal("expected health check failure error")
	}
	if !strings.Contains(err.Error(), "health check") {
		t.Errorf("expected health check error, got %v", err)
	}

	pids := launch.GetPIDs()
	if _, ok := pids["migrations"]; ok {
		t.Error("dependent started although health check failed")
	}
	if _, ok := pids["db"]; !ok {
		t.Error("missing PID for db")
	}
}

func TestLauncher_LaunchAll_HealthCheckProbeTimeout(t *testing.T) {
	// The probe never finishes, so only the timeout of the health check can
	// stop it: a hanging probe must not block the health check forever.
	yamlContent := `
commands:
  - name: "db"
    cmd: "sh"
    args: ["-c", "exit 0"]
    detach: true
    health_check:
      command: ["sleep", "100"]
      interval: 0.05
      timeout: 0.5
`
	launch, ctx, cancel := launchTestFixture(t, yamlContent)
	defer cancel()

	start := time.Now()
	err := launch.LaunchAll(ctx)
	elapsed := time.Since(start)

	if err == nil {
		t.Fatal("expected health check timeout error")
	}
	if !strings.Contains(err.Error(), "health check") {
		t.Errorf("expected health check error, got %v", err)
	}
	if elapsed > 5*time.Second {
		t.Errorf("health check timeout was not enforced, the probe blocked for %v", elapsed)
	}
}

func TestLauncher_LaunchAll_TimeoutKillsStubbornCommand(t *testing.T) {
	// The command ignores SIGTERM, so it must be killed when the timeout
	// expires.
	yamlContent := `
commands:
  - name: "stubborn"
    cmd: "sh"
    args: ["-c", "trap '' TERM; while :; do sleep 0.05; done"]
    timeout: 0.2
    detach: false
`
	launch, ctx, cancel := launchTestFixture(t, yamlContent, WithCommandTerminationGrace(200*time.Millisecond))
	defer cancel()

	err := launch.LaunchAll(ctx)
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if !strings.Contains(err.Error(), "timeout") {
		t.Errorf("expected timeout error, got %v", err)
	}

	pid, ok := launch.GetPIDs()["stubborn"]
	if !ok {
		t.Fatal("missing PID for stubborn")
	}
	if !processGone(pid) {
		t.Errorf("process %d survived the timeout", pid)
	}
}

func TestLauncher_RunningProcesses(t *testing.T) {
	launch, pid, _ := startSleeper(t)

	if pid <= 0 {
		t.Fatalf("expected a valid PID, got %d", pid)
	}

	running := launch.RunningProcesses()
	if len(running) != 1 || running[0] != "sleeper" {
		t.Errorf("expected [sleeper], got %v", running)
	}

	ctxStop, cancelStop := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelStop()

	if _, err := launch.Stop(ctxStop, "sleeper", StopOptions{}); err != nil {
		t.Fatalf("Stop: %v", err)
	}
}

func TestLauncher_LaunchAll_NullPIDStore(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	yamlContent := `
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    detach: true
`
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	// A store that holds the JSON value null must not stop the launch.
	pidFile := filepath.Join(tmpDir, "pids.json")
	if err := os.WriteFile(pidFile, []byte("null"), 0o644); err != nil {
		t.Fatalf("write pid store: %v", err)
	}

	launch := New(logger.New(), cfg, WithPIDStore(pidFile))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := launch.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	pids := launch.GetPIDs()
	pid, ok := pids["sleeper"]
	if !ok {
		t.Fatal("missing PID for sleeper")
	}

	defer stopTrackedProcesses(t, pidFile)

	// The store must be usable again once the process was recorded.
	reloaded := NewPIDStore(pidFile, logger.New())
	if err := reloaded.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(reloaded.All()) != 1 {
		t.Errorf("expected the store to hold the recorded process, got %d entries", len(reloaded.All()))
	}

	ctxStop, cancelStop := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelStop()

	if _, err := reloaded.Stop(ctxStop, "sleeper", StopOptions{}); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	assertProcessStopped(t, pid)
}

// stopTrackedProcesses stops the processes tracked in the store at path, so
// that they do not outlive the test.
func stopTrackedProcesses(t *testing.T, path string) {
	t.Helper()

	store := NewPIDStore(path, logger.New())
	if err := store.Load(); err != nil {
		return
	}
	if _, err := store.StopAll(context.Background(), StopOptions{}); err != nil {
		t.Logf("cleanup of the tracked processes: %v", err)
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
	launch, ctx, cancel := launchTestFixture(t, yamlContent)
	defer cancel()

	start := time.Now()
	if err := launch.LaunchAll(ctx); err != nil {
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
	// Fail-fast policy: when a dependency fails, its dependents are skipped
	// instead of being started.
	yamlContent := `
commands:
  - name: "failing"
    cmd: "sh"
    args: ["-c", "exit 1"]
    detach: false
  - name: "dependent"
    cmd: "sleep"
    args: ["100"]
    depends_on: ["failing"]
    detach: false
`
	launch, ctx, cancel := launchTestFixture(t, yamlContent)
	defer cancel()

	start := time.Now()
	if err := launch.LaunchAll(ctx); err == nil {
		t.Error("expected error from failing command, got nil")
	}
	elapsed := time.Since(start)

	if elapsed >= 5*time.Second {
		t.Errorf("dependent was started although its dependency failed: %v", elapsed)
	}

	pids := launch.GetPIDs()
	if _, ok := pids["dependent"]; ok {
		t.Error("dependent started although its dependency failed")
	}
	if _, ok := pids["failing"]; !ok {
		t.Error("missing PID for failing command")
	}
}

// TestLauncher_LaunchAll_PerRunStateReset verifies that a second LaunchAll
// on the same Launcher with a fresh context starts the dependent successfully
// after the dependency failed on its first invocation (BUG-11, FR-018).
// This proves that per-run state (failed, skipped, pids) is reset between runs.
func TestLauncher_LaunchAll_PerRunStateReset(t *testing.T) {
	// Use a marker file to make the dependency fail only on its first invocation.
	markerFile := filepath.Join(t.TempDir(), "marker.txt")

	yamlContent := fmt.Sprintf(`
commands:
  - name: "flaky"
    cmd: "sh"
    args: ["-c", "if [ -f %s ]; then exit 0; else touch %s; exit 1; fi"]
    detach: false
  - name: "dependent"
    cmd: "sh"
    args: ["-c", "echo done"]
    depends_on: ["flaky"]
    detach: false
`, markerFile, markerFile)

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	launcher := New(logger.New(), cfg)

	// Run 1: the dependency fails, dependent is skipped.
	ctx1, cancel1 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel1()

	err1 := launcher.LaunchAll(ctx1)
	if err1 == nil {
		t.Fatal("expected error from failing dependency on first run")
	}

	// Verify the dependent was not started on run 1.
	pids := launcher.GetPIDs()
	if _, ok := pids["dependent"]; ok {
		t.Error("dependent started although its dependency failed on first run")
	}

	// Run 2: the dependency succeeds (marker file exists), dependent starts.
	ctx2, cancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel2()

	err2 := launcher.LaunchAll(ctx2)
	if err2 != nil {
		t.Fatalf("second LaunchAll: %v", err2)
	}

	// Verify the dependent was started on run 2.
	pids = launcher.GetPIDs()
	if _, ok := pids["dependent"]; !ok {
		t.Error("dependent was not started on second run")
	}
}

func TestLauncher_Stop(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("stop test requires Linux process signaling")
	}

	launch, pid, pidFile := startSleeper(t)

	ctxStop, cancelStop := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelStop()

	if _, err := launch.Stop(ctxStop, "sleeper", StopOptions{}); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	assertProcessStopped(t, pid)
	assertPIDStoreEntryRemoved(t, pidFile, "sleeper")

	if _, ok := launch.GetPIDs()["sleeper"]; ok {
		t.Error("launcher PIDs still contains sleeper after stop")
	}
}

// startSleeper sets up a config with a detached sleep command, launches it,
// and returns the launcher, the PID and the PID store path.
func startSleeper(t *testing.T) (*Launcher, int, string) {
	t.Helper()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	yamlContent := `
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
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
	launch := New(logger.New(), cfg, WithPIDStore(pidFile))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := launch.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	pids := launch.GetPIDs()
	pid, ok := pids["sleeper"]
	if !ok {
		t.Fatal("missing PID for sleeper")
	}

	return launch, pid, pidFile
}

// assertProcessStopped waits for the process with pid to exit and fails the
// test if it is still running. A not-yet-reaped zombie counts as gone.
func assertProcessStopped(t *testing.T, pid int) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if processGone(pid) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !processGone(pid) {
		t.Errorf("process %d is still running after stop", pid)
	}
}

// assertPIDStoreEntryRemoved verifies that name is no longer in the PID
// store file at pidFile.
func assertPIDStoreEntryRemoved(t *testing.T, pidFile, name string) {
	t.Helper()

	store := NewPIDStore(pidFile, logger.New())
	if err := store.Load(); err != nil {
		t.Fatalf("load pid store: %v", err)
	}
	if _, ok := store.Get(name); ok {
		t.Errorf("pid store still contains %q after stop", name)
	}
}

func TestLauncher_StartStopCallbacks(t *testing.T) {
	yamlContent := `
commands:
  - name: "first"
    cmd: "sh"
    args: ["-c", "exit 0"]
    detach: false
  - name: "second"
    cmd: "sh"
    args: ["-c", "exit 0"]
    detach: false
`
	launch, ctx, cancel := launchTestFixture(t, yamlContent)
	defer cancel()

	var mutex sync.Mutex
	var started, stopped []string
	launch.OnStart(func(name string) {
		mutex.Lock()
		started = append(started, name)
		mutex.Unlock()
	})
	launch.OnStop(func(name string) {
		mutex.Lock()
		stopped = append(stopped, name)
		mutex.Unlock()
	})

	if err := launch.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	if len(started) != 2 || len(stopped) != 2 {
		t.Fatalf("expected 2 start and 2 stop events, got %d and %d", len(started), len(stopped))
	}
	for _, name := range []string{"first", "second"} {
		if !contains(started, name) {
			t.Errorf("missing start event for %q, got %v", name, started)
		}
		if !contains(stopped, name) {
			t.Errorf("missing stop event for %q, got %v", name, stopped)
		}
	}
}

func TestLauncher_LaunchAll_CorruptPIDStore(t *testing.T) {
	tmpDir := t.TempDir()
	pidFile := filepath.Join(tmpDir, "pids.json")
	if err := os.WriteFile(pidFile, []byte("not json"), 0o644); err != nil {
		t.Fatalf("write pid store: %v", err)
	}

	detach := true
	cfg := &config.Config{Commands: []config.Command{{
		Name:   "sleeper",
		Cmd:    "sleep",
		Args:   config.StringOrList{"100"},
		Detach: &detach,
	}}}
	launch := New(logger.New(), cfg, WithPIDStore(pidFile))

	err := launch.LaunchAll(context.Background())
	if err == nil {
		t.Fatal("expected the launcher to refuse to launch with a corrupt pid store")
	}
	if !errors.Is(err, ErrPIDStoreLoad) {
		t.Errorf("expected ErrPIDStoreLoad, got %v", err)
	}
	if !strings.Contains(err.Error(), "pid store") {
		t.Errorf("expected the error to mention the pid store, got %v", err)
	}

	// The corrupt file must not be overwritten, so that the processes it
	// tracks can still be recovered.
	content, readErr := os.ReadFile(pidFile)
	if readErr != nil {
		t.Fatalf("read pid store: %v", readErr)
	}
	if string(content) != "not json" {
		t.Errorf("the corrupt pid store was overwritten: %q", content)
	}
}

func TestLauncher_StopGroups_ReverseDependencyOrder(t *testing.T) {
	yamlContent := `
commands:
  - name: "database"
    cmd: "sleep"
  - name: "migrations"
    cmd: "sleep"
    depends_on: ["database"]
  - name: "api"
    cmd: "sleep"
    depends_on: ["migrations"]
  - name: "worker"
    cmd: "sleep"
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	launch := New(logger.New(), cfg, WithPIDStore(filepath.Join(tmpDir, "pids.json")))
	for _, name := range []string{"database", "migrations", "api", "worker"} {
		launch.pidStore.Put(name, trackedProcess{PID: 424242})
	}

	groups := launch.stopGroups()
	want := [][]string{{"api"}, {"migrations"}, {"database", "worker"}}
	if len(groups) != len(want) {
		t.Fatalf("groups: got %v, want %v", groups, want)
	}
	for idx, group := range groups {
		if len(group) != len(want[idx]) {
			t.Fatalf("group %d: got %v, want %v", idx, group, want[idx])
		}
		for i, name := range want[idx] {
			if group[i] != name {
				t.Errorf("group %d: got %v, want %v", idx, group, want[idx])
			}
		}
	}
}

func TestLauncher_StopAll_StopsEveryProcess(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("stop test requires Linux process signaling")
	}

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	yamlContent := `
commands:
  - name: "first"
    cmd: "sleep"
    args: ["100"]
    detach: true
  - name: "second"
    cmd: "sleep"
    args: ["100"]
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

	pids := launch.GetPIDs()
	if len(pids) != 2 {
		t.Fatalf("expected 2 PIDs, got %d", len(pids))
	}

	ctxStop, cancelStop := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelStop()

	if _, err := launch.StopAll(ctxStop, StopOptions{}); err != nil {
		t.Fatalf("StopAll: %v", err)
	}

	for name, pid := range pids {
		assertProcessStopped(t, pid)
		assertPIDStoreEntryRemoved(t, filepath.Join(tmpDir, "pids.json"), name)
	}
}

func contains(haystack []string, needle string) bool {
	for _, item := range haystack {
		if item == needle {
			return true
		}
	}

	return false
}

// TestLauncher_TimeoutKillsChildThatIgnoresSIGTERM verifies that when a
// command spawns a background child that traps SIGTERM, the watchdog escalates
// to a group SIGKILL after the timeout and the child is killed too (BUG-03).
func TestLauncher_TimeoutKillsChildThatIgnoresSIGTERM(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process group test requires Linux")
	}

	yamlContent := `
commands:
  - name: "stubborn"
    cmd: "sh"
    args: ["-c", "trap '' TERM; sleep 100 & wait"]
    timeout: 0.2
    detach: false
`
	launch, ctx, cancel := launchTestFixture(t, yamlContent, WithCommandTerminationGrace(100*time.Millisecond))
	defer cancel()

	err := launch.LaunchAll(ctx)
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if !strings.Contains(err.Error(), "timeout") {
		t.Errorf("expected timeout error, got %v", err)
	}

	// Give the watchdog goroutine a moment to escalate to group SIGKILL,
	// then confirm the command's process is gone (BUG-03).
	pid := launch.GetPIDs()["stubborn"]
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && IsProcessRunning(pid) {
		time.Sleep(50 * time.Millisecond)
	}
	if IsProcessRunning(pid) {
		t.Error("the background child survived the timeout: the group was not killed")
	}
}

// TestLauncher_DoesNotLogArgsAtInfo verifies that argument values and secrets
// are not logged at Info level; only the command name is logged at Info, while
// the full command line is at Debug (BUG-06).
func TestLauncher_DoesNotLogArgsAtInfo(t *testing.T) {
	var buf bytes.Buffer
	log := logger.New(logger.WithWriter(&buf), logger.WithFormat("text"))

	yamlContent := `
commands:
  - name: "secret"
    cmd: "sh"
    args: ["-c", "exit 0", "--token", "super-secret-token"]
    detach: true
`
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	launch := New(log, cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := launch.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	// The secret token must not appear in Info-level logs.
	if strings.Contains(buf.String(), "super-secret-token") {
		t.Error("expected the secret token to be absent from Info-level logs")
	}
}

// TestLauncher_LogsFullCommandOnlyAtDebug verifies that the full command line
// is logged at Debug level and remains absent at the default Info level
// (BUG-06, FR-5, SC-5).
func TestLauncher_LogsFullCommandOnlyAtDebug(t *testing.T) {
	tests := []struct {
		name        string
		level       slog.Level
		wantFullCmd bool
	}{
		{name: "info", level: slog.LevelInfo, wantFullCmd: false},
		{name: "debug", level: slog.LevelDebug, wantFullCmd: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			var buf bytes.Buffer
			log := logger.New(
				logger.WithWriter(&buf),
				logger.WithFormat("text"),
				logger.WithLevel(testCase.level),
			)

			yamlContent := `
commands:
  - name: "secret"
    cmd: "sh"
    args: ["-c", "exit 0", "--token", "super-secret-token"]
    detach: true
`
			tmpDir := t.TempDir()
			configPath := filepath.Join(tmpDir, "config.yaml")
			if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			cfg, err := config.Load(configPath)
			if err != nil {
				t.Fatalf("Load config: %v", err)
			}

			launch := New(log, cfg)

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			if err := launch.LaunchAll(ctx); err != nil {
				t.Fatalf("LaunchAll: %v", err)
			}

			output := buf.String()
			hasFullCmd := strings.Contains(output, "full_cmd")
			hasSecret := strings.Contains(output, "super-secret-token")

			if hasFullCmd != testCase.wantFullCmd {
				t.Errorf("full_cmd present = %v, want %v; logs: %q", hasFullCmd, testCase.wantFullCmd, output)
			}
			if hasSecret != testCase.wantFullCmd {
				t.Errorf("secret present = %v, want %v; logs: %q", hasSecret, testCase.wantFullCmd, output)
			}
		})
	}
}

// TestLauncher_EnvValuesNeverLogged verifies that values supplied through the
// env field are never written to logs at any level (Constitution VII,
// data-model.md Log entry.env).
func TestLauncher_EnvValuesNeverLogged(t *testing.T) {
	const secretEnvValue = "super-secret-env-value"

	levels := []struct {
		name  string
		level slog.Level
	}{
		{name: "info", level: slog.LevelInfo},
		{name: "debug", level: slog.LevelDebug},
	}

	for _, testCase := range levels {
		t.Run(testCase.name, func(t *testing.T) {
			var buf bytes.Buffer
			log := logger.New(
				logger.WithWriter(&buf),
				logger.WithFormat("text"),
				logger.WithLevel(testCase.level),
			)

			yamlContent := `
commands:
  - name: "envtest"
    cmd: "sh"
    args: ["-c", "exit 0"]
    env:
      SECRET_ENV: "` + secretEnvValue + `"
    detach: true
`
			tmpDir := t.TempDir()
			configPath := filepath.Join(tmpDir, "config.yaml")
			if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			cfg, err := config.Load(configPath)
			if err != nil {
				t.Fatalf("Load config: %v", err)
			}

			launch := New(log, cfg)

			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			if err := launch.LaunchAll(ctx); err != nil {
				t.Fatalf("LaunchAll: %v", err)
			}

			if output := buf.String(); strings.Contains(output, secretEnvValue) {
				t.Errorf("expected env value to be absent from %s-level logs, got %q", testCase.name, output)
			}
		})
	}
}

// TestLauncher_InterruptionError_DeadlineExceeded verifies that when the
// context exceeds its deadline and commands were skipped, the reported error
// wraps context.DeadlineExceeded (not context.Canceled) (BUG-07, FR-6).
func TestLauncher_InterruptionError_DeadlineExceeded(t *testing.T) {
	yamlContent := `
commands:
  - name: "first"
    cmd: "sleep"
    args: ["100"]
    detach: false
  - name: "second"
    cmd: "sleep"
    args: ["100"]
    depends_on: ["first"]
    detach: false
`
	launch, _, _ := launchTestFixture(t, yamlContent)

	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(20*time.Millisecond))
	defer cancel()

	err := launch.LaunchAll(ctx)
	if err == nil {
		t.Fatal("expected error from deadline-exceeded context")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected the error to wrap context.DeadlineExceeded, got %v", err)
	}
}

// TestBuildEnv_CustomEnvOverridesInherited verifies that a custom environment
// variable overrides an inherited one with the same key (BUG-09).
func TestBuildEnv_CustomEnvOverridesInherited(t *testing.T) {
	t.Setenv("MY_VAR", "inherited")

	launch := New(logger.New(), &config.Config{})
	env := launch.buildEnv(map[string]string{"MY_VAR": "custom"})

	found := false
	for _, e := range env {
		if strings.HasPrefix(e, "MY_VAR=") {
			if e != "MY_VAR=custom" {
				t.Errorf("expected MY_VAR=custom, got %q", e)
			}
			found = true
		}
	}
	if !found {
		t.Error("expected MY_VAR in environment")
	}
}

// TestBuildEnv_CaseSensitiveKeysBothKeptOnUnix verifies that on case-sensitive
// systems, env keys that differ only in case are both kept (BUG-09).
func TestBuildEnv_CaseSensitiveKeysBothKeptOnUnix(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("environment keys are case-insensitive on Windows")
	}

	t.Setenv("Path", "/usr/bin")

	launch := New(logger.New(), &config.Config{})
	env := launch.buildEnv(map[string]string{"PATH": "/custom"})

	pathCount := 0
	for _, e := range env {
		if strings.HasPrefix(e, "Path=") || strings.HasPrefix(e, "PATH=") {
			pathCount++
		}
	}
	if pathCount != 2 {
		t.Errorf("expected both Path and PATH on case-sensitive system, got %d entries", pathCount)
	}
}

// writeTestPIDStoreFile writes the given pid store content to a temporary
// file and returns its path.
func writeTestPIDStoreFile(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "pids.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write pid store: %v", err)
	}

	return path
}

// TestLauncher_ActiveCommands_UnverifiableEntryBlocks verifies that a live
// legacy entry (startTime == 0) is active, so the launch is refused.
func TestLauncher_ActiveCommands_UnverifiableEntryBlocks(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	pid := startLiveSleepProcess(t)
	path := writeTestPIDStoreFile(t, fmt.Sprintf(`{"legacy":%d}`, pid))

	cfg := &config.Config{Commands: []config.Command{}}
	launch := New(logger.New(), cfg, WithPIDStore(path))

	active := launch.ActiveCommands()
	if len(active) != 1 || active[0] != "legacy" {
		t.Errorf("ActiveCommands(): got %v, want [legacy]", active)
	}

	err := launch.RefuseActive()
	if err == nil {
		t.Fatal("expected a refusal error")
	}
	var target *RunningCommandsError
	if !errors.As(err, &target) {
		t.Fatalf("expected *RunningCommandsError, got %T", err)
	}
	if !errors.Is(err, ErrCommandsAlreadyRunning) {
		t.Errorf("expected the ErrCommandsAlreadyRunning sentinel, got %v", err)
	}
	for _, want := range []string{"legacy", "stop-all", "--force-unverified", "stop legacy --force-unverified"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error message %q must contain %q", err.Error(), want)
		}
	}
}

// TestLauncher_ActiveCommands_GoneAndReusedDoNotBlock verifies that gone
// and reused entries are not active.
func TestLauncher_ActiveCommands_GoneAndReusedDoNotBlock(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	livePID := startLiveSleepProcess(t)
	gonePID := deadProcessPID(t)
	path := writeTestPIDStoreFile(t, fmt.Sprintf(`{"gone":{"pid":%d},"reused":{"pid":%d,"startTime":1}}`, gonePID, livePID))

	cfg := &config.Config{Commands: []config.Command{}}
	launch := New(logger.New(), cfg, WithPIDStore(path))

	if active := launch.ActiveCommands(); len(active) != 0 {
		t.Errorf("ActiveCommands(): got %v, want none", active)
	}
	if err := launch.RefuseActive(); err != nil {
		t.Errorf("expected no refusal, got %v", err)
	}
}

// TestLauncher_Restart_RefusesWhenUnverifiableRemains verifies that a
// restart leaves a legacy entry untouched and refuses the launch,
// naming the command and hinting the unverified stop.
func TestLauncher_Restart_RefusesWhenUnverifiableRemains(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	pid := startLiveSleepProcess(t)
	path := writeTestPIDStoreFile(t, fmt.Sprintf(`{"legacy":%d}`, pid))

	cfg := &config.Config{Commands: []config.Command{}}
	launch := New(logger.New(), cfg, WithPIDStore(path))

	err := launch.Restart(context.Background(), StopOptions{})
	if err == nil {
		t.Fatal("expected a restart refusal error")
	}
	if !strings.Contains(err.Error(), "legacy") {
		t.Errorf("error message %q must name the command", err.Error())
	}
	for _, want := range []string{"stop legacy --force-unverified"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error message %q must contain %q", err.Error(), want)
		}
	}

	store := launch.PIDStore()
	if _, ok := store.Get("legacy"); !ok {
		t.Error("the unverifiable entry must be preserved by the restart refusal")
	}
	if !IsProcessRunning(pid) {
		t.Error("the process of the unverifiable entry must stay alive")
	}
}

// TestLauncher_Restart_StopsTrackedProcess verifies that a restart stops
// a tracked process and does not refuse.
func TestLauncher_Restart_StopsTrackedProcess(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	cmd, startTime := startGroupCommand(t, "sleep", "10")
	path := writeTestPIDStoreFile(t, fmt.Sprintf(`{"sleeper":{"pid":%d,"startTime":%d}}`, cmd.Process.Pid, startTime))

	cfg := &config.Config{Commands: []config.Command{}}
	launch := New(logger.New(), cfg, WithPIDStore(path))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := launch.Restart(ctx, StopOptions{}); err != nil {
		t.Fatalf("Restart: %v", err)
	}

	// The process may be a zombie child of the test binary, so wait for
	// it to be reaped.
	deadline := time.Now().Add(2 * time.Second)
	for !processGone(cmd.Process.Pid) && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !processGone(cmd.Process.Pid) {
		t.Fatal("the tracked process must be stopped by the restart")
	}

	store := launch.PIDStore()
	if _, ok := store.Get("sleeper"); ok {
		t.Error("the stopped entry must be removed from the store")
	}
}

// TestLauncher_StopAll_PartialKeepsLeftUntouchedInPids verifies that a
// partial StopAll keeps the names of the left-untouched processes in
// the launcher tracking.
func TestLauncher_StopAll_PartialKeepsLeftUntouchedInPids(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("stop test requires Linux process signaling")
	}

	legacyPID := startLiveSleepProcess(t)
	sleeperCmd, sleeperStartTime := startGroupCommand(t, "sleep", "10")
	defer func() { _ = sleeperCmd.Process.Kill() }()

	path := writeTestPIDStoreFile(t, fmt.Sprintf(`{"legacy":%d,"sleeper":{"pid":%d,"startTime":%d}}`,
		legacyPID, sleeperCmd.Process.Pid, sleeperStartTime))

	cfg := &config.Config{Commands: []config.Command{}}
	launch := New(logger.New(), cfg, WithPIDStore(path))

	launch.mu.Lock()
	launch.pids = map[string]int{"legacy": legacyPID, "sleeper": sleeperCmd.Process.Pid}
	launch.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	report, err := launch.StopAll(ctx, StopOptions{})
	if err != nil {
		t.Fatalf("StopAll: %v", err)
	}
	if report.LeftUntouched != 1 || report.Stopped != 1 || report.Gone != 0 {
		t.Errorf("report: got stopped=%d gone=%d untouched=%d, want stopped=1 gone=0 untouched=1",
			report.Stopped, report.Gone, report.LeftUntouched)
	}

	pids := launch.GetPIDs()
	if len(pids) != 1 || pids["legacy"] != legacyPID {
		t.Errorf("expected only legacy to remain in the launcher tracking, got %v", pids)
	}

	store := launch.PIDStore()
	if _, ok := store.Get("legacy"); !ok {
		t.Error("the unverifiable entry must stay in the store")
	}
	if _, ok := store.Get("sleeper"); ok {
		t.Error("the stopped entry must be removed from the store")
	}
}

// TestLauncher_StopAll_FullSuccessEmptiesPids verifies that a full
// StopAll removes every stopped name from the launcher tracking.
func TestLauncher_StopAll_FullSuccessEmptiesPids(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("stop test requires Linux process signaling")
	}

	firstCmd, firstStartTime := startGroupCommand(t, "sleep", "10")
	secondCmd, secondStartTime := startGroupCommand(t, "sleep", "10")
	defer func() {
		_ = firstCmd.Process.Kill()
		_ = secondCmd.Process.Kill()
	}()

	path := writeTestPIDStoreFile(t, fmt.Sprintf(`{"first":{"pid":%d,"startTime":%d},"second":{"pid":%d,"startTime":%d}}`,
		firstCmd.Process.Pid, firstStartTime, secondCmd.Process.Pid, secondStartTime))

	cfg := &config.Config{Commands: []config.Command{}}
	launch := New(logger.New(), cfg, WithPIDStore(path))

	launch.mu.Lock()
	launch.pids = map[string]int{"first": firstCmd.Process.Pid, "second": secondCmd.Process.Pid}
	launch.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	report, err := launch.StopAll(ctx, StopOptions{})
	if err != nil {
		t.Fatalf("StopAll: %v", err)
	}
	if report.Total() != 2 || report.Stopped != 2 {
		t.Errorf("report: got total=%d stopped=%d, want total=2 stopped=2",
			report.Total(), report.Stopped)
	}

	if pids := launch.GetPIDs(); len(pids) != 0 {
		t.Errorf("expected an empty launcher tracking after a full stop, got %v", pids)
	}
}

// TestLauncher_LaunchAllWithOptions_RefusesActiveCommands verifies that the
// shared guard refuses a launch when tracked or unverifiable commands are
// still active, with the typed refusal and its hints.
func TestLauncher_LaunchAllWithOptions_RefusesActiveCommands(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	pid := startLiveSleepProcess(t)
	path := writeTestPIDStoreFile(t, fmt.Sprintf(`{"legacy":%d}`, pid))
	cfg := &config.Config{Commands: []config.Command{}}
	launch := New(logger.New(), cfg, WithPIDStore(path))

	err := launch.LaunchAllWithOptions(context.Background(), LaunchOptions{})
	if err == nil {
		t.Fatal("expected a refusal error")
	}

	var target *RunningCommandsError
	if !errors.As(err, &target) {
		t.Fatalf("expected *RunningCommandsError, got %T", err)
	}
	if !errors.Is(err, ErrCommandsAlreadyRunning) {
		t.Errorf("expected the ErrCommandsAlreadyRunning sentinel, got %v", err)
	}

	for _, want := range []string{"legacy", "stop-all", "stop legacy --force-unverified"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error message %q must contain %q", err.Error(), want)
		}
	}
}

// TestLauncherReload_TransientLoadFailureClearedOnSuccess verifies
// that a guarded reload clears a transient pidStoreErr.
func TestLauncherReload_TransientLoadFailureClearedOnSuccess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	if err := os.WriteFile(path, []byte("{invalid json"), 0o644); err != nil {
		t.Fatalf("write invalid store: %v", err)
	}

	cfg := &config.Config{Commands: []config.Command{}}
	launch := New(logger.New(), cfg, WithPIDStore(path))

	if launch.pidStoreErr == nil {
		t.Fatal("expected the initial store load failure to be remembered")
	}

	// The store file becomes valid.
	if err := os.WriteFile(path, []byte(`{"gone":{"pid":999999}}`), 0o644); err != nil {
		t.Fatalf("write store: %v", err)
	}

	if err := launch.LaunchAllWithOptions(context.Background(), LaunchOptions{}); err != nil {
		t.Fatalf("LaunchAllWithOptions: %v", err)
	}
	if launch.pidStoreErr != nil {
		t.Error("pidStoreErr must be cleared by the guarded reload")
	}
}

// TestLauncherReload_CorruptStoreStillRefused verifies that a
// corrupt store still refuses the guarded launch with an error wrapping
// ErrPIDStoreLoad, and that the failure is remembered in pidStoreErr.
func TestLauncherReload_CorruptStoreStillRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	if err := os.WriteFile(path, []byte("{invalid json"), 0o644); err != nil {
		t.Fatalf("write invalid store: %v", err)
	}

	cfg := &config.Config{Commands: []config.Command{}}
	launch := New(logger.New(), cfg, WithPIDStore(path))

	err := launch.LaunchAllWithOptions(context.Background(), LaunchOptions{})
	if err == nil {
		t.Fatal("expected a store load error")
	}
	if !errors.Is(err, ErrPIDStoreLoad) {
		t.Errorf("expected an error wrapping ErrPIDStoreLoad, got %v", err)
	}
	if launch.pidStoreErr == nil {
		t.Fatal("expected pidStoreErr to remember the failed reload")
	}
	if !errors.Is(launch.pidStoreErr, ErrPIDStoreLoad) {
		t.Errorf("expected pidStoreErr to wrap ErrPIDStoreLoad, got %v", launch.pidStoreErr)
	}
}

// TestLauncher_LaunchAllWithOptions_RestartRefusesWhenUnverifiableRemains
// verifies that the restart stop+recheck under the guard refuses when an
// unverifiable command remains, names it and hints the unverified stop.
func TestLauncher_LaunchAllWithOptions_RestartRefusesWhenUnverifiableRemains(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	pid := startLiveSleepProcess(t)
	path := writeTestPIDStoreFile(t, fmt.Sprintf(`{"legacy":%d}`, pid))
	cfg := &config.Config{Commands: []config.Command{}}
	launch := New(logger.New(), cfg, WithPIDStore(path))

	err := launch.LaunchAllWithOptions(context.Background(), LaunchOptions{Restart: true})
	if err == nil {
		t.Fatal("expected a restart refusal error")
	}

	var target *RunningCommandsError
	if !errors.As(err, &target) {
		t.Fatalf("expected *RunningCommandsError, got %T", err)
	}
	if !strings.Contains(err.Error(), "legacy") {
		t.Errorf("error message %q must name the command", err.Error())
	}
	for _, want := range []string{"stop legacy --force-unverified"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error message %q must contain %q", err.Error(), want)
		}
	}

	store := launch.PIDStore()
	if _, ok := store.Get("legacy"); !ok {
		t.Error("the unverifiable entry must be preserved by the restart refusal")
	}
}

// TestLauncher_LaunchAllWithOptions_GuardReleasedAfterLoadError verifies
// that the guard is released when the guarded reload fails, so a later
// launch with a fixed store succeeds.
func TestLauncher_LaunchAllWithOptions_GuardReleasedAfterLoadError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	if err := os.WriteFile(path, []byte("{invalid json"), 0o644); err != nil {
		t.Fatalf("write invalid store: %v", err)
	}

	cfg := &config.Config{Commands: []config.Command{}}
	launch := New(logger.New(), cfg, WithPIDStore(path))

	if err := launch.LaunchAllWithOptions(context.Background(), LaunchOptions{}); err == nil {
		t.Fatal("expected a store load error")
	}

	if err := os.WriteFile(path, []byte(`{"gone":{"pid":999999}}`), 0o644); err != nil {
		t.Fatalf("write store: %v", err)
	}

	if err := launch.LaunchAllWithOptions(context.Background(), LaunchOptions{}); err != nil {
		t.Fatalf("LaunchAllWithOptions after the store was fixed: %v", err)
	}
	if launch.pidStoreErr != nil {
		t.Error("pidStoreErr must be cleared by the guarded reload")
	}
}

// TestLauncherReuse_PerRunStateReset verifies that each guarded launch
// resets the per-run state: skipped, failed and pids (T030).
func TestLauncherReuse_PerRunStateReset(t *testing.T) {
	cfg := &config.Config{Commands: []config.Command{}}
	launch := New(logger.New(), cfg)

	// Seed stale state as a previous run would have left it.
	launch.mu.Lock()
	launch.skipped = []string{"stale"}
	launch.failed = map[string]bool{"stale": true}
	launch.pids = map[string]int{"stale": 1}
	launch.mu.Unlock()

	if err := launch.LaunchAll(context.Background()); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	launch.mu.Lock()
	defer launch.mu.Unlock()
	if len(launch.skipped) != 0 {
		t.Errorf("skipped: got %v, want empty", launch.skipped)
	}
	if len(launch.failed) != 0 {
		t.Errorf("failed: got %v, want empty", launch.failed)
	}
	if len(launch.pids) != 0 {
		t.Errorf("pids: got %v, want empty", launch.pids)
	}
}

// TestLauncherReuse_InterruptionErrorNilSafe verifies that
// interruptionError returns nil when ctx.Err() is nil, even when the
// skipped list is not empty (no %!w(<nil>) wrapping), and wraps the
// context error of an interrupted run otherwise (T030).
func TestLauncherReuse_InterruptionErrorNilSafe(t *testing.T) {
	launch := New(logger.New(), &config.Config{})

	launch.mu.Lock()
	launch.skipped = []string{"stale"}
	launch.mu.Unlock()

	if err := launch.interruptionError(context.Background()); err != nil {
		t.Errorf("expected nil when ctx.Err() is nil, got %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := launch.interruptionError(ctx)
	if err == nil {
		t.Fatal("expected an error for an interrupted run")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected the error to wrap context.Canceled, got %v", err)
	}
}

// TestLauncherAwaitStart_DeadlineDuringDelay verifies that a deadline
// during the launch delay wraps errCommandNotStarted while preserving
// the context.DeadlineExceeded cause (T030).
func TestLauncherAwaitStart_DeadlineDuringDelay(t *testing.T) {
	launch := New(logger.New(), &config.Config{})
	cmd := &config.Command{Name: "delayed", Delay: config.DelaySeconds{Duration: 30 * time.Second}}

	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(50*time.Millisecond))
	defer cancel()

	err := launch.awaitStart(ctx, cmd)
	if err == nil {
		t.Fatal("expected an error")
	}
	if !errors.Is(err, errCommandNotStarted) {
		t.Errorf("expected the error to wrap errCommandNotStarted, got %v", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected the error to wrap context.DeadlineExceeded, got %v", err)
	}
}

// TestLauncherDeadline_CancelDuringDelay verifies that a cancellation
// during the launch delay also wraps errCommandNotStarted while
// preserving the context.Canceled cause (T030).
func TestLauncherDeadline_CancelDuringDelay(t *testing.T) {
	launch := New(logger.New(), &config.Config{})
	cmd := &config.Command{Name: "delayed", Delay: config.DelaySeconds{Duration: 30 * time.Second}}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := launch.awaitStart(ctx, cmd)
	if err == nil {
		t.Fatal("expected an error")
	}
	if !errors.Is(err, errCommandNotStarted) {
		t.Errorf("expected the error to wrap errCommandNotStarted, got %v", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected the error to wrap context.Canceled, got %v", err)
	}
}

// TestLauncherDeadlineDuringDelay_MarksCommandSkipped verifies that a
// deadline during a command delay leaves the command skipped and not
// started, with the deadline cause inspectable (T030).
func TestLauncherDeadlineDuringDelay_MarksCommandSkipped(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	yamlContent := `
commands:
  - name: "delayed"
    cmd: "sleep"
    args: ["1"]
    delay: 30
`
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	launch := New(logger.New(), cfg)
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(100*time.Millisecond))
	defer cancel()

	if err := launch.LaunchAll(ctx); err == nil {
		t.Fatal("expected an error")
	} else if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected the error to wrap context.DeadlineExceeded, got %v", err)
	}

	launch.mu.Lock()
	skipped := append([]string(nil), launch.skipped...)
	failed := len(launch.failed)
	launch.mu.Unlock()

	if len(skipped) != 1 || skipped[0] != "delayed" {
		t.Errorf("expected the skipped list to contain %q, got %v", "delayed", skipped)
	}
	if failed != 0 {
		t.Errorf("expected no failed commands, got %d", failed)
	}
	if pids := launch.GetPIDs(); len(pids) != 0 {
		t.Errorf("expected no started process, got %v", pids)
	}
}

// TestBuildEnvWithPolicy_WindowsCollapsesCaseVariants verifies that with
// the Windows policy, inherited entries whose key differs only in case
// from a custom key are replaced, and that case-variant custom keys
// collapse to one entry (T032).
func TestBuildEnvWithPolicy_WindowsCollapsesCaseVariants(t *testing.T) {
	environ := []string{"PATH=/usr/bin", "Path=/usr/local/bin", "HOME=/root"}
	custom := map[string]string{"Path": "custom-path"}

	env := buildEnvWithPolicy(environ, custom, envKeyPolicyFor("windows"))

	want := []string{"HOME=/root", "Path=custom-path"}
	if len(env) != len(want) {
		t.Fatalf("env: got %v, want %v", env, want)
	}
	for i := range want {
		if env[i] != want[i] {
			t.Fatalf("env: got %v, want %v", env, want)
		}
	}
}

// TestBuildEnvWithPolicy_WindowsLastCaseVariantWins verifies that
// case-variant custom keys resolve deterministically to the last key in
// sorted order (last-wins).
func TestBuildEnvWithPolicy_WindowsLastCaseVariantWins(t *testing.T) {
	environ := []string{"PATH=/usr/bin"}
	custom := map[string]string{"PATH": "upper", "Path": "lower"}

	env := buildEnvWithPolicy(environ, custom, envKeyPolicyFor("windows"))

	want := []string{"Path=lower"}
	if len(env) != len(want) {
		t.Fatalf("env: got %v, want %v", env, want)
	}
	for i := range want {
		if env[i] != want[i] {
			t.Fatalf("env: got %v, want %v", env, want)
		}
	}
}

// TestBuildEnvWithPolicy_UnixKeepsDistinctKeys verifies that the Unix
// policy keeps keys that differ only in case.
func TestBuildEnvWithPolicy_UnixKeepsDistinctKeys(t *testing.T) {
	environ := []string{"Path=/usr/bin", "PATH=/usr/bin"}
	custom := map[string]string{"PATH": "/custom"}

	env := buildEnvWithPolicy(environ, custom, envKeyPolicyFor("linux"))

	want := []string{"Path=/usr/bin", "PATH=/custom"}
	if len(env) != len(want) {
		t.Fatalf("env: got %v, want %v", env, want)
	}
	for i := range want {
		if env[i] != want[i] {
			t.Fatalf("env: got %v, want %v", env, want)
		}
	}
}

// TestBuildEnvWithPolicy_NoDuplicateEntries verifies that each normalized
// key appears at most once, in a single pass over the inherited and the
// custom entries (T032).
func TestBuildEnvWithPolicy_NoDuplicateEntries(t *testing.T) {
	environ := []string{"PATH=/usr/bin", "HOME=/root", "Path=/usr/local/bin"}
	custom := map[string]string{"PATH": "custom-path", "path": "other-path"}

	env := buildEnvWithPolicy(environ, custom, envKeyPolicyFor("windows"))

	want := []string{"HOME=/root", "path=other-path"}
	if len(env) != len(want) {
		t.Fatalf("env: got %v, want %v", env, want)
	}
	for i := range want {
		if env[i] != want[i] {
			t.Fatalf("env: got %v, want %v", env, want)
		}
	}
}

// unverifiedProcessStartTimeFunc simulates a platform without start-time
// support: reading the start time of a process fails.
func unverifiedProcessStartTimeFunc(_ int) (uint64, bool) { return 0, false }

// newUnverifiableLauncherFixture creates a Launcher for the given config
// YAML with the injected (0,false) start time function and a captured
// logger.
func newUnverifiableLauncherFixture(t *testing.T, yamlContent string) (*Launcher, *bytes.Buffer) {
	t.Helper()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("load config: %v", err)
	}

	logger, logs := newCapturedLogger()

	launch := New(logger, cfg, WithProcessStartTime(unverifiedProcessStartTimeFunc))

	return launch, logs
}

// countLogWarnings counts the log lines that contain the given text.
func countLogWarnings(logs *bytes.Buffer, text string) int {
	count := 0

	for _, line := range strings.Split(logs.String(), "\n") {
		if strings.Contains(line, text) {
			count++
		}
	}

	return count
}

// waitForTrackedProcessGone waits until the process with the given PID
// is gone, and fails the test when the process is still running after
// the timeout.
func waitForTrackedProcessGone(t *testing.T, pid int) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for IsProcessRunning(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("process %d is still running", pid)
		}

		time.Sleep(10 * time.Millisecond)
	}
}

// TestLauncher_UnverifiableStartTimeTimeoutTerminatesGroup verifies
// that a command timeout on a platform without start-time support
// terminates the command's process group and emits exactly one
// unverified identity warning (T049).
func TestLauncher_UnverifiableStartTimeTimeoutTerminatesGroup(t *testing.T) {
	yamlContent := `
commands:
  - name: "unverified"
    cmd: "sh"
    args: ["-c", "sleep 60"]
    timeout: 0.5
    detach: false
`

	launch, logs := newUnverifiableLauncherFixture(t, yamlContent)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := launch.LaunchAll(ctx); !errors.Is(err, errCommandTimeout) {
		t.Fatalf("expected errCommandTimeout, got %v", err)
	}

	pid, ok := launch.GetPIDs()["unverified"]
	if !ok {
		t.Fatal("expected the launched command pid to be tracked")
	}

	waitForTrackedProcessGone(t, pid)
	waitForGroupGone(t, pid)

	const message = "process identity cannot be verified on this platform"
	if count := countLogWarnings(logs, message); count != 1 {
		t.Errorf("expected exactly one unverified identity warning, got %d in %q", count, logs.String())
	}
}

// TestLauncher_UnverifiableStartTimeInterruptTerminatesGroup verifies
// that an interruption on a platform without start-time support
// terminates the command's process group and emits exactly one
// unverified identity warning (T049).
func TestLauncher_UnverifiableStartTimeInterruptTerminatesGroup(t *testing.T) {
	yamlContent := `
commands:
  - name: "unverified"
    cmd: "sh"
    args: ["-c", "sleep 60"]
    detach: false
`

	launch, logs := newUnverifiableLauncherFixture(t, yamlContent)

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- launch.LaunchAll(ctx)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := launch.GetPIDs()["unverified"]; ok {
			break
		}

		time.Sleep(10 * time.Millisecond)
	}

	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the interrupted command did not terminate")
	}

	pid, ok := launch.GetPIDs()["unverified"]
	if !ok {
		t.Fatal("expected the launched command pid to be tracked")
	}

	waitForTrackedProcessGone(t, pid)
	waitForGroupGone(t, pid)

	const message = "process identity cannot be verified on this platform"
	if count := countLogWarnings(logs, message); count != 1 {
		t.Errorf("expected exactly one unverified identity warning, got %d in %q", count, logs.String())
	}
}

// TestLauncher_UnverifiableEntryStopLeavesEntryUntouched verifies
// that stopping an entry whose identity cannot be verified leaves
// the entry untouched, without the AllowUnverified override (T049).
func TestLauncher_UnverifiableEntryStopLeavesEntryUntouched(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	cmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	path := filepath.Join(t.TempDir(), "pids.json")
	content := fmt.Sprintf(`{"legacy":%d}`, cmd.Process.Pid)
	if writeErr := os.WriteFile(path, []byte(content), 0o644); writeErr != nil {
		t.Fatalf("write pid store: %v", writeErr)
	}

	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("load pid store: %v", loadErr)
	}

	result, err := store.Stop(context.Background(), "legacy", StopOptions{})
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultLeftUntouched {
		t.Errorf("result: got %v, want StopResultLeftUntouched", result)
	}
	if !IsProcessRunning(cmd.Process.Pid) {
		t.Error("a process whose identity cannot be verified must not be signaled")
	}
	if _, ok := store.Get("legacy"); !ok {
		t.Error("expected the entry to stay in the tracking file")
	}
}

// TestLauncher_LaunchAllWithOptions_CanceledContextAbortsAtGuard verifies
// that a launch waiting for the in-process guard aborts promptly with the
// context error when the context is canceled, without touching the store,
// and that the guard is released on every exit path (T070, FR-015,
// FR-017, US3 AC2).
func TestLauncher_LaunchAllWithOptions_CanceledContextAbortsAtGuard(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("guard test requires Linux process inspection")
	}

	detach := false
	cfg := &config.Config{Commands: []config.Command{{
		Name:   "attached",
		Cmd:    "sleep",
		Args:   config.StringOrList{"30"},
		Detach: &detach,
	}}}

	path := filepath.Join(t.TempDir(), "pids.json")
	launch := New(logger.New(), cfg, WithPIDStore(path))

	started := make(chan struct{})
	var startedOnce sync.Once
	launch.OnStart(func(string) { startedOnce.Do(func() { close(started) }) })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- launch.LaunchAll(ctx) }()

	t.Cleanup(func() {
		cancel()
		for _, pid := range launch.GetPIDs() {
			killTestProcess(pid)
		}
	})

	waitForLaunchStart(t, started, done, "the first launch")

	// Wait until the first launch recorded the command, so the store
	// snapshot below is stable while the first launch holds the guard.
	waitForStoreEntry(t, path, "attached")

	before := readFileOrFail(t, path, "the store")

	// A second launch with a canceled context must abort at the guard,
	// promptly and without touching the store.
	canceled, cancelCanceled := context.WithCancel(context.Background())
	cancelCanceled()

	start := time.Now()
	err := launch.LaunchAllWithOptions(canceled, LaunchOptions{})
	elapsed := time.Since(start)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected a context error, got %v", err)
	}
	if elapsed > time.Second {
		t.Errorf("the canceled launch took %v, want <= 1s", elapsed)
	}

	after := readFileOrFail(t, path, "the store")
	if !bytes.Equal(before, after) {
		t.Error("the aborted launch must not touch the store")
	}

	// After the first launch finished, the guard must be released: a
	// direct acquisition with a live context succeeds.
	cancel()
	waitLaunchReturns(t, done, "the first launch")

	releaseCtx, releaseCancel := context.WithTimeout(context.Background(), time.Second)
	defer releaseCancel()
	if err := launch.acquireLaunchGate(releaseCtx); err != nil {
		t.Errorf("acquireLaunchGate after the first launch: %v", err)
	}
	<-launch.launchGate
}

// TestLauncher_StopAll_WhileLaunchHoldsStoreLock is the SC-006/BUG-08
// acceptance regression: while one launch holds <store>.launch.lock during
// a long attached command, status (States) and stop-all from a second
// PIDStore complete promptly within the 2 s target, signal and stop the
// recorded process, and update the store; this is the acceptance test of
// the issue-08 checklist (SC-006, FR-014, US3 AC1).
func TestLauncher_StopAll_WhileLaunchHoldsStoreLock(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("stop test requires Linux process signaling")
	}

	detach := false
	cfg := &config.Config{Commands: []config.Command{{
		Name:   "attached",
		Cmd:    "sleep",
		Args:   config.StringOrList{"30"},
		Detach: &detach,
	}}}

	path := filepath.Join(t.TempDir(), "pids.json")
	launch := New(logger.New(), cfg, WithPIDStore(path))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- launch.LaunchAll(ctx) }()

	pid := 0
	t.Cleanup(func() {
		cancel()
		killTestProcess(pid)
		waitLaunchReturns(t, done, "the launch")
	})

	pid = waitForStoreEntry(t, path, "attached")

	// Status and stop-all from the second store must complete promptly
	// while the launch still holds the launch lock (SC-006: < 2 s).
	observer := NewPIDStore(path, logger.New())
	if err := observer.Load(); err != nil {
		t.Fatalf("load observer store: %v", err)
	}

	stopCtx, stopCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer stopCancel()

	start := time.Now()
	states := observer.States()
	report, stopErr := observer.StopAll(stopCtx, StopOptions{})
	elapsed := time.Since(start)

	if stopErr != nil {
		t.Fatalf("StopAll while the launch lock is held: %v", stopErr)
	}
	if elapsed > 2*time.Second {
		t.Errorf("status and stop-all took %v, want < 2s while the launch lock is held", elapsed)
	}
	if state, ok := states["attached"]; !ok || state != LivenessTracked {
		t.Errorf("states: got %v, want the attached command tracked", states)
	}
	if report.Total() != 1 || report.Stopped+report.Gone != 1 {
		t.Errorf("report: got stopped=%d gone=%d untouched=%d, want one stopped or gone command",
			report.Stopped, report.Gone, report.LeftUntouched)
	}
	if _, ok := observer.Get("attached"); ok {
		t.Error("the stopped entry must be removed from the store")
	}
	waitForProcessGone(t, pid)

	// The store update must be persisted, not only applied in memory.
	assertStoreEntryAbsent(t, path, "attached")
}
