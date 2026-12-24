# Code Review — launch-maestro-cli

- **Repository:** https://github.com/Vadiok/launch-maestro-cli
- **Branch / commit reviewed:** `main` @ `36ead5c` ("Low-level bugs fix", 2026-12-14)
- **Review date:** 2026-12-15
- **Method:** full source review (~6k lines of Go), build with Go 1.27.5, `go vet`,
  full test suite incl. `-race` — **all green** (~125 tests). Suspected defects were
  verified with standalone reproduction programs where noted.
- Items already tracked in `.agents/to-do/FEATURES.md` are marked `(F#)`.

**Overall assessment:** solid foundation — strict YAML parsing, atomic file writes
with `0600` permissions, PID-reuse protection via process start time, reverse
topological `stop-all`, good linter/CI setup. The issues below are mostly edge-case
hardening; two of them are reproduced crashes/behavior bugs that should be fixed
before the next release.

---

## 1. Confirmed bugs (reproduced)

### BUG-3 — Second YAML document with empty `commands` is silently accepted  `LOW`

- **Location:** `internal/config/config.go` — `unmarshalConfig` (~L204–212)
- **Status:** reproduced

`errMultipleYAMLDocuments` is returned only if the second document contains
commands. A file with `commands: [...]` followed by `---` and `commands: []`
is accepted, while the README states "A file with several YAML documents is
rejected".

**Recommended fix:** reject any second document (except a bare `---`
separator / EOF), or align the README with the actual behavior. Add a test.

---

### BUG-4 — `${VAR:-default}` unsupported; warning message is misleading  `LOW` — **RESOLVED**

- **Location:** `internal/config/env.go` — replaced `os.Expand` with a scanner that recognizes `$VAR`, `${VAR}`, `${VAR:-default}` and `${VAR:?message}`
- **Status:** fixed

`${MISSING:-fallback}` now uses the default and produces no misleading "variable \"MISSING:-fallback\" is not set" warning. Unsupported forms (e.g. `${VAR:=x}`) are reported by their form and expand to an empty string. The required form `${VAR:?message}` keeps failing the configuration. Nested defaults are supported and resolved only when the default is used.

---

## 2. Bugs found by code inspection (not reproduced at runtime)

### BUG-5 — Incorrect argument quoting in Windows shell mode  `HIGH` (Windows only) — **RESOLVED**

- **Location:** `internal/config/shell.go`, `internal/config/shell_windows.go`
- **Status:** fixed

Arguments are encoded with the C runtime rules (`CommandLineToArgvW`-compatible), and every `cmd.exe` metacharacter outside a quoted region is escaped with `^`. The payload is wrapped in one pair of double quotes and `cmd.exe` is started with `/S /C`, so a raw command that is a quoted path stays intact. The payload is handed to the process verbatim through the raw command line, so the Go runtime does not escape it a second time. Percent references to variables that are set produce a warning before the command starts. Windows-only tests decode the payload with `CommandLineToArgvW` and start a real child process through `cmd.exe`; they need a Windows runner to run (R18/F17).

---

### BUG-6 — No cross-process locking of the PID file  `MEDIUM` — **RESOLVED**

- **Location:** `internal/launcher/pidstore.go`, `internal/launcher/filelock_unix.go`, `internal/launcher/filelock_windows.go`, `internal/launcher/filelock_other.go`
- **Status:** fixed

The read-modify-write of the tracking file is serialized by an advisory lock on a separate lock file (`<config>.pids.json.lock`). `unix.Flock` on Unix-like systems, `windows.LockFileEx` on Windows, and a no-op that warns and continues on other platforms. The file is re-read under the lock so entries from other invocations survive.

---

### BUG-7 — TOCTOU between identity check and signaling  `LOW` — **RESOLVED**

- **Location:** `internal/launcher/pidstore.go`, `internal/launcher/procid_linux.go`, `internal/launcher/procid_windows.go`, `internal/launcher/procid_other.go`
- **Status:** fixed

The process instance is pinned before it is signaled: a `pidfd` on Linux (`pidfd_open` + `pidfd_send_signal`), a process handle on Windows (`OpenProcess` + `TerminateProcess`), and a start-time re-check on remaining platforms. A PID that is recycled after the handle was opened can never receive the signal.

---

### BUG-8 — Legacy PID entries verified by liveness only  `MEDIUM` — **RESOLVED**

- **Location:** `internal/launcher/pidstore.go`
- **Status:** fixed

An entry without a start time is treated as unverifiable: the process is not signaled unless the override is used, the entry stays in the tracking file, and a warning is reported. A reused PID (same PID, different start time) is not signaled either; the entry is removed and the operator is warned.

---

### BUG-9 — Shell mode uses the user's login shell (`$SHELL`)  `MEDIUM` — **RESOLVED**

- **Location:** `internal/config/shell_unix.go`, `internal/config/shell_windows.go`, `internal/config/config.go`
- **Status:** fixed

The shell of the login environment (`$SHELL` on Unix, `COMSPEC` on Windows) is never consulted. The documented default is used: `/bin/sh` on Unix-like systems, `cmd.exe` on Windows. A new `shell_path` field allows a per-command shell choice; it has no effect without `shell: true` and produces a warning in that case.

---

### BUG-10 — Context-cancellation edge cases  `LOW` — **RESOLVED**

- **Location:** `internal/launcher/launcher.go`, `cmd/launch-maestro-cli/main.go`
- **Status:** fixed

The context is checked before starting a detached process, so no process is started after interruption. Every command that was not started because of the interruption is named in the structured log and in the error message, which wraps `context.Canceled`. The run ends with a non-zero status.

---

## 3. Hardening & improvement recommendations

### 3.1 Reliability / process management

| # | Recommendation | Notes |
|---|----------------|-------|
| R1 | `fsync` the temp file before `Rename` in `Config.Save` and `PIDStore.save` | Atomic rename alone does not guarantee durability on power loss |
| R2 | Make hardcoded timings configurable: termination grace 5s, stop grace 10s, probe timeout 10s, `maxStopConcurrency = 8` | Expose via flags/config; document that stopping one command can take up to 20s |
| R3 | Per-command `log_file` + `logs` subcommand (F5) | Detached stdio currently goes to `/dev/null` — no logs at all; highest operational value |
| R4 | Health checks: `initial_delay`, backoff, built-in `tcp:`/`http:` probes (F6) | Also: `timeout: 0` cannot express "wait forever" (0 becomes the 10s default) — support an explicit value or document |
| R5 | Supervisor / `--foreground` mode for Docker (F22) | Detached children die with PID 1; the image is barely usable without it |

### 3.2 CLI / UX (quick wins, mostly already in the backlog)

| # | Recommendation | Notes |
|---|----------------|-------|
| R6 | `--log-level` / `--log-format` flags (F8) | Logger already supports both; JSON-only output is unfriendly in a terminal |
| R7 | `--json` for `status` / `list` / `validate` (F9) | Define `status` exit-code semantics (e.g. non-zero if something is stopped) |
| R8 | `--dry-run` (F10) | Print topological order, delays, health checks without launching |
| R9 | `add`: `--health-check*` flags; fix `--env` parsing (F11) | Comma splitting breaks values containing commas — parse shell-like (as `--args`), trim whitespace, validate KEY |
| R10 | Align `depends_on` semantics | YAML single string `"a,b"` is one name; CLI `--depends_on` splits on commas — align or document |
| R11 | Comment-preserving YAML edits for `add`/`remove` (F19) | Round-trip via `yaml.Marshal` drops comments and formatting |
| R12 | Refactor `main.go` | 8 duplicated `if *configPath == ""` blocks (L167, 201, 321, 354, 389, 446, 495, 570) → helper/subcommand registry; split the ~600-line file per subcommand; `flag.ContinueOnError` for testability |
| R13 | Cosmetic | Table column width is computed in bytes (Unicode names misalign); "all commands started, shutting down" is printed even when non-detached commands ran to completion |

### 3.3 Public API / architecture

| # | Recommendation | Notes |
|---|----------------|-------|
| R14 | Complete the `api/` surface for GUI consumers (F13) | `Status()` / `IsRunning()` / `RunningProcesses()`, `Validate` with warnings, start/stop/health events, `Runner.Close` lifecycle |
| R15 | Lower the Go version floor (F29) | `go.mod` requires `go 1.27.5`, but the code only needs ~1.21 (slog, `errors.Join`, `exec.Cmd.Cancel`/`WaitDelay`; no `slices`/`maps`/`cmp`). The patch-level directive also forces toolchain downloads |
| R16 | Decide licensing before external consumers appear (F28) | GPL-3.0 propagates to any GUI linking `api/`; consider MIT/Apache-2.0, or LGPL for `api/` |
| R17 | Deduplicate `Load`/`LoadRaw`; replace `OnStart`/`OnStop` setters with options | Shared loader with options; immutable, race-free configuration |

### 3.4 Tests / CI / release

| # | Recommendation | Notes |
|---|----------------|-------|
| R18 | Restore macOS/Windows test runners (F17) | Tests run only on ubuntu; darwin/windows are compile-only while most process code is platform-specific. Many tests already skip on non-Linux — their potential is unused |
| R19 | Regression tests for BUG-1…BUG-4 | `null` PID file, seconds overflow, multi-doc YAML, `:-` syntax |
| R20 | Fuzz the YAML loader; benchmark large configs (F30) | |
| R21 | SHA-pin third-party actions (F25); extend the smoke test | Add `validate config.example.yaml` on the native arch; reconsider UPX (antivirus false positives). Checksums, dependabot (gomod+actions) and pinned govulncheck with a weekly schedule are already good |

---

## 4. Prioritized fix plan

### P1 — before the next release

| Item | Why |
|------|-----|
| BUG-6 (PID-file inter-process lock) | Data loss / orphaned processes under concurrent CLI use |
| BUG-5 (Windows shell quoting) | Correctness + injection vector on a supported platform |
| R18 (macOS/Windows CI test matrix) | Prerequisite for safely fixing and keeping BUG-5 fixed |
| R6 (`--log-level` / `--log-format`) | Cheap, high everyday UX value |

### P2 — next iteration

| Item | Why |
|------|-----|
| BUG-3, BUG-4, BUG-8, BUG-9, BUG-10 | Behavior/docs consistency and safety-policy gaps |
| BUG-7 (pidfd on Linux) | Removes the remaining signaling race |
| R1 (fsync), R2 (configurable timings) | Cheap durability/tunability wins |
| R3 (log capture, F5), R4 (health-check enhancements, F6) | Biggest operational value for real services |
| R7 (`--json`), R8 (`--dry-run`), R9 (`add`/`--env` ergonomics) | Scripting and GUI readiness |
| R14 (complete `api/`), R15 (Go floor) | Unblock external/GUI consumers |

### P3 — strategic / later

| Item | Why |
|------|-----|
| R11 (comment-preserving YAML, F19) | UX polish, larger effort |
| R16 (licensing decision, F28) | Must be settled before external adoption, but not urgent today |
| R5 (Docker supervisor mode, F22) | New operating mode, design work required |
| Full env syntax incl. `${VAR:-default}` (F18) | Convenience feature |
| TUI / GUI (F12/F13) | Depends on the completed API surface |

---

## 5. Suggested regression test checklist

- [x] PID file containing `null` → `Load` + `Put` do not panic (BUG-1)
- [x] `delay` / `timeout` ≥ 2^63 ns → explicit validation error (BUG-2)
- [ ] Multi-document YAML with an empty second document → rejected or documented (BUG-3)
- [x] `${MISSING:-fallback}` → the default is used and no misleading warning is printed (BUG-4) — `internal/config/env_test.go`
- [ ] Windows: args with embedded quotes, `%VAR%`, `&`, `|` (BUG-5, needs Windows runner) — the tests exist in `internal/config/shell_windows_test.go` and `internal/launcher/shellcmd_windows_test.go`, but they need a Windows runner to run (R18/F17)
- [x] Concurrent `run` + `status`/`stop` on the same config → no lost PID entries (BUG-6) — `TestPIDStore_ConcurrentStores`
- [x] Legacy PID entry with a reused PID → not signaled (BUG-8) — `TestPIDStore_Stop_PIDReused`
- [x] Ctrl+C while waiting for dependencies → non-zero exit, no silent skips (BUG-10) — `internal/launcher/interrupt_test.go`