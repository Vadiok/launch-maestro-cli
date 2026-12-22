# Implementation Plan: Fix Remaining Code-Review Bugs

**Branch**: `006-fix-review-bugs` | **Date**: 2026-12-18 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/006-fix-review-bugs/spec.md`

## Summary

The code review of this project left seven confirmed defects open (BUG-4 … BUG-10 of
`.agents/to-do/BUGS.md`). They fall into three areas, and each area is fixed at the place
where the defect actually lives:

1. **Environment expansion** (BUG-4). The expansion of `${VAR}` is delegated to
   `os.Expand`, which knows nothing about the shell forms the tool promises. The
   `:?` form works only because the tool re-parses the captured name by hand, and
   every other form — including the documented `${VAR:-default}` — is treated as a
   variable whose *name* happens to contain a colon, so it expands to an empty
   string and produces a misleading "variable "VAR:-default" is not set" warning.
   The fix replaces the name-based re-parsing with a scanner that recognizes the
   reference forms itself: `${VAR}`, `$VAR`, `${VAR:-default}` and `${VAR:?message}`.
   The default is used when the variable is unset or empty, a default may contain
   further references that are resolved only when the default is actually used, and
   every other form is reported by a warning that names the form instead of a
   variable that does not exist. The configuration still loads and the run continues.

2. **Shell invocation** (BUG-5, BUG-9). Shell mode quotes the arguments with rules
   that belong to a different parser than the one that reads them: on Windows the
   arguments are escaped for the C runtime's argument parser, but they are read by
   `cmd.exe`, which has no backslash escape at all — so an embedded quote ends the
   quoted region and a following `&` starts a second command. On Unix the shell is
   taken from `$SHELL`, so the behavior of a configuration depends on the login
   shell of the user. The fix builds the Windows command line with one encoder that
   serves both parsers (the C runtime rules for the program, `cmd.exe`'s own escape
   for the metacharacters), and it makes the shell an explicit, per-command choice
   (`shell_path`) with a documented default (`/bin/sh` on Unix, `cmd.exe` on
   Windows) instead of the login shell of the user.

3. **Process tracking and stopping** (BUG-6, BUG-7, BUG-8, BUG-10). The tracking
   file is protected by a mutex that only guards one process, so two invocations
   that write it at the same time lose each other's entries. The identity of a
   tracked process is checked with a function that returns a PID, and the signal
   is sent to that PID a moment later — a window in which the PID can be taken
   over by an unrelated process. An entry written by an older version of the tool
   carries no start time, and such an entry passes the identity check whenever the
   PID is merely alive. Finally, a run that is interrupted while it waits for a
   dependency drops the command silently and still reports success. The fix adds
   an advisory lock on a separate lock file that covers the read-modify-write of
   the tracking file, pins the process instance before it is signaled (a `pidfd` on
   Linux, a process handle on Windows, the start-time comparison everywhere else),
   refuses to signal an entry whose identity cannot be verified unless the user
   asks for it explicitly, and reports every command that an interrupted run did
   not start.

The public `api` package gains only additive changes, the configuration schema
gains one field, and the command line gains two flags. Everything else keeps its
current contract. The work is delivered as uncommitted changes.

## Technical Context

**Language/Version**: Go 1.27.5 (the version declared in `go.mod`; the linter runs
with `run.go: "1.27"`)

**Primary Dependencies**: `gopkg.in/yaml.v3` (YAML parsing), `github.com/mattn/go-shellwords`
(argument splitting), `golang.org/x/sys` (OS-specific syscall access) — the three
approved modules of `go.mod`. The feature adds none: the advisory file lock, the
`pidfd` calls and the Windows process handle all come from `golang.org/x/sys`, which
is already a direct dependency.

**Storage**: files — one YAML configuration per invocation, the tracking file
`<config>.pids.json`, and the new lock file `<config>.pids.json.lock` that
accompanies it. No database, no cache.

**Testing**: Go standard `testing` with the race detector, table-driven tests named
`Test<Function>_<Scenario>`, `t.TempDir()` for filesystem isolation, no third-party
assertion library. The parts of the feature that only exist on Windows are covered
by two layers: the encoding logic itself is platform-independent and is unit-tested
on every platform, and an additional Windows-only test verifies the result against
the real `CommandLineToArgvW` parser and against a real child process.

**Target Platform**: Linux, macOS and Windows on amd64 and arm64. The change adds
build-tagged files for the platform-specific process handling
(`pidfd` on Linux, process handles on Windows) and keeps the shared logic in
platform-independent files.

**Project Type**: CLI, plus the public `api` library package

**Performance Goals**: no latency path. The tracking file is written once per
launched command and read once per stop; the file lock adds one `flock`/`LockFileEx`
call per write. The expansion scanner is linear in the length of the value it
expands.

**Constraints**: no new runtime or test dependency (FR-021 requires an automated
check for every defect, and the constitution forbids a second YAML implementation
and any assertion framework); the exported surface of `api/` grows additively only,
because the project is at `v1.2.3` and a breaking change would require a MAJOR
version bump; the configuration schema and the command-line flags are user-facing
contracts, so the new `shell_path` field and the new flags are documented in the
same change; every message is in English; errors are returned, never raised as
panics; the tracking file keeps its current JSON format so that a file written by
an older version of the tool stays readable.

**Scale/Scope**: seven defects across three packages (`internal/config`,
`internal/launcher`, `cmd/launch-maestro-cli`) and the public `api` package; one
new configuration field, two new command-line flags, one new additive public API
method, one new file lock, and the platform-specific process handling.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Gate | Status | Rationale |
|-----------|------|--------|-----------|
| I. Modular Architecture | Every change stays in the package that owns the responsibility; coupling goes through exported APIs only | PASS | The expansion scanner and the shell encoder live in `internal/config`, which owns YAML parsing and platform shell invocation. The file lock, the process handle and the interruption report live in `internal/launcher`, which owns process execution and PID tracking. `cmd/launch-maestro-cli` only parses flags and wires; `api/` only re-exports and forwards. No package reaches into another for work that belongs to a third one |
| II. English-Only Artifacts | Every new comment, message, warning and document is in English | PASS | The new warnings ("unsupported environment reference form", "cannot verify the process identity"), the new flag help texts and the new documentation are all English. The specification of the feature is written in English as well |
| III. Test-First Development and Coverage Gates | Every changed behavior ships with a test in the same package, named `Test<Function>_<Scenario>`, passing under the race detector; coverage floors `config` ≥ 90%, `launcher` ≥ 80%, `logger` ≥ 70%, overall ≥ 80% | PASS | The expansion scanner gets a table-driven test for every reference form; the shell encoder gets a table-driven test with the expected encoded command line; the file lock gets a concurrency test with several store instances; the identity policy gets a test per identity state; the interruption gets tests for the dependency wait and for the detached start path. The tests use `t.TempDir()` and the standard library only |
| IV. Automated Quality Gates | `make fmt && make vet && make test && make lint` must pass; `.golangci.yml` stays the authoritative configuration | PASS | The verification loop of the feature is exactly those four targets. The new code is written for the enabled linters: `err113` (named error values, no dynamic errors), `gocyclo`/`cyclop`/`gocognit` (the scanner and the encoder are split into small functions), `dupl` (the platform variants differ), `varnamelen`, `nlreturn`, `wrapcheck` stays disabled, `gosec` (the file lock and the process handle need no privileged calls) |
| V. Dependency Injection and Explicit State | No package-level mutable state; shared state behind a mutex; errors returned, not panics | PASS | The lock, the process handle and the interruption report are passed explicitly or held in the existing structs. The `PIDStore` keeps its two mutexes; the new file lock is a value in the store, not a global. The launcher collects the names of the commands that were not started in a local slice guarded by the existing mutex |
| VI. Cross-Platform Portability | Platform-specific behavior lives in build-tagged files; `make cross-build` succeeds for linux, darwin and windows on amd64 and arm64 | PASS | The new `pidfd` code is in a `//go:build linux` file, the process handle in a `//go:build windows` file, and the fallback in a file for the remaining platforms. The shared logic (the expansion scanner, the command-line encoder) is platform-independent, so it is compiled and unit-tested on every platform. `make cross-build` is part of the verification loop |
| VII. Structured Observability | All logging goes through `internal/logger` and `log/slog`; JSON on stderr; no `fmt.Println` in production paths; the values of `env` are never logged | PASS | The new diagnostics are `log.Warn` calls with structured attributes (`name`, `pid`, `argument`, `form`, `reason`). The expansion warnings keep the existing mechanism of `Config.Warnings`, which the CLI already prints through the logger. No value of an `env` map is written to a log |
| VIII. Public API Stability and Semver | Only `api/` is public; breaking changes require a MAJOR bump; unknown YAML fields are rejected; settings without an effect produce warnings; the documented defaults `detach: true` and `shell: false` stay | PASS | `api.Runner.Stop(ctx, name)` keeps its signature; the override is a new, additive method. `shell_path` is a new optional field, so old files stay valid and new files are rejected by older versions — that is the documented cost of a schema addition and it is stated in the README. A `shell_path` without `shell: true` produces a warning, as the constitution requires. The defaults `detach: true` and `shell: false` are untouched |

All gates pass. No violations → the Complexity Tracking table is not needed.

| Workflow requirement | Gate | Status | Rationale |
|----------------------|------|--------|-----------|
| Documentation consistency | `README.md` and the agent guides are updated in the same change | PASS | The README describes the environment forms, the shell selection, the quoting rules of every platform, the identity policy of the stop path and the exit status of an interrupted run. `.agents/process-management.md` describes the lock, the identity states and the override; `.agents/api-package.md` lists the new public method; `.agents/quick-reference.md` lists the new configuration field |
| Tracker hygiene | The bug tracker marks the seven resolved defects as resolved and keeps every other entry untouched | PASS | BUG-4 … BUG-10 get their status line and their regression-test checkbox updated. BUG-1, BUG-2, BUG-3, the recommendations R1–R21 and the backlog F1–F30 stay exactly as they are |
| Delivery form | The changes stay uncommitted in the working tree | PASS | No commit is created; the feature ends with the modified files in the working tree, ready for review |
| Dependency hygiene | `go mod tidy` stays clean and `govulncheck` reports nothing | PASS | `go.mod` and `go.sum` are not touched: the lock, the `pidfd` calls and the process handle come from `golang.org/x/sys`, which is already a direct dependency |

### Constitution Check (re-check after the Phase 1 design)

*GATE: The design must still satisfy the constitution after the artifacts of Phase 1
have been written.*

| Principle | What the design changed | Result |
|---|---|---|
| I. Modular Architecture | The design puts the expansion scanner and the command-line encoder in `internal/config`, the file lock and the process handle in `internal/launcher`, the flags in `cmd/launch-maestro-cli` and the new method in `api/`. No package reaches into another for work that belongs to a third one, and the coupling goes through the exported APIs: the launcher asks the config package for the command line, the CLI asks the launcher to stop, the `api` package forwards to the launcher | PASS |
| II. English-Only Artifacts | Every warning, error message, flag help text and document of the design is in English | PASS |
| III. Test-First Development and Coverage Gates | Every entity of `data-model.md` has a check: the reference forms and the diagnostics, the identity states and the override, the command states of an interrupted run, the tracked record and the lock. The checks use the standard library only and `t.TempDir()`, and they run under the race detector | PASS |
| IV. Automated Quality Gates | The verification loop of the design is `make fmt && make vet && make test && make lint` plus `make cross-build`. The design adds no dependency, so the linter set stays as it is | PASS |
| V. Dependency Injection and Explicit State | The lock and the handle are values that are passed explicitly and held by the store; the names of the commands that were not started are collected in a local slice behind the existing mutex; no package-level mutable state is introduced | PASS |
| VI. Cross-Platform Portability | The design puts the platform-specific parts in build-tagged files — `filelock_unix.go`, `filelock_windows.go`, `filelock_other.go` and the process handle in `procid_linux.go`, `procid_windows.go`, `procid_other.go` — and keeps the shared logic platform-independent, so it is compiled and unit-tested on every platform | PASS |
| VII. Structured Observability | The new diagnostics are `log.Warn` calls with structured attributes (`name`, `pid`, `argument`, `form`, `reason`); the expansion warnings keep the existing channel of the configuration warnings; no value of an `env` map is logged | PASS |
| VIII. Public API Stability and Semver | The design adds `api.Runner.StopUnverified` and keeps `api.Runner.Stop` unchanged; the `Command` alias gains one optional field; the CLI gains two flags. Nothing that exists is changed in place | PASS |

No NEEDS CLARIFICATION marker is left in the Technical Context, in `research.md` or
in the contracts: every unknown of the outline is resolved in `research.md`
(R-001 … R-025). The gates pass before the research and after the design.

## Project Structure

### Documentation (this feature)

```text
specs/006-fix-review-bugs/
├── plan.md              # This file (/speckit.plan command output)
├── research.md          # Phase 0 output (/speckit.plan command)
├── data-model.md        # Phase 1 output (/speckit.plan command)
├── quickstart.md        # Phase 1 output (/speckit.plan command)
├── contracts/           # Phase 1 output (/speckit.plan command)
│   ├── environment-expansion.md
│   ├── shell-mode.md
│   ├── tracking-file.md
│   ├── process-stopping.md
│   ├── interrupted-runs.md
│   └── cli-and-api.md
└── tasks.md             # Phase 2 output (/speckit.tasks command - NOT created by /speckit.plan)
```

### Source Code (repository root)

```text
launch-maestro-cli/
├── api/
│   └── api.go                       # additive: StopUnverified
├── cmd/launch-maestro-cli/
│   └── main.go                      # add: --shell_path, --force-unverified, interrupted-run report
├── internal/config/
│   ├── config.go                    # Command.ShellPath, validation, expansion entry points
│   ├── env.go                       # reference scanner, default/required/unsupported forms
│   ├── shell.go                     # shared joining + platform-independent encoder
│   ├── shell_unix.go                # default shell /bin/sh, POSIX quoting
│   ├── shell_windows.go             # default shell cmd.exe, cmd.exe-safe quoting
│   └── *_test.go                    # table-driven tests for the new behavior
├── internal/launcher/
│   ├── launcher.go                  # interruption reporting, context checks before start
│   ├── pidstore.go                  # file lock, merge-under-lock writes, identity states
│   ├── filelock_unix.go             # advisory lock: unix.Flock
│   ├── filelock_windows.go          # advisory lock: windows.LockFileEx
│   ├── filelock_other.go            # fallback: no lock, warn and continue
│   ├── procid_linux.go              # existing file, extended: pidfd_open / pidfd_send_signal
│   ├── procid_windows.go            # existing file, extended: OpenProcess / TerminateProcess
│   ├── procid_other.go              # existing file, extended: start-time comparison only
│   └── *_test.go                    # concurrency, identity and interruption tests
└── .agents/to-do/BUGS.md            # BUG-4 … BUG-10 marked as resolved
```

**Structure Decision**: the repository keeps its existing four-package layout — the
structure is not changed by this feature. The only new files are the three
`filelock_*.go` files, which follow the naming pattern that already exists in
`internal/launcher` (`sysproc_*.go`, `procid_*.go`); the process handle is added to the
existing `procid_*.go` files. The shell encoder stays in `internal/config`, next to the
shell code it serves, but the part of it that does not depend on the platform moves out
of the build-tagged files so that it can be tested on every platform. In the new
messages and in the documentation the file `<config>.pids.json` is called "the tracking
file", while the internal type keeps the name `PIDStore`.

## Complexity Tracking

> **Fill ONLY if Constitution Check has violations that must be justified**

No violations. The table is not needed.
