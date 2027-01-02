# Quick Reference - Launch Maestro

## Essential Commands

```bash
# Development cycle
make fmt && make vet && make test && make lint

# Build & run
make build
./bin/launch-maestro-cli -config config.yaml

# Version info
./bin/launch-maestro-cli -version
```

## Project Structure

```
api/                          # Public Go API wrapping config and launcher
cmd/launch-maestro-cli/       # Thin CLI entry point and wiring (delegates to internal/cli)
internal/cli/                 # Subcommands, flags, PID-store path, tables, exit-code classification
internal/config/              # Config types, YAML, validation, topo sort
internal/launcher/            # Process execution, deps, context, signals
internal/logger/              # slog wrapper, JSON output
internal/testutil/            # Shared test helpers (trapped_process.go, wait.go,
                              # trapped_process_{unix,windows}.go)
```

## Key Types

```go
// Config (internal/config/config.go)
type Command struct {
    Name        string            `yaml:"name"`
    Cmd         string            `yaml:"cmd"`
    Args        StringOrList      `yaml:"args,omitempty"`
    Env         map[string]string `yaml:"env,omitempty"`
    CWD         string            `yaml:"cwd,omitempty"`
    Delay       DelaySeconds      `yaml:"delay,omitempty"`
    Timeout     TimeoutSeconds    `yaml:"timeout,omitempty"`
    DependsOn   StringOrList      `yaml:"depends_on,omitempty"`
    HealthCheck *HealthCheck      `yaml:"health_check,omitempty"`
    Detach      *bool             `yaml:"detach,omitempty"`  // default: true
    Shell       bool              `yaml:"shell,omitempty"`   // default: false
    ShellPath   string            `yaml:"shell_path,omitempty"` // default: /bin/sh, cmd.exe on Windows
}

// DelaySeconds and TimeoutSeconds wrap time.Duration with YAML
// unmarshaling; TimeoutSeconds is an alias of DelaySeconds.
```

## Common Tasks

| Task | Location |
|------|----------|
| Add config field | `internal/config/config.go` + validation |
| Change launch logic | `internal/launcher/launcher.go` |
| Add logging | Use `logger.New()` → `log.Info/Error/...` |
| New test | `*_test.go` in same package |

## Behavior Contracts

| Situation | Contract | Code |
|-----------|----------|------|
| Shell mode, Unix-like | `/bin/sh -c`, single-quoted arguments, `$SHELL` never consulted | `internal/config/shell_unix.go` |
| Shell mode, Windows | `cmd.exe /S /C` with C-runtime argument encoding plus caret escaping, payload set as the raw `SysProcAttr.CmdLine` | `internal/config/shell_windows.go`, `internal/config/shell.go`, `internal/launcher/shellcmd_windows.go` |
| Shell mode, percent references | warning naming the argument position and the reference before the start; the run continues | `internal/launcher/shellwarn.go` |
| Stop of an unverifiable or reused process | nothing is signaled, the command is reported as not stopped | `internal/launcher/pidstore.go` |
| `--force-unverified` / `StopUnverified` | signals after a loud warning | `internal/launcher/pidstore.go`, `internal/cli/stop.go` |
| Interrupted run | no process starts after the interruption, every skipped command is named once in the log and in the error, exit status 1 | `internal/launcher/launcher.go` |

## Test Patterns

```go
// Temp config file
tmpDir := t.TempDir()
configPath := filepath.Join(tmpDir, "config.yaml")
os.WriteFile(configPath, []byte(yamlContent), 0644)

// Context with timeout
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

// Race detector
go test -race ./...
```

## Linting

```bash
make lint
# or
golangci-lint run ./...
```

Key linters: `staticcheck`, `govet`, `errcheck`, `revive`, `gocyclo`, `misspell`

## Error Messages

```go
// ✓ English, wrapped
return fmt.Errorf("failed to load config: %w", err)

// ✗ Non-English or unwrapped
return errors.New("ошибка")
```

## Logging

```go
log := logger.New()
log.Info("starting command", "name", cmd.Name, "pid", pid)
log.Error("command failed", "name", cmd.Name, "error", err)
```

## Dependencies

```bash
go get github.com/pkg@version
go mod tidy
```

## Release

```bash
# Creates the tag, runs the tests and the linter, and pushes the branch
# and the tag. VERSION= is accepted as well, the `v` is added automatically.
make release TAG=v1.0.0
make release VERSION=1.0.0

# Show what would happen without pushing anything
make release-dry TAG=v1.0.0
```