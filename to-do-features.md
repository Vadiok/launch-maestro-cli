# To-Do / Feature Requests

This file lists features and improvements identified during the code review that are **not bugs** — they are new functionality or enhancements. They are tracked here for future work.

## Launcher / Process Management

### Graceful shutdown for detached processes
**Description:** Add a `stop` / `stop-all` command and track PIDs of detached processes so they can be stopped after the CLI exits.
**Why:** Currently there is no way to stop processes launched with `detach: true` once the CLI has exited.

### Real detach (setsid, stdio redirection)
**Description:** Use `Setsid: true` in `SysProcAttr` and redirect stdin/stdout/stderr to `/dev/null` (or a log file) for detached processes.
**Why:** `Setpgid` alone does not fully detach a process from the terminal — it still receives `SIGHUP` on terminal close and may get `SIGPIPE`/`EIO` when writing to closed stdio.

### Kill process group on timeout/cancel
**Description:** For non-detached processes, kill the whole process group (`syscall.Kill(-pid, ...)`) instead of just the leader, so shell children (`sleep 100`, pipelines) do not become orphans.
**Why:** Currently `c.Process.Kill()` kills only the shell (`sh`), leaving its children running.

### Fail-fast policy
**Description:** Decide whether a failed dependency should cancel its dependents. Currently dependents still start after a dependency fails.
**Why:** The current behavior may be surprising — users might expect dependent commands to be skipped if their dependency fails.

## Config / Validation

### Health-check for dependencies
**Description:** Add `health_check` configuration (command, interval, timeout) so `depends_on` waits for readiness, not just process start.
**Why:** `depends_on` currently only waits for the process to launch, not for it to be ready to serve requests.

### Unknown YAML fields rejection
**Description:** Use `yaml.NewDecoder` with `KnownFields(true)` so typos like `depend_on` instead of `depends_on` are caught.
**Why:** Unknown fields are silently ignored today, which can lead to confusing behavior.

### Timeout with detach: true warning
**Description:** Emit a validation warning when `timeout` is set together with `detach: true`, since timeout is ignored for detached processes.
**Why:** Users may set `timeout` expecting it to apply, but it has no effect for detached commands.

### Atomic config Save with safer permissions
**Description:** Write to a temp file + `os.Rename`, use `0600` permissions (config may contain secrets in `env`), and `MkdirAll` for parent directories.
**Why:** A crash mid-write can leave a corrupt config file; `0644` is too permissive for files containing secrets.

### RemoveCommand cascade option
**Description:** Add `--cascade` to remove a command together with all commands that depend on it.
**Why:** Currently `RemoveCommand` errors if other commands depend on the target; a cascade option would make the UX friendlier.

## Logger

### Text log format option
**Description:** Add support for `slog.NewTextHandler` alongside `slog.NewJSONHandler` for human-readable output during development.
**Why:** JSON is great for production but less convenient for local debugging.

### Logger options architecture
**Description:** Decouple the singleton from options so `WithWriter` / `WithLevel` / `WithFields` compose predictably and do not reset previously set options.
**Why:** Currently `WithWriter` creates a new handler with `nil` options, discarding previously applied options.

### Logger singleton vs DI contradiction
**Description:** Decide whether `logger` should be a package-level singleton or a pure DI package (`New(w, opts)` without global state).
**Why:** The current mix of global state and functional options is confusing for library consumers (e.g., the public `api` package).

## CLI / UX

### Commands: list, status, validate
**Description:** Add `list` (show commands), `status` (show running processes), and `validate` (validate config without running).
**Why:** Useful for managing and debugging configurations without launching anything.

### Default config path
**Description:** Default to `./launch-maestro.yaml` when `-config` is not provided, matching the `init` command default.
**Why:** Users should not be forced to pass `-config` for the most common case.

### Inherit global `-config` for subcommands
**Description:** Make `add`/`remove` inherit the global `-config` value instead of requiring their own flag.
**Why:** Currently `launch-maestro-cli -config x.yaml add ...` silently loses the global `-config`.

### `--args` shlex parsing
**Description:** Replace comma-split with shell-like argument parsing (e.g. `mattn/go-shellwords`) so arguments with spaces/commas can be passed.
**Why:** Currently `"a, b, c"` produces `["a", " b", " c"]` and arguments with commas are impossible.

### `version` as subcommand
**Description:** Add `version` subcommand in addition to the `--version` flag.
**Why:** More conventional CLI interface.

## API (public `api` package)

### Logger injection in Runner
**Description:** Add `WithLogger(*slog.Logger)` / `WithWriter(io.Writer)` options to `NewRunner`, defaulting to discard.
**Why:** GUI consumers (e.g., Wails) need to route logs to their own UI, not stderr.

### Config copy for race safety
**Description:** Copy the config in `NewRunner` or document immutability, to avoid data races if the GUI edits the config while `Run` is active.
**Why:** `Runner` stores a pointer to the user's config.

### Validate / Order / Stop / StopAll
**Description:** Add `Validate(cfg)`, `Order(cfg)` (preview launch plan), `Stop(name)` / `StopAll()` by PID, and start/stop callbacks for UI progress.
**Why:** GUI consumers need these to build a visual launcher.

## Build / CI / Release

### CI workflow on push/PR
**Description:** Add `.github/workflows/ci.yml` with `go test -race`, `go vet`, `golangci-lint`, coverage, and `govulncheck`.
**Why:** Currently CI only runs on tags (release); pull requests are not checked.

### golangci-lint v2 migration
**Description:** Migrate `.golangci.yml` from the deprecated v1 format to v2 with an explicit linter list instead of `enable-all: true`.
**Why:** `enable-all: true` breaks on every linter update; several keys (`skip-dirs`, `check-shadowing`, `output.format`, `exhaustivestruct`) are deprecated/removed.

### Release improvements
**Description:** Add `sha256sums.txt`, `-trimpath` (already added to workflow), `go-version-file: go.mod`, disable UPX for darwin (Gatekeeper/signing), align asset names with binary name (`launch-maestro-cli`).
**Why:** Current release assets are named `launch-maestro-*` while the tool is `launch-maestro-cli`; UPX on macOS binaries can break Gatekeeper.

### LICENSE file
**Description:** Add an MIT `LICENSE` file (README claims MIT but no LICENSE exists).
**Why:** Required for legal clarity on redistribution.

### Lower minimum Go version
**Description:** Reduce `go 1.27` to `go 1.21` or `go 1.16` since the code only uses `slog` (1.21) and `signal.NotifyContext` (1.16).
**Why:** A lower minimum widens the audience for `go install`.

### Makefile improvements
**Description:** Add `coverage`, `cross-build`, and `docker-build` targets.
**Why:** Convenience for developers and CI.