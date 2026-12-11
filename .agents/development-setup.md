# Development Setup Guide

## Quick Start

```bash
# Clone and enter project
git clone <repo-url>
cd launch-maestro-v2

# Install dev tools
make install-tools  # installs golangci-lint, goimports

# Verify setup
make test
make lint
make build
```

## Required Tools

| Tool | Version | Install Command |
|------|---------|-----------------|
| Go | 1.23+ | [go.dev](https://go.dev/dl/) |
| golangci-lint | latest | `go install github.com/golangci/golangci-lint/cmd/golangci-lint@latest` |
| goimports | latest | `go install golang.org/x/tools/cmd/goimports@latest` |

## Common Commands (via Makefile)

```bash
# Build the binary
make build

# Run all tests with race detector
make test

# Run linter (golangci-lint)
make lint

# Format code (gofmt + goimports)
make fmt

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
1. `go build ./...`
2. `go vet ./...`
3. `go test -race -coverprofile=coverage.out ./...`
4. `golangci-lint run ./...`

## Pre-commit Checklist

```bash
make fmt && make vet && make test && make lint
```

## IDE Configuration

### VS Code (Recommended)

Install extensions:
- `golang.go` (official Go extension)
- Configure `settings.json`:
```json
{
  "go.formatTool": "goimports",
  "go.lintTool": "golangci-lint",
  "go.lintFlags": ["--config=.golangci.yml"],
  "editor.formatOnSave": true,
  "editor.codeActionsOnSave": {
    "source.organizeImports": "explicit"
  }
}
```

### GoLand / IntelliJ

- Enable "Go fmt" and "Go imports" on save
- Configure golangci-lint as external tool

## Project Structure Details

```
launch-maestro-v2/
├── AGENTS.md              # AI agent instructions (this file)
├── DEVELOPMENT.md         # This file
├── CONTRIBUTING.md        # Contribution guidelines
├── TESTING.md             # Testing conventions
├── .golangci.yml          # Linter configuration
├── go.mod / go.sum        # Go module files
├── Makefile               # Build automation
├── config.example.yaml    # Example configuration
├── bin/                   # Build output (gitignored)
├── cmd/
│   └── launch-maestro-cli/    # CLI entry point
│       └── main.go
├── internal/
│   ├── config/            # Config package (exported types)
│   │   ├── config.go
│   │   └── config_test.go
│   ├── launcher/          # Core execution logic
│   │   ├── launcher.go
│   │   └── launcher_test.go
│   └── logger/            # Logging abstraction
│       └── logger.go
└── README.md              # User documentation (Russian)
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
4. Import in `cmd/launch-maestro-cli/main.go` if needed

## Debugging

### Run with Delve

```bash
# Build with debug symbols
go build -gcflags="all=-N -l" -o bin/launch-maestro ./cmd/launch-maestro-cli

# Debug with dlv
dlv exec bin/launch-maestro-cli -- -config config.yaml
```

### Verbose Logging

```bash
# The logger uses JSON output by default
./bin/launch-maestro -config config.yaml 2>&1 | jq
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

1. Update version in `cmd/launch-maestro-cli/main.go` (or use ldflags)
2. Tag release: `git tag v1.0.0`
3. Build: `make build`
4. Test binary: `./bin/launch-maestro-cli -version`
5. Push tag: `git push origin v1.0.0`

The GoReleaser (if configured) will handle cross-compilation and GitHub release.