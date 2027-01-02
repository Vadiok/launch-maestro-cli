# Launch Maestro - AI Agent Instructions

## Project Overview

**Launch Maestro** is a Go CLI tool for parallel command execution from YAML configuration. It launches processes in detached mode with support for dependencies, delays, timeouts, and environment variables.

- **Module:** `github.com/vadiok/launch-maestro-cli`
- **Go Version:** 1.27.5 (as declared in `go.mod`)
- **Main Binary:** `github.com/vadiok/launch-maestro-cli/cmd/launch-maestro-cli/main.go`

---

## Core Rules

### 1. Language Standard
- **ALL comments, documentation, and error messages MUST be in English**
- No Russian or other language comments in source code
- Variable names, function names, and types remain in English (standard Go practice)

### 2. Modular Architecture
The project follows a modular package structure:

```
api/            # Public Go API wrapping config and launcher for external consumers

internal/
├── cli/        # Subcommands (one file each), flag registration, PID-store
│               # path helper, table rendering, exit-code classification
├── config/     # Configuration loading, validation, topological sorting
├── launcher/   # Command execution, process management, dependency handling
├── logger/     # Structured logging (slog-based)
└── testutil/   # Shared test helpers (deterministic process tests, stdlib-only)

cmd/
└── launch-maestro-cli/  # Thin CLI entry point and wiring only
```

**Package Responsibilities:**
- `api` - Public Go API wrapping `config` and `launcher` for external consumers
- `cli` - Subcommand registry (one file per subcommand), flag registration, the single PID-store path construction site, ragged-row-safe table rendering, and the single error-to-exit-code classification
- `config` - Pure data structures, YAML parsing, validation, topological sort
- `launcher` - Process execution, context handling, signal management
- `logger` - Centralized logging with JSON output
- `internal/testutil` - Shared test helpers for deterministic process tests (stdlib-only, regular package importable by `launcher`/`cli`/`cmd` tests); see [.agents/testing-standards.md](.agents/testing-standards.md)
- `cmd/launch-maestro-cli` - Thin entry point: injects the build information, delegates to `internal/cli.Run`, and keeps the compatibility shim for the unmodified behavioral oracle (`main_test.go`)

### 3. Code Style
- Follow standard Go conventions (Effective Go, Go Code Review Comments)
- Format with `make fmt`: `gofumpt`, `goimports` with `github.com/vadiok/launch-maestro-cli` as the local import prefix, and `gci` import grouping (`standard`, third-party, project)
- Verify with `make fmt-check` before committing; it fails on any deviation and never writes files
- Run `golangci-lint` before committing (see `.golangci.yml`, the authoritative formatting and linting configuration); it reports formatter findings, and the CI `lint` job runs `make fmt-check` before the linter
- Prefer explicit error handling over panics
- Use `context.Context` for cancellation/timeouts

---

## Detailed Instructions (in `.agents/`)

| Topic | File |
|-------|------|
| Development Setup, Workflow, Commands, CI Pipeline | [.agents/development-setup.md](.agents/development-setup.md) |
| Testing Standards, Patterns, Coverage | [.agents/testing-standards.md](.agents/testing-standards.md) |
| Linting Configuration, Enabled/Disabled Linters | [.agents/linting-config.md](.agents/linting-config.md) |
| Contribution Guidelines, PR Process | [.agents/contributing.md](.agents/contributing.md) |
| Quick Reference Cheat Sheet | [.agents/quick-reference.md](.agents/quick-reference.md) |
| Process Management (PIDStore, stop) | [.agents/process-management.md](.agents/process-management.md) |
| Public API Package | [.agents/api-package.md](.agents/api-package.md) |
| Dependency Policy & Size Budget | [.agents/dependency-policy.md](.agents/dependency-policy.md) |
| Module Map (packages, responsibilities, key files) | [.agents/module-map.md](.agents/module-map.md) |

---

## Project-Specific Guidelines

### Error Messages
```go
// ✓ English, descriptive, wrapped
return fmt.Errorf("failed to load config from %s: %w", path, err)

// ✗ Russian or non-descriptive
return fmt.Errorf("error loading config")
```

### Logging
```go
// Use structured logging with slog
log.Info("command started", "name", cmd.Name, "pid", pid)
log.Error("command failed", "name", cmd.Name, "error", err)
```

### Dependencies
- New dependencies are permitted only per [.agents/dependency-policy.md](.agents/dependency-policy.md) (acceptance criteria, size baseline, 200 KB budget)

### Configuration
- YAML config parsed via `gopkg.in/yaml.v3`
- Duration fields use a custom seconds parser (`config.ParseDurationSeconds`) with range validation; accepts numbers or strings with seconds (e.g. `1.5`, `"0.25"`), rejects NaN, Inf, and negative values
- Environment variable expansion uses a custom expander (`${VAR:-default}`, `${VAR:?msg}`, `$$`), not `os.ExpandEnv`
- Defaults: `detach=true`, `shell=false`

### Concurrency
- Use `sync.WaitGroup` for parallel command execution
- Channel for error collection (`errCh`)
- Mutex for shared state (`pids` map)
- Context propagation for cancellation

---

## File-Specific Instructions

See also:
- [.agents/development-setup.md](.agents/development-setup.md) - Detailed development setup
