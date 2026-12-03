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
# All tests with race detector
make test
# or
go test -race -v ./...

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
func TestDuration_UnmarshalYAML(t *testing.T) {
    tests := []struct {
        name     string
        input    string
        expected time.Duration
        wantErr  bool
    }{
        {"milliseconds", "100ms", 100 * time.Millisecond, false},
        {"seconds", "1s", 1 * time.Second, false},
        {"compound", "1m30s", 90 * time.Second, false},
        {"zero", "0", 0, false},
        {"invalid", "invalid", 0, true},
    }

    for _, tc := range tests {
        t.Run(tc.name, func(t *testing.T) {
            var d Duration
            node := &yaml.Node{Kind: yaml.ScalarNode, Value: tc.input}
            err := d.UnmarshalYAML(node)

            if tc.wantErr {
                assert.Error(t, err)
            } else {
                assert.NoError(t, err)
                assert.Equal(t, tc.expected, d.Duration)
            }
        })
    }
}
```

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
    require.NoError(t, os.WriteFile(configPath, []byte(yamlContent), 0644))

    cfg, err := config.Load(configPath)
    require.NoError(t, err)

    log := logger.New()
    l := launcher.New(log, cfg)

    ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
    defer cancel()

    require.NoError(t, l.LaunchAll(ctx))

    pids := l.GetPIDs()
    assert.Len(t, pids, 1)
    assert.Contains(t, pids, "sleep-1")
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
    go func() {
        time.Sleep(10 * time.Millisecond)
        cancel()
    }()

    err := l.LaunchAll(ctx)
    require.Error(t, err)
    assert.Equal(t, context.Canceled, err)
}
```

### 4. Timeout Tests

```go
func TestLauncher_Timeout(t *testing.T) {
    yamlContent := `
commands:
  - name: "sleep-long"
    cmd: "sleep"
    args: ["100"]
    timeout: "50ms"
    detach: false
`
    // ... setup ...

    ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
    defer cancel()

    err := l.LaunchAll(ctx)
    require.Error(t, err)
    assert.Contains(t, err.Error(), "timeout")
}
```

## Test Helpers

### Assertion Library

We use standard library assertions. Consider `testify` if needed:

```go
import (
    "testing"
    "github.com/stretchr/testify/assert"
    "github.com/stretchr/testify/require"
)
```

### Common Patterns

| Pattern | Usage |
|---------|-------|
| `require.NoError(t, err)` | Fail fast on setup errors |
| `assert.Equal(t, expected, actual)` | Continue on assertion failure |
| `assert.Contains(t, s, substr)` | String/substring checks |
| `assert.Len(t, slice, n)` | Slice/map length |
| `t.Cleanup(fn)` | Cleanup after test |

## Coverage Goals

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
TestDuration_UnmarshalYAML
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
    require.NoError(t, err)

    cfg := createTestConfig()
    output, err := yaml.Marshal(cfg)
    require.NoError(t, err)

    assert.Equal(t, string(golden), string(output))
}