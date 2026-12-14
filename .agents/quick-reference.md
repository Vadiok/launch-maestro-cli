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
cmd/launch-maestro-cli/main.go    # CLI entry, flags, wiring
internal/config/              # Config types, YAML, validation, topo sort
internal/launcher/            # Process execution, deps, context, signals
internal/logger/              # slog wrapper, JSON output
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