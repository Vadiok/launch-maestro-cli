# Module Map

One row per Go package in the module. Package inventory matches `go list ./...` (7 packages).

| package | responsibility | key files |
| --- | --- | --- |
| `api/` | Public Go API wrapping `config` and `launcher` for external consumers | `api.go`, `api_test.go`, `sysproc_unix_test.go`, `sysproc_windows_test.go` |
| `cmd/launch-maestro-cli/` | Thin CLI entry point: injects build info, delegates to `internal/cli.Run`, keeps the behavioral-oracle compatibility shim | `main.go`, `main_test.go` |
| `internal/cli/` | Subcommand registry (one file per subcommand), flag registration, PID-store path construction, ragged-row-safe table rendering, exit-code classification | `cli.go`, `add.go`, `remove.go`, `run.go`, `status.go`, `stop.go`, `stop_all.go`, `list.go`, `validate.go`, `version.go`, `init.go`, `env.go`, `classify.go`, `flags.go`, `paths.go`, `table.go` |
| `internal/config/` | Pure data structures, YAML parsing, validation, topological sort | `config.go`, `durations.go`, `env.go`, `shell.go`, `shell_unix.go`, `shell_windows.go` |
| `internal/launcher/` | Process execution, PID store, termination and signal management, platform-specific process-group handling | `launcher.go`, `pidstore.go`, `terminate.go`, `filelock_unix.go`, `filelock_windows.go`, `filelock_other.go`, `procid_linux.go`, `procid_darwin.go`, `procid_windows.go`, `procid_other.go`, `sysproc_*.go`, `shellcmd_*.go`, `shellwarn*.go` |
| `internal/logger/` | Centralized structured logging (slog-based, JSON output) | `logger.go` |
| `internal/testutil/` | Shared stdlib-only test helpers for deterministic process tests | `trapped_process.go`, `wait.go`, `trapped_process_unix.go`, `trapped_process_windows.go` |
