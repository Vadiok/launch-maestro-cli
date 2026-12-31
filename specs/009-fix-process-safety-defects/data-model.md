# Data Model — Fix Process Safety and State Defects (Phase 1)

Entities extracted from `spec.md` Key Entities and the bug areas in `.agents/to-do/BUGS.md`.

## Tracked process entry

Record of a launched process persisted in `<config>.pids.json` under the command name.

| Field | Type | Notes |
|---|---|---|
| `name` | string (map key) | command name; unique per config |
| `pid` | int | process ID of the launched leader |
| `startTime` | uint64 (JSON `startTime,omitempty`) | launch-time identity snapshot captured once from `processStartTime(pid)`; `0` means identity unverifiable (platform lacks start-time or read failed) |
| liveness | `LivenessState` (computed, not stored) | `tracked-running` / `unverifiable-live` / `gone` / `reused` / `not-tracked` |

**Snapshot rules:**
- Captured once in `Launcher.launchCommand` immediately after `Start`; passed unchanged to `PIDStore.Put(name, entry)`; never re-read at `Put`.
- Non-detached cleanup calls `Delete(name, entry)` using the same snapshot; conditional delete removes only an entry whose `(pid, startTime)` match, preserving a replacement entry written by another invocation.
- Stop-path conditional removal (`remove(name, snapshot)`) uses the snapshot captured for the operation.
- PID store holds identity/start time only — never secrets.

**Identity states (`confirmIdentity` / `identityStateOf`):**

| State | Condition |
|---|---|
| `identityTracked` | PID alive, start time recorded and matches |
| `identityUnverifiable` | `startTime == 0` and PID alive, or start-time re-read fails while PID alive |
| `identityGone` | PID not alive / `PID <= 0` |
| `identityReused` | PID alive but start time differs (or pidfd confirmation mismatch) |

**Liveness state mapping:**

| `LivenessState` | Derived from | Launch refusal | `status` rendering | Pruned by `status`? |
|---|---|---|---|---|
| `LivenessTracked` | `identityTracked` | blocks (refusal) | `running` | no |
| `LivenessUnverifiable` | `identityUnverifiable` (alive) | blocks (refusal with `--force-unverified` hint) | `unverifiable` (distinct) | no |
| `LivenessGone` | `identityGone` | does not block | pruned | yes |
| `LivenessReused` | `identityReused` | does not block | pruned | yes |
| `LivenessNotTracked` | name absent from store | does not block | absent | n/a |

`PIDStore.State(name)` / `States()` are authoritative. `Running()` / `IsRunning()` return true for tracked-running and unverifiable-live (safe: possibly-alive is never reported stopped). Legacy entries without `startTime` remain valid, classified unverifiable, protected from pruning and launch, stoppable only with `--force-unverified` / `StopUnverified`.

## Process group and stop outcome

The set of processes belonging to a launched command (leader + descendants). Unix: child in its own group (`Setpgid`/`Setsid`), group liveness via `kill(-pgid, 0)`. Windows: `CREATE_NEW_PROCESS_GROUP`; group teardown via tree kill, liveness via the whole process tree (leader and descendants, checked with a toolhelp process snapshot).

**StopResult semantics (`PIDStore.Stop`):**

| Result | When | Entry handling |
|---|---|---|
| `StopResultStopped` | tracked/unverifiable-allowed group confirmed gone after graceful or forced termination | conditional remove on snapshot |
| `StopResultGone` | identity `gone`; or identity `reused` (no signal; original group cannot exist); or initial signal returns `os.ErrProcessDone` (group already gone) | conditional remove on snapshot |
| `StopResultLeftUntouched` | unverifiable without `AllowUnverified`; signal error other than `os.ErrProcessDone`; group survives forced window; context canceled during wait | keep entry; return error where applicable |

**Stop sequence (tracked entry):**
1. `confirmIdentity`; reused → conditional remove → `Gone` (no signal); gone → remove → `Gone`; unverifiable without override → `LeftUntouched`; unverifiable with override or tracked → continue.
2. Send one verified graceful group signal (`SIGTERM` group on Unix; Windows console ctrl event + `taskkill /T`). `os.ErrProcessDone` → remove → `Gone`; other error → `LeftUntouched` + error.
3. `waitForStop` waits until `stopComplete(entry)` (identity reused OR `!processGroupAlive(pid)`), context cancellation (`LeftUntouched` + ctx error), or grace expiry.
4. Grace expiry: re-verify identity before forced group signal; reused → no signal → `Gone`; send forced group signal (`SIGKILL` group / `taskkill /T /F`); wait bounded forced window (`stopGrace`); still alive → `LeftUntouched` + error wrapping `errStopGraceExpired`, keep entry; gone → conditional remove → `Stopped`.
5. `StopAll` runs stops in parallel (`maxStopConcurrency = 8`), preserving dependency-level order in `Launcher.StopAll` (`stopGroups`).

**`StopAllReport`**: `Stopped`, `Gone`, `LeftUntouched` counts + `Total()`. Internal `stopAll` also returns per-name results so `Launcher.StopAll` deletes from in-memory `pids` only stopped/gone names and keeps left-untouched names; full success empties the map. Error paths still prune confirmed stopped/gone entries.

## Launch guard and lock model

| Resource | Path | Owner / scope | Acquisition | Unavailable behavior |
|---|---|---|---|---|
| Store update lock | `<store>.lock` (`path + ".lock"`) | `PIDStore.update` / remove paths under `fileMu`; short read-modify-write only | platform advisory exclusive lock (blocking/polled) | warn `cannot lock the pid store, concurrent invocations may lose entries` and write without lock |
| Launch lock | `<store>.launch.lock` (`path + ".launch.lock"`) | `Launcher.LaunchAllWithOptions` across reload + state check + optional restart stop + launch; released via defer | context-aware non-blocking poll (Unix `flock LOCK_EX|LOCK_NB`, Windows `LockFileEx` fail-immediately) honoring `ctx.Done()` | warn loudly naming lock path + concurrency race; launch proceeds without lock (degraded) |
| In-process launch gate | `Launcher.launchGate` | one `Launcher` instance | buffered channel of capacity 1 (context-aware semaphore) | n/a |
| Stop-path serialization | none across processes | `PIDStore.Stop` uses store update lock only for conditional remove | short update lock | same as update lock |

- No `launchLockHeld` instance flag; two `PIDStore` instances for the same path serialize through the launch lock file without self-deadlock; `update()` always acquires the short lock.
- Lock test seam: unexported `PIDStore.lockFile` function field injected in tests (no package-level mutable globals).
- Guard covers every launch entry point: CLI `run` and `api.Runner.Run` delegate to `Launcher.LaunchAllWithOptions`/`LaunchAll`.
- Refusal errors: `RunningCommandsError{Names}` wrapping sentinel `ErrCommandsAlreadyRunning`; restart refusal names left-untouched commands, preserves entries, returns non-zero operational error with hint. Guard released on error/interruption.

## Launcher / Runner state

**Launcher per-run state (reset at start of each guarded launch under the in-process launch gate):**

| Field | Type | Reset behavior |
|---|---|---|
| `skipped` | `[]string` | reset to nil each run |
| `failed` | `map[string]bool` | new empty map each run |
| `pids` | `map[string]int` | new empty map each run; partial `StopAll` removes only stopped/gone names |
| `pidStoreErr` | error | set by `WithPIDStore` load failure; cleared when guarded reload succeeds; corrupt store still refuses |
| `launchGate` | `chan struct{}` (cap 1) | held for the run; context-aware acquisition aborts when `ctx` is done |
| `unverifiedWarned` | bool (mutex-protected) | one-time warning per Launcher when launch-time unverified termination fallback is used |
| `processStartTime` | func(pid)(uint64,bool) | injected via `WithProcessStartTime` |
| `pidStore` | `*PIDStore` | optional; guard/reload only when configured |

**Runner (`api`)**: logger, writer, pidStorePath, onStart, onStop callbacks, launcher, `prepareErr`. `NewRunner` copies config, runs `PrepareForRun` (defaults + single env expansion), stores any expansion error in `prepareErr`; `Run` returns `prepareErr` first, otherwise calls `LaunchAll`; runner is reusable across runs (per-run state reset). Configuration copy preserves `envResolved`.

**Errors:**
- `interruptionError(ctx)`: nil when `ctx.Err() == nil`; else wraps `ctx.Err()` with `%w` (no `%!w(<nil>)`).
- Deadline/cancel during delay: `errCommandNotStarted` wrapped with cause preserved (`errors.Is(err, context.DeadlineExceeded)` / `context.Canceled`); command marked skipped/not-started.
- Launch refusal: typed `RunningCommandsError` / sentinel `ErrCommandsAlreadyRunning` (re-exported in `api`).
- Store load: `ErrPIDStoreLoad` wrapped; transient failure cleared on successful reload, corrupt refused.

## Configuration

| Field | Type | Notes |
|---|---|---|
| `Commands` | `[]Command` | validated acyclic; topological order for launch |
| `Warnings` | `[]string` | recomputed by `validate()`; `AddCommand` failure and `RemoveCommand` failure leave Commands+Warnings unchanged; successful `RemoveCommand` refreshes warnings (removed warnings disappear, unrelated remain) |
| `envResolved` | bool (unexported) | true after `Load`/`PrepareForRun` expansion; false after `LoadRaw`; prevents double expansion in `NewRunner` |

**Command fields** unchanged: `Name`, `Cmd`, `Args`, `Env`, `CWD`, `Delay`, `Timeout`, `DependsOn`, `HealthCheck`, `Detach` (default true), `Shell` (default false), `ShellPath`. `PrepareForRun` applies `resolveEnvVars` once then `setDefaults` (health-check interval 1s / timeout 10s, detach true, empty env map). Env expansion contract: same expander as `Load` (`$VAR`, `${VAR}`, `${VAR:-default}`, `${VAR:?message}`, `$$`); callers pass raw values, no pre-expansion; `LoadConfig` output is already expanded and marked resolved.

**Env merge (runtime environment):**
- Normalize custom keys per platform (`envKeyPolicy`: Windows case-insensitive/uppercase, Unix case-sensitive/identity).
- Windows case-variant custom keys collapse to one entry, deterministic last-wins by sorted key order; Unix preserves distinct keys.
- Single pass over inherited env: skip inherited entries whose normalized key is overridden by custom; append normalized custom entries; no duplicate case variants; O(N+M).

**YAML document detection:** single document required; `---` at column 0 inside a multi-line quoted scalar is content (accepted); leading `---` opens first doc; trailing `---` with no following content tolerated; any non-empty second document rejected with `errMultipleYAMLDocuments` (wrapped with config path). Duration violations checked before document decode.

**Command removal closure:** cycle-safe traversal (visiting/visited sets); cycle → defined error, no mutation/panic; non-cascade with direct dependents → existing `errCommandCannotBeRemoved`; success removes closure then re-validates warnings.

## CLI error classification and exit status

| Code | Meaning | Typed source |
|---|---|---|
| 0 | requested operations succeeded (started; stopped/gone/untouched-with-warning; untracked stop warning; version; list/status/validate success) | no error |
| 1 | operational error: invalid/refused config, launch/stop failure, left-untouched refusal, interruption, corrupt store, I/O | any error not a `usageError` |
| 2 | usage error: bad flags (global or subcommand), unknown subcommand, `-restart` with subcommand, missing required flags, malformed env key | error wrapping `usageError` (via `errors.As`), no message-prefix matching |

**CLI command behavior changes:** `list` uses `LoadRaw` (placeholders preserved, DETACH default `true`); `status` renders running/unverifiable and prunes only gone/reused; launch/restart refusals come from the shared launcher guard; `--depends_on`/`--env` trim whitespace, malformed env keys rejected with usage error; `remove` refreshes warnings and rejects cyclic cascade.

## Platform policy matrix

| Platform | Identity | Group liveness | Graceful signal | Forced escalation | Advisory locking | Guarantee / notes |
|---|---|---|---|---|---|---|
| Linux | `/proc/<pid>/stat` start time + pidfd handle | `kill(-pgid, 0)` exact; identity recheck | verified group `SIGTERM` | verified group `SIGKILL` after grace | `flock LOCK_EX|LOCK_NB` polling honoring ctx | exact group termination; no raw-PID fallback |
| macOS | sysctl `P_starttime` | `kill(-pgid, 0)` exact; start-time recheck | verified group `SIGTERM` | verified group `SIGKILL` after grace | `flock` polling | same as Linux (no pidfd; start-time recheck) |
| Other Unix | `processStartTime` unavailable (procid_other) | `kill(-pgid, 0)` | verified only for tracked entries; launch timeout/interrupt uses unverified fallback + one-time warning | group signal after grace | flock where available (`filelock_other` on unsupported OS returns unavailable) | reduced identity guarantee; stop of unverifiable entries requires override |
| Windows | `GetProcessTimes` creation time; handle | whole-tree liveness (`processGone` handles exit code 259 via exit time/`WaitForSingleObject`); `processGroupAlive` = leader or any descendant alive, via a toolhelp process snapshot | `GenerateConsoleCtrlEvent(CTRL_BREAK_EVENT)` when console attached + `taskkill /T` (no `/F`); no leader-only `TerminateProcess` | `taskkill /T /F` after grace; failure → error/left untouched (no leader-only fallback) | `LockFileEx` fail-immediately polling; only `ERROR_LOCK_VIOLATION` is retried, any other failure degrades to unlocked mode | detached (`DETACHED_PROCESS`) has no console: graceful best effort, forced tree after grace is guarantee |
| No advisory locking | n/a | n/a | n/a | n/a | `errFileLockUnavailable` | degraded mode: loud warning naming path; launch and store updates proceed with race caveat |
