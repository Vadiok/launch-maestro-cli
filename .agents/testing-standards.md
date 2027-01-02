# Testing Standards

## Overview

All code must be tested. We use standard Go testing with table-driven tests and integration-style tests for the launcher.

## Test Organization

Tests live in `*_test.go` files alongside source code. Use table-driven tests where applicable. Test files in `internal/` packages test internal logic. Integration-style tests in `launcher_test.go` use temp directories.

```
internal/
├── config/
│   ├── config.go
│   └── config_test.go      # Unit tests for config parsing/validation
└── launcher/
    ├── launcher.go
    └── launcher_test.go    # Integration tests for command execution
```

## Test Requirements

- **All new code MUST have tests**
- Run tests with race detector: `go test -race ./...`
- Target coverage: ≥80% for new packages
- Test edge cases: empty config, cycles, missing deps, context cancellation, timeouts

## Running Tests

```bash
# All tests (no race detector; generates coverage.out)
make test
# or
go test -v -coverprofile=coverage.out ./...

# With race detector
make coverage
# or
go test -race -coverprofile=coverage.out ./...

# Specific package
go test -race -v ./internal/config/
go test -race -v ./internal/launcher/

# Single test
go test -race -v -run TestLoad_ValidConfig ./internal/config/
go test -race -v -run TestLauncher_LaunchAll_Simple ./internal/launcher/

# With coverage
go test -race -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

## Test Patterns

### 1. Table-Driven Tests (Preferred)

```go
func TestDelaySeconds_UnmarshalYAML(t *testing.T) {
    tests := []struct {
        name     string
        input    string
        expected time.Duration
        wantErr  bool
    }{
        {"fraction", "1.5", 1500 * time.Millisecond, false},
        {"zero", "0", 0, false},
        {"negative", "-1", 0, true},
        {"invalid", "invalid", 0, true},
    }

    for _, testCase := range tests {
        t.Run(testCase.name, func(t *testing.T) {
            var delay DelaySeconds
            node := &yaml.Node{Kind: yaml.ScalarNode, Value: testCase.input}
            err := delay.UnmarshalYAML(node)

            if testCase.wantErr {
                if err == nil {
                    t.Fatal("expected an error")
                }
                return
            }
            if err != nil {
                t.Fatalf("UnmarshalYAML: %v", err)
            }
            if delay.Duration != testCase.expected {
                t.Errorf("duration: got %v, want %v", delay.Duration, testCase.expected)
            }
        })
    }
}
```

The durations of the configuration are numbers of seconds (`delay: 1.5`), not
Go duration strings: `parseSeconds` (exported as `config.ParseSeconds`)
rejects values like `50ms`.

### 2. Integration Tests with Temp Dir

```go
func TestLauncher_LaunchAll_Simple(t *testing.T) {
    yamlContent := `
commands:
  - name: "sleep-1"
    cmd: "sleep"
    args: ["1"]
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
    l := launcher.New(log, cfg)

    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()

    if err := l.LaunchAll(ctx); err != nil {
        t.Fatalf("LaunchAll: %v", err)
    }

    pids := l.GetPIDs()
    if len(pids) != 1 {
        t.Errorf("expected 1 PID, got %d", len(pids))
    }
    if _, ok := pids["sleep-1"]; !ok {
        t.Error("missing PID for sleep-1")
    }
}
```

### 3. Context Cancellation Tests

```go
func TestLauncher_ContextCancelled(t *testing.T) {
    // Use detach: false so command waits and can be cancelled
    yamlContent := `
commands:
  - name: "sleep-long"
    cmd: "sleep"
    args: ["100"]
    detach: false
`
    // ... setup ...

    ctx, cancel := context.WithCancel(context.Background())
    // Cancel exactly when the command's process has started, so the
    // interruption always hits a running command instead of racing a
    // fixed delay.
    l.OnStart(func(string) { cancel() })

    err := l.LaunchAll(ctx)
    // The error is wrapped with the name of the command, so it is checked
    // with errors.Is instead of a comparison.
    if !errors.Is(err, context.Canceled) {
        t.Fatalf("expected context.Canceled, got %v", err)
    }
}
```

### 4. Timeout Tests

```go
func TestLauncher_Timeout(t *testing.T) {
    // The timeout is a number of seconds, not a Go duration string.
    yamlContent := `
commands:
  - name: "sleep-long"
    cmd: "sleep"
    args: ["100"]
    timeout: 0.05
    detach: false
`
    // ... setup ...

    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()

    err := l.LaunchAll(ctx)
    if err == nil {
        t.Fatal("expected a timeout error")
    }
    if !strings.Contains(err.Error(), "timeout") {
        t.Errorf("expected a timeout error, got %v", err)
    }
}
```

## Test Helpers

### Assertion Library

We use the standard library only; `testify` is not a dependency of the
project:

```go
if err != nil {
    t.Fatalf("Load config: %v", err)
}
if !errors.Is(err, context.Canceled) {
    t.Fatalf("expected context.Canceled, got %v", err)
}
if !strings.Contains(err.Error(), "timeout") {
    t.Errorf("unexpected error: %v", err)
}
```

### Common Patterns

| Pattern | Usage |
|---------|-------|
| `t.Fatalf` | Fail fast on setup errors |
| `t.Errorf` | Continue on assertion failure |
| `errors.Is(err, target)` | Check a wrapped error |
| `strings.Contains(s, substr)` | String/substring checks |
| `len(x)` | Slice/map length |
| `t.Cleanup(fn)` | Cleanup after test |

## Deterministic Process Tests

Process, signal, and termination tests synchronize on observable
conditions and assert by process identifier only. The shared helpers
live in `internal/testutil` (stdlib-only, regular package importable
from any `*_test.go`); the launcher-specific wrappers live in
`internal/launcher/testhelpers_test.go`. A new process test should need
zero new helper code.

### Starting external processes: `testutil.StartTrappedProcess`

Use `testutil.StartTrappedProcess(t, script)` for every external process
a test signals or terminates. The helper wraps the script as
`sh -c 'trap "" TERM; touch "$TESTUTIL_READY_FILE"; <script>'`, starts it
in its own process group, and returns only after the ready file exists —
which proves the trap is installed. A test that signals the process
after the helper returns can never signal an unprepared process, so it
cannot pass vacuously. Pass the payload only; the helper owns the trap
and the marker. Teardown is owned by a `t.Cleanup` that SIGKILLs exactly
this PID/group; call `proc.Kill()` manually only in escalation scenarios.

```go
proc := testutil.StartTrappedProcess(t, "while :; do :; done")
// proc.PID, proc.PGID, proc.ReadyFile are the only handles to assert on.
```

For trap-less fixtures, use `testutil.WaitForReadyFile(t, path, timeout)`
or the launcher-side `waitForReadyFile` wrapper to synchronize on a
marker file instead of a fixed sleep.

### PID-scoped assertions only

Never match processes by name or command line (`pkill -f`, `pgrep`, or
scanning `/proc/*/cmdline` for a pattern are prohibited). Signals,
kills, and liveness checks are scoped to the exact PID or process group
the test or launcher created:

- `proc.Alive()`, `proc.WaitForGone(t)`, `proc.Kill()` on a
  `testutil.TrappedProcess`
- launcher-side `waitForProcessGone(t, pid)` (polls `IsProcessRunning`)
  and `waitForGroupGone(t, pgid)` (polls the internal group-liveness
  probe), both 10ms poll cadence with a 5s deadline

### PID store assertions

Assert on the persisted store through `testutil` (or the identical
launcher-side wrappers) instead of reloading `PIDStore` ad hoc:

- `testutil.WaitForStoreEntry(t, pidStorePath, name) int` — poll until
  the entry appears; returns its PID
- `testutil.AssertStoreEntryAbsent(t, pidStorePath, name)` — prove a
  store update is persisted
- launcher-side wrappers: `waitForStoreEntry`, `assertStoreEntryAbsent`

### Prohibited synchronization

- **No fixed sleeps as synchronization gates.** Never
  `time.Sleep(...)` to "let the process start", "give the trap time",
  or "wait for the kill". Wait for an observable condition: a ready
  file, a store entry, a channel/callback, a liveness change, or a
  launch return.
- **A 10ms poll inside a deadline loop is fine** — that is a cadence,
  not a gate; every wait must also honor a bounded deadline and fail
  the test with a message when it expires.
- **No name/pattern process matching** (see above).

### Platform-skip convention

- Files whose tests require Linux process inspection or signaling carry
  a `//go:build linux` build tag (for example
  `internal/launcher/processgroup_linux_test.go`).
- Untagged files that contain individual platform-dependent tests skip
  with the uniform message, for example
  `t.Skip("process identity test requires Linux process inspection")`,
  `t.Skip("stop test requires Linux process signaling")`,
  `t.Skip("process group test requires Linux")`.

### Seams for deterministic termination testing

Failure paths are exercised through injected behavior, never through
stubborn real processes:

- `launcher.WithGroupAlive` / `TerminateOptions.groupAlive` — inject
  "group still alive" to run the force-kill escalation branch
- `launcher.WithLockAcquisition` — inject a lock acquisition error or a
  canceled context into the PID store
- `launcher.WithProcessStartTime` — inject the process start-time probe
  (also usable as an observation hook for launched PIDs)
- Fake process trees (see `internal/launcher/terminate_test.go`) replace
  the group-signal and kill primitives entirely

## Coverage Goals

These are aspirational targets, not hard gates. They are monitored by the
coverage job, but nothing in CI or the Makefile enforces them — the CI
coverage step only uploads `coverage.out` as an artifact.

| Package | Target |
|---------|--------|
| config | ≥90% |
| launcher | ≥80% |
| logger | ≥70% |
| Overall | ≥80% |

## CI Test Requirements

- All tests must pass with `-race`
- No flaky tests (tests that sometimes fail)
- Tests must be deterministic
- No external dependencies (network, databases)
- Use `t.TempDir()` for filesystem isolation

## Benchmarking

```go
func BenchmarkLauncher_LaunchAll(b *testing.B) {
    // Setup once
    cfg := createTestConfig(100) // 100 commands
    log := logger.New()
    l := launcher.New(log, cfg)

    b.ResetTimer()
    for i := 0; i < b.N; i++ {
        ctx := context.Background()
        _ = l.LaunchAll(ctx)
    }
}
```

Run: `go test -bench=. -benchmem ./internal/launcher/`

## Test Naming Convention

```
Test<Function>_<Scenario>
Test<Type>_<Method>_<Scenario>

Examples:
TestLoad_ValidConfig
TestLoad_MissingName
TestLauncher_LaunchAll_Simple
TestLauncher_LaunchAll_WithDependencies
TestLauncher_LaunchAll_ContextCancelled
TestDelaySeconds_UnmarshalYAML
TestConfig_TopologicalOrder
```

## Mocking

Prefer real implementations over mocks. For external dependencies:
- Use interfaces in production code
- Provide fake implementations in tests
- Avoid `gomock` or similar frameworks

```go
// In production code
type ProcessStarter interface {
    Start(cmd *exec.Cmd) error
}

// In tests
type fakeStarter struct {
    startFunc func(*exec.Cmd) error
}
func (f *fakeStarter) Start(cmd *exec.Cmd) error {
    return f.startFunc(cmd)
}
```

## Golden Files (If Needed)

For complex output comparison:

```
testdata/
├── golden_config.yaml
└── golden_output.json
```

```go
func TestGoldenConfig(t *testing.T) {
    golden, err := os.ReadFile("testdata/golden_config.yaml")
    if err != nil {
        t.Fatalf("read golden file: %v", err)
    }

    cfg := createTestConfig()
    output, err := yaml.Marshal(cfg)
    if err != nil {
        t.Fatalf("marshal config: %v", err)
    }

    if string(golden) != string(output) {
        t.Errorf("output does not match the golden file:\n%s", output)
    }
}