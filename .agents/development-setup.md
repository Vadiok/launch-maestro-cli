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

# Run all tests (no race detector; generates coverage.out)
make test

# Run tests with the race detector and print coverage
make coverage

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
4. `go test -race -coverprofile=coverage.out ./...` - note the race detector runs here and in `make coverage`, not in `make test`
5. `golangci-lint run ./...`
6. `govulncheck ./...` - the `vuln` job, pinned to govulncheck v1.11.0
7. `cross-build` - `go build ./...` for the linux/darwin/windows × amd64/arm64 matrix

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
│   ├── api-package.md         # Public API package guide
│   ├── contributing.md        # PR process
│   ├── dependency-policy.md   # Dependency acceptance and size budget
│   ├── development-setup.md   # This file
│   ├── linting-config.md      # Linter configuration guide
│   ├── process-management.md   # PID/store/stop mechanics
│   ├── quick-reference.md     # Cheat sheet
│   ├── testing-standards.md   # Test patterns and coverage
│   ├── skills/                # Skill helper guides
│   │   ├── add-config-field.md
│   │   ├── autofix-lint.md
│   │   └── debug-process-issues.md
│   └── to-do/
│       ├── BUGS.md            # Defect tracking
│       ├── FEATURES.md        # Enhancement tracking
│       └── REFACTORING.md     # Refactoring roadmap
├── api/                       # Public Go API wrapping config and launcher
│   ├── api.go
│   ├── api_test.go
│   ├── sysproc_unix_test.go
│   └── sysproc_windows_test.go
├── cmd/
│   └── launch-maestro-cli/    # Thin CLI entry point (main.go delegates to internal/cli)
│       ├── main.go
│       ├── main_test.go       # Compatibility shim for the behavioral oracle
│       ├── sysproc_unix_test.go
│       └── sysproc_windows_test.go
├── internal/
│   ├── cli/                   # Subcommands (one file each), flags, PID-store paths, tables, classification
│   │   ├── add.go, remove.go, init.go     # Entry management subcommands
│   │   ├── env.go, list.go, status.go     # Inspection subcommands
│   │   ├── run.go, stop.go, stop_all.go    # Execution/termination subcommands
│   │   ├── validate.go, version.go         # Utility subcommands
│   │   ├── classify.go                     # Error-to-exit-code classification
│   │   ├── cli.go, flags.go, paths.go      # Registry, flags, PID-store path helper
│   │   ├── table.go                        # Ragged-row-safe table rendering
│   │   └── *_test.go                       # Per-file tests
│   ├── config/                # Config types, YAML, validation, topo sort
│   │   ├── config.go, config_test.go
│   │   ├── durations.go, durations_test.go   # Seconds duration parser
│   │   ├── env.go, env_test.go               # ${VAR:-default} expansion
│   │   ├── shell.go, shell_test.go           # Shell parsing
│   │   └── shell_unix.go, shell_windows.go   # Platform shell resolution (+ tests)
│   ├── launcher/              # Core execution and process management
│   │   ├── launcher.go, launcher_test.go
│   │   ├── terminate.go, terminate_test.go, termination_matrix_test.go  # Unified termination
│   │   ├── pidstore.go, pidstore_test.go    # PID store
│   │   ├── filelock_unix.go, filelock_windows.go, filelock_other.go  # File locking
│   │   ├── procid_darwin.go, procid_linux.go, procid_windows.go, procid_other.go
│   │   ├── shellcmd_other.go, shellcmd_windows.go  # Shell command setup
│   │   ├── shellwarn.go, shellwarn_other.go, shellwarn_windows.go, shellwarn_test.go
│   │   ├── sysproc_darwin.go, sysproc_linux.go, sysproc_otherunix.go, sysproc_unix.go, sysproc_windows.go (+ tests)
│   │   └── interrupt_test.go, processgroup_linux_test.go, testhelpers_test.go
│   ├── logger/                # Logging abstraction
│   │   └── logger.go, logger_test.go
│   └── testutil/              # Shared stdlib-only test helpers (deterministic process tests)
│       ├── trapped_process.go, trapped_process_test.go
│       ├── trapped_process_unix.go, trapped_process_windows.go
│       └── wait.go, wait_test.go
├── specs/                     # spec-kit feature specifications (001-015)
├── .specify/                  # spec-kit configuration, extensions, scripts, templates, manifests
├── .github/
│   ├── workflows/
│   │   ├── ci.yml             # fmt-check, build, vet, test -race, lint, vuln, cross-build
│   │   └── release.yml        # Tag-triggered build matrix and GitHub Release
│   └── dependabot.yml
├── .golangci.yml              # Linter configuration
├── .opencode/commands/        # Generated mirror: spec-kit commands (do not hand-edit)
├── .qwen/commands/            # Generated mirror: spec-kit commands (do not hand-edit)
├── Dockerfile / .dockerignore
├── go.mod / go.sum            # Go module files
├── Makefile                   # Build automation
├── config.example.yaml        # Example configuration
├── LICENSE
├── bin/                       # Build output (gitignored)
└── README.md                  # User documentation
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

After the tag is pushed, the `.github/workflows/release.yml` workflow takes
over: it cross-compiles the binary for the linux/darwin/windows ×
amd64/arm64 matrix (UPX-compressing the Linux builds and smoke-testing
linux-amd64), uploads the artifacts, and creates the GitHub Release with
them attached.

## Generated command mirrors

`.opencode/commands/` and `.qwen/commands/` are generated mirrors of a
single source: the spec-kit CLI core commands plus the extension commands
under `.specify/extensions/{assess,bug,worktrees}/commands/`. They must
never be hand-edited; regenerate them from the source instead.

The SHA-256 manifests `.specify/integrations/opencode.manifest.json` and
`.specify/integrations/qwen.manifest.json` are the record of truth for what
each mirror should contain.

Note the reported state (not drift): the 11 extension commands
(`speckit.assess.*`, `speckit.bug.*`, `speckit.worktrees.*`) are installed
only in the opencode mirror, consistent with what the manifests record.
