# Development Setup Guide

## Quick Start

```bash
# Clone and enter project
git clone <repo-url>
cd launch-maestro-cli

# Install dev tools (the pinned linter bundles gofumpt, goimports and gci)
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0

# Verify setup
make test
make lint
make build
```

## Required Tools

| Tool | Version | Install Command |
|------|---------|-----------------|
| Go | 1.27.5 | [go.dev](https://go.dev/dl/) |
| golangci-lint | v2.15.0 (CI pin) | `go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0` |
| goimports | optional | Bundled in golangci-lint; install separately only for editor integration |

## Common Commands (via Makefile)

```bash
# Build the binary
make build

# Run all tests with race detector
make test

# Run linter (golangci-lint)
make lint

# Format code (gofumpt, goimports, gci grouping)
make fmt

# Verify formatting without writing files (what CI runs)
make fmt-check

# Static analysis (go vet)
make vet

# Tidy dependencies
make tidy

# Clean build artifacts
make clean

# Install to GOPATH/bin
make install

# Run with config (example)
make run ARGS="-config config.example.yaml"
```

## CI Pipeline

All checks must pass:
1. `make fmt-check` - formatting (gofumpt, goimports, gci); the `lint` job runs this before the linter
2. `go build ./...`
3. `go vet ./...`
4. `go test -race -coverprofile=coverage.out ./...`
5. `golangci-lint run ./...`

## Pre-commit Checklist

```bash
make fmt && make fmt-check && make vet && make test && make lint
```

## IDE Configuration

### VS Code (Recommended)

Install extensions:
- `golang.go` (official Go extension)
- Configure `settings.json`:
```json
{
  "go.formatTool": "gofumpt",
  "go.lintTool": "golangci-lint",
  "go.lintFlags": ["--config=.golangci.yml"],
  "editor.formatOnSave": true,
  "editor.codeActionsOnSave": {
    "source.organizeImports": "explicit"
  }
}
```
`gofumpt` is the enforced formatter. The standard also applies `gci` import grouping, which
format-on-save does not do, so run `make fmt` before committing and `make fmt-check` to confirm.

### GoLand / IntelliJ

- Enable `gofumpt` formatting and import optimization on save
- Configure golangci-lint as external tool
- Run `make fmt` before committing: the standard also applies `gci` import grouping

## Project Structure Details
 
```
launch-maestro-cli/
├── AGENTS.md              # AI agent instructions
├── .agents/
│   ├── development-setup.md   # This file
│   ├── quick-reference.md     # Project structure quick reference
│   ├── process-management.md  # PID/store/stop mechanics
│   ├── skills/                # Skill helper guides
│   │   ├── autofix-lint.md
│   │   ├── add-config-field.md
│   │   └── debug-process-issues.md
│   └── to-do/
│       ├── BUGS.md            # Defect tracking
│       └── FEATURES.md        # Enhancement tracking
├── api/                       # Public Go API wrapping config and launcher
│   ├── api.go
│   └── api_test.go
├── cmd/
│   └── launch-maestro-cli/    # Thin CLI entry point (main.go delegates to internal/cli)
│       └── main.go
├── internal/
│   ├── cli/                   # Subcommands (one file each), flags, classification
│   │   ├── cli.go
│   │   └── classify.go
│   ├── config/                # Config types, YAML, validation, topo sort
│   │   ├── config.go
│   │   └── config_test.go
│   ├── launcher/              # Core execution logic
│   │   ├── launcher.go
│   │   └── launcher_test.go
│   └── logger/                # Logging abstraction
│       └── logger.go
├── .golangci.yml              # Linter configuration
├── go.mod / go.sum            # Go module files
├── Makefile                   # Build automation
├── config.example.yaml        # Example configuration
├── bin/                       # Build output (gitignored)
├── README.md                  # User documentation
```

## Adding New Features

### 1. New Config Field

1. Add field to `internal/config/config.go` Command struct
2. Add YAML tag
3. Update validation in `validate()`
4. Add default in `setDefaults()` if needed
5. Add test in `config_test.go`

### 2. New Launcher Behavior

1. Modify `internal/launcher/launcher.go`
2. Keep changes in `launchCommand()` or add helper methods
3. Add test in `launcher_test.go`
4. Use context for cancellation

### 3. New Package

1. Create `internal/newpkg/`
2. Add `newpkg.go` with public API
3. Add `newpkg_test.go`
4. Import in `internal/cli` (the CLI behavior) or `cmd/launch-maestro-cli/main.go` (the wiring) if needed

## Debugging

### Run with Delve

```bash
# Build with debug symbols
go build -gcflags="all=-N -l" -o bin/launch-maestro-cli ./cmd/launch-maestro-cli

# Debug with dlv
dlv exec bin/launch-maestro-cli -- -config config.yaml
```

### Verbose Logging

```bash
# The logger uses JSON output by default
./bin/launch-maestro-cli -config config.yaml 2>&1 | jq
```

## Profiling

```bash
# CPU profile
go test -cpuprofile=cpu.prof -bench=. ./internal/launcher/
go tool pprof cpu.prof

# Memory profile
go test -memprofile=mem.prof -bench=. ./internal/launcher/
go tool pprof mem.prof
```

## Dependency Management

```bash
# Add dependency
go get github.com/some/pkg@v1.2.3

# Update all
go get -u ./...
go mod tidy

# Verify
go mod verify
```

## Release Process

The release is done with the `release` target of the Makefile: it validates
the version, checks that the working tree is clean, runs the tests and the
linter, creates the tag and pushes the branch and the tag.

```bash
# Create and push the release v1.0.0
make release TAG=v1.0.0

# The same, the `v` is added automatically
make release VERSION=1.0.0

# Show what would happen without pushing anything
make release-dry TAG=v1.0.0
```

The version of the binary comes from the git tag (`make build` uses
`git describe`), so it does not have to be updated in the source.

The GoReleaser (if configured) will handle cross-compilation and GitHub release.
