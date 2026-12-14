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

### BUG-1 — Panic when the PID file contains JSON `null`  `CRITICAL`

- **Location:** `internal/launcher/pidstore.go` — `unmarshalEntries` (~L125),
  `Load`, `Put` (~L161)
- **Status:** reproduced

`json.Unmarshal([]byte("null"), &entries)` leaves the map `nil` **without an
error**. `Load()` stores it in `s.data`, and the first `Put()` panics:

```text
PID file content: null
Load OK, entries: 0
PANIC: assignment to entry in nil map
```

A `null` file can appear after manual editing or a failed write. The launch
crashes instead of being refused cleanly.

**Recommended fix** — normalize the nil map in both branches of
`unmarshalEntries` (or treat `null` as a corrupt file and refuse the launch,
consistent with the existing "do not orphan processes" policy):

```go
if err := json.Unmarshal(data, &entries); err == nil {
    if entries == nil {
        entries = make(map[string]trackedProcess)
    }
    return entries, nil
}
```

Add a regression test: PID file containing `null` → no panic on `Put`.

---

### BUG-2 — `delay` / `timeout` overflow silently disables them  `HIGH`

- **Location:** `internal/config/config.go` — `ParseSeconds` /
  `DelaySeconds.UnmarshalYAML` (~L102); also affects CLI `add`
  (`cmd/launch-maestro-cli/main.go`, `buildCommand`)
- **Status:** reproduced

`time.Duration(seconds * float64(time.Second))` overflows int64 for large
values. `ParseSeconds` rejects NaN/Inf/negatives but not huge numbers:

```text
delay: 1e10  →  duration = -2562047h47m16.854775808s  (INT64_MIN ns)
```

A negative delay is then treated as "no delay" (`waitForDelay`), a negative
timeout as "no timeout" — the opposite of what the user configured.

**Recommended fix** — bound the value centrally in `ParseSeconds` (the CLI
`add` path uses it too):

```go
const maxSeconds = float64(math.MaxInt64) / float64(time.Second) // ≈ 9.22e9 s (~292 years)
if seconds > maxSeconds {
    return 0, ErrSecondsTooLarge
}
```

Add regression tests for `delay`/`timeout` values near and above the boundary.

---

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

### BUG-4 — `${VAR:-default}` unsupported; warning message is misleading  `LOW`

- **Location:** `internal/config/env.go` — `parseEnvReference` (~L196)
- **Status:** reproduced

Only the `:?` form is supported. `${MISSING:-fallback}` expands to an empty
string and produces:

```text
warning: environment variable "MISSING:-fallback" is not set
```

i.e. the whole expression is reported as the variable name.

**Recommended fix:** either implement the `:-` default-value form (F18), or
emit an explicit "unsupported expansion syntax" error/warning instead of the
confusing missing-variable message.

---

## 2. Bugs found by code inspection (not reproduced at runtime)

### BUG-5 — Incorrect argument quoting in Windows shell mode  `HIGH` (Windows only)

- **Location:** `internal/config/shell_windows.go` — `quoteShellArg` (~L24)

`"` → `\"` is escaping for the child's CRT argv parser, **not for cmd.exe**.
cmd.exe does not treat `\` as an escape character: an argument with an embedded
quote breaks command-line parsing, and `%VAR%` (plus `!VAR!` with delayed
expansion) is expanded even inside quotes — both a correctness issue and an
injection vector. (Backlog: F16 / B6.)

**Recommended fix (pick one):**
1. Do not pass arguments through cmd.exe at all — build the command line with
   `CommandLineToArgvW`-compatible escaping.
2. Use PowerShell with single-quote doubling.
3. Escape cmd.exe metacharacters (`^ & | < > %` etc.) explicitly.

At minimum: document the limitations and add Windows shell-quoting tests
(see CI recommendation below).

---

### BUG-6 — No cross-process locking of the PID file  `MEDIUM`

- **Location:** `internal/launcher/pidstore.go` — `fileMu`, `Load`, `save`

`fileMu` protects only a single process. Two concurrent CLI invocations
(e.g. `run` in one terminal and `status`/`stop` in another) perform
load-modify-write without an inter-process lock → lost updates and orphaned
entries.

**Recommended fix:** advisory file lock (`unix.Flock` / `windows.LockFileEx`;
`golang.org/x/sys` is already a dependency) around `Load` + `save`, or
re-read the file under the lock before every write.

---

### BUG-7 — TOCTOU between identity check and signaling  `LOW`

- **Location:** `internal/launcher/pidstore.go` — `Stop`

Between `checkIdentity` and `kill`, the tracked process can exit and its PID
can be reused by an unrelated process, which then receives the signal.

**Recommended fix:** on Linux use `pidfd_open` + `pidfd_send_signal`
(kernel ≥ 5.3, available via `x/sys/unix`) for race-free signaling; keep the
start-time check as a fallback on other platforms.

---

### BUG-8 — Legacy PID entries verified by liveness only  `MEDIUM`

- **Location:** `internal/launcher/pidstore.go` — identity check

Legacy entries (`StartTime == 0`) pass the identity check if the PID is merely
alive, so a reused PID belonging to an unrelated process can be signaled.
This is inconsistent with the `identityUnverifiable` policy ("never signal
what cannot be verified").

**Recommended fix:** warn about and/or refuse to signal legacy entries that
cannot be verified by start time.

---

### BUG-9 — Shell mode uses the user's login shell (`$SHELL`)  `MEDIUM`

- **Location:** `internal/config/shell_unix.go` — `shellCommand` (~L14)

`$SHELL` may be fish, nushell, etc., whose `-c` and quoting semantics differ
from POSIX, while the README promises `sh`/`bash`.

**Recommended fix:** default to `/bin/sh` for deterministic behavior;
optionally add an explicit `shell_path` setting. Align the README.

---

### BUG-10 — Context-cancellation edge cases  `LOW`

- **Location:** `internal/launcher/launcher.go` — `waitForDependencies` (~L168),
  detached launch path

On `ctx.Done()` a command waiting for dependencies is silently skipped
(neither failed nor launched), and the detached `Start` path does not check
the context before starting a process. Exit codes can be inconsistent on
Ctrl+C.

**Recommended fix:** propagate `ctx.Err()` when a command is skipped due to
cancellation; check the context before starting detached commands.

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
| BUG-1 (nil-map panic) + regression test | Reproduced crash on a plausible file state |
| BUG-2 (seconds overflow) + regression test | Reproduced silent misbehavior, opposite of user intent |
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

- [ ] PID file containing `null` → `Load` + `Put` do not panic (BUG-1)
- [ ] `delay` / `timeout` ≥ 2^63 ns → explicit validation error (BUG-2)
- [ ] Multi-document YAML with an empty second document → rejected or documented (BUG-3)
- [ ] `${MISSING:-fallback}` → defined behavior + clear diagnostic (BUG-4)
- [ ] Windows: args with embedded quotes, `%VAR%`, `&`, `|` (BUG-5, needs Windows runner)
- [ ] Concurrent `run` + `status`/`stop` on the same config → no lost PID entries (BUG-6)
- [ ] Legacy PID entry with a reused PID → not signaled (BUG-8)
- [ ] Ctrl+C while waiting for dependencies → non-zero exit, no silent skips (BUG-10)