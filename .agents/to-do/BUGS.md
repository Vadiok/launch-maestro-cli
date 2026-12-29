# BUGS.md — Defects found in code review

Reviewed: `main` @ `4cb0f62` (2026-12-24).
Scope: correctness, safety and behavior that contradicts the documented contract.
Enhancements and refactors live in `FEATURES.md`.

## How to work with this file

- One task = one branch = one PR (small Low-severity tasks may be bundled as noted below).
- A task is done only when every checkbox is ticked.
- Global definition of done for every task: `make test`, `make lint` and
  `go test -race ./...` pass; `GOOS=windows go build ./...` and
  `GOOS=darwin go build ./...` still compile; docs updated if behavior changes.

Severity: **High** — can kill/orphan unrelated or user processes; **Medium** — wrong
behavior under realistic conditions or a security/privacy issue; **Low** — cosmetic,
documentation or edge-case defects.

---

## BUG-01 · High · Raw-PID group signals reintroduce the PID-reuse race in the stop path — FIXED

**Area:** `internal/launcher/pidstore.go` (`waitForStop`, `terminateTracked`),
`internal/launcher/sysproc_unix.go` (`terminateProcess`), `internal/launcher/sysproc_windows.go` (`forceKillProcess`), `README.md`.

**Status:** Fixed. Both functions now re-verify process identity before sending group signals using `signalGroupAfterVerify`.

**Acceptance checklist**
- [x] `waitForStop` no longer sends SIGKILL to a raw PID/group without a fresh identity re-verification.
- [x] On Linux the escalation signals the pinned instance via pidfd before any group kill.
- [x] `terminateTracked` skips or re-verifies the raw-PID group SIGTERM when identity cannot be re-confirmed.
- [x] Regression test (`TestPIDStore_Stop_PIDReuseDuringGrace`): tracked process exits, PID is reused during the grace period → no signal reaches the unrelated PID/group.
- [x] README "Residual window" table matches the actual guarantees per platform.
- [x] `go test -race ./internal/launcher/...` green.

**Analysis notes:** Code-side fix is complete: `waitForStop` and `terminateTracked` re-verify process identity through `signalGroupAfterVerify` (fresh start-time recheck via `recheckStartTime`/`confirmIdentity`, with a pidfd handle on Linux for force termination and conditional deletion). Windows build was fixed with a Windows variant in `sysproc_windows.go` (`forceKillProcess` is defined in `sysproc_windows.go`, not `sysproc_unix.go`). Regression test `TestPIDStore_Stop_PIDReuseDuringGrace` added to pidstore_test.go.

---

## BUG-02 · High · Unconditional PID-store entry removal can orphan a concurrently restarted process

**Area:** `internal/launcher/pidstore.go` (`Stop`, `checkIdentity` — the
`identityReused` / `identityGone` branches, `remove`, `update`).

**Status:** Fixed. The entry is now only deleted if PID+StartTime still match the snapshot.

**Problem.** After stopping (or finding the process gone/reused), the entry is
deleted by name unconditionally. A concurrent `-restart` may have already written a
*new* PID under the same name; the delete then removes the new record and the new
process becomes untracked and unmanageable.

**Fix.** Compare-and-delete: remove the entry only if `PID` and `StartTime` still
match the snapshot taken when the stop began, inside the same file-locked
read-modify-write (`update`).

**Acceptance checklist**
- [x] `remove` (or a new conditional variant) deletes only when PID + StartTime match the snapshot.
- [x] Both `checkIdentity` branches and the post-stop removal use the conditional delete.
- [x] Test (`TestPIDStore_StopAndPut_ConcurrentSameName`): stop of an old entry interleaved with `Put` of a new entry under the same name → the new entry survives.
- [x] When the entry was already replaced, the command is reported as gone/reused and the new record is untouched.
- [x] `go test -race ./internal/launcher/...` green.

**Analysis notes:** Code-side fix is complete (conditional `remove`/`removeIfSame`/`removeTracked`/`Delete` all use PID+StartTime snapshot comparison inside file-locked read-modify-write; `removeIfSame` is called by `removeTracked`). Concurrent interleaving test `TestPIDStore_StopAndPut_ConcurrentSameName` added to pidstore_test.go.

---

## BUG-03 · High · Timeout/interrupt of a non-detached command kills only the group leader

**Area:** `internal/launcher/launcher.go` (`newCommand` — `execCmd.WaitDelay =
commandTerminationGrace`; health-check probe setup — `healthCheckProbeGrace`).

**Problem.** On timeout or interruption, `exec.Cmd`'s watchdog runs `Cancel`
(group SIGTERM) but the built-in escalation after `WaitDelay` calls `Process.Kill()`
— the leader only. Grandchildren that ignore SIGTERM survive. The stop path kills
the whole group; the launch path does not, so behavior is asymmetric.

**Fix.** Replace the built-in escalation with a custom watchdog that escalates to a
group SIGKILL (Unix) / tree kill (Windows) after the grace period, mirroring the
stop path. Apply the same policy to health-check probes or document the
single-process assumption for probes.

**Acceptance checklist**
- [x] After Cancel + grace, the whole process group receives SIGKILL on Unix; Windows terminates the tree.
- [x] Unix regression test: command spawns a background child that traps/ignores SIGTERM; after `timeout`, the child is gone.
- [x] The interruption path (SIGINT/SIGTERM to the tool) uses the same escalation.
- [x] Health-check probes: same treatment or an explicit documented decision.
- [x] Existing interrupt tests still pass; `go test -race` green; Windows/macOS cross-builds compile.

**Analysis notes:** IMPLEMENTED. `launchCommand` and `runHealthCheck` capture the process start time with `processStartTime(pid)` after `Start` and pass a `trackedProcess` entry to `waitForCommand`/`runHealthCheck`. On timeout, interruption or probe timeout, `terminateProcessGroup` sends the group SIGTERM and the escalation group SIGKILL through `signalGroupAfterVerify` (fresh identity re-verification via `recheckStartTime`/`confirmIdentity`; when the leader is gone, a still-alive group is signaled safely via `processGroupAlive` without touching a reused PID), synchronously waits the grace period and awaits the group teardown before returning. The escalation is no longer a detached background goroutine. Regression tests: `TestLauncher_TimeoutKillsChildThatIgnoresSIGTERM`, `TestLauncher_TimeoutLeaderExitsWhileChildIgnoresSIGTERM`, `TestLauncher_InterruptionLeaderExitsWhileChildIgnoresSIGTERM`, `TestKillProcessGroupWithWatchdog_LeaderGone`. All checklist items addressed; Windows/macOS cross-builds compile.

---

## BUG-04 · Medium · Subcommands ignore the signal context and bypass the unified error path

**Area:** `cmd/launch-maestro-cli/main.go` (`runCommand`, `stopCmd`, `stopAllCmd`;
all subcommand FlagSets).

**Problem.** `stop`/`stop-all` use `context.Background()`, so Ctrl+C cannot
interrupt a `stop-all` that may wait up to 2× the grace period per dependency level.
All subcommand FlagSets use `flag.ExitOnError`, so a parse error calls `os.Exit(2)`
directly, bypassing `main`'s error printing and the deferred `cancel()`.

**Fix.** Pass `ctx` into every subcommand handler and honor it in wait loops.
Switch FlagSets to `flag.ContinueOnError` and route parse errors through the single
error path, preserving the exit code for usage errors.

**Acceptance checklist**
- [x] No `context.Background()` remains in subcommand handlers; all receive `ctx` from `main`.
- [x] Test (`TestStopAllCmd_CanceledContext`): a canceled context aborts the `stop-all` wait promptly and returns an interruption error.
- [x] All subcommand FlagSets use `ContinueOnError`; parse errors print via the unified path.
- [x] Exit code for usage errors is `2`, documented in README "Exit status".
- [x] Manual check: Ctrl+C during `stop-all` exits non-zero with a clear message.

**Analysis notes:** IMPLEMENTED. All subcommand handlers accept `ctx` from main and pass it to `store.Stop`/`store.StopAll`/`runner.StopAll`. All FlagSets use `ContinueOnError` with unified error printing. `main()` uses `isUsageError()` — usage errors (`errRestartWithSubcommand`, `errUnknownCommand`, flag parse errors) → exit code 2; interruption and all other errors → exit code 1 (T056/T062/T067). Canceled-context-during-stop-all test `TestStopAllCmd_CanceledContext` added to main_test.go. README "Exit status" table updated with codes 1 (interruption) and 2 (usage errors). Note: `TestRun_ConcurrentLaunchRefused` (BUG-05) tests concurrent launch refusal and PID record preservation, not exit codes; exit-code 2 coverage is tested separately per T056/T067.

---

## BUG-05 · Medium · Check-and-launch race between concurrent invocations

**Area:** `cmd/launch-maestro-cli/main.go` (`run`), `internal/launcher/pidstore.go`,
`internal/launcher/filelock_*.go`.

**Problem.** `run()` checks `RunningProcesses()` and then calls `LaunchAll()` with
no inter-process lock spanning the whole operation. Two concurrent launches can
both pass the check; the second overwrites PID-store entries and orphans processes.
The existing flock only protects individual read-modify-write cycles.

**Fix.** Hold a launch lock (a dedicated `<config>.launch.lock` or the store lock)
across the running-check and the launch, or re-check atomically under the lock.
flock is released by the OS on process death, so no stale-lock cleanup is needed.

**Acceptance checklist**
- [x] The running-check and the launch are protected by one inter-process lock (or an atomic re-check).
- [x] Test (`TestRun_ConcurrentLaunchRefused`): two concurrent launches of the same config → the second is refused; no PID entries are overwritten.
- [x] `-restart` still works: stop + relaunch happen under the same lock.
- [x] The lock is released on error and on interruption (verified by a follow-up launch in the test).
- [x] Concurrency test passes with `-race`.

**Analysis notes:** IMPLEMENTED. `run()` now acquires the store lock via `store.Lock()` and calls `store.Load()` under the lock so the running-check observes entries from another invocation waiting on the lock (T058/T059 area). The filelock helpers (`acquireFileLock`/`releaseFileLock`) are used per-platform. Concurrency test `TestRun_ConcurrentLaunchRefused` added to main_test.go.

---

## BUG-06 · Medium (security/privacy) · Secrets leak into Info-level logs via full argv

**Area:** `internal/launcher/launcher.go` (`launchCommand`: `"preparing command"`
logs `cmd` + `args`; `"launching"` logs `full_cmd`).

**Problem.** Args are logged verbatim at Info level after env expansion, so tokens
passed as `--token $TOKEN` end up in stderr logs. This contradicts the care taken
by the Windows percent-warning, which deliberately never prints argument text.

**Fix.** Move full argv logging to Debug level (or redact env-derived values);
keep name/cwd/detach at Info.

**Acceptance checklist**
- [x] Info-level entries no longer contain argument values or the full command line.
- [x] Full argv is available only at Debug (or in redacted form).
- [x] Test captures log output and asserts argument values are absent at the default level.
- [x] README notes how to enable debug logging (cross-ref FEA-04).

**Analysis notes:** IMPLEMENTED. `"launching"` full_cmd moved from Info to Debug (line 312). `"preparing command"` at Info level (line 305) logs only `"name"`, not args. No argument values or secrets appear at Info level. Log capture test `TestLauncher_DoesNotLogArgsAtInfo` added to launcher_test.go asserting secrets are absent from text-format output.

---

## BUG-07 · Low · `interruptionError` hardcodes `context.Canceled`

**Area:** `internal/launcher/launcher.go` (`interruptionError`, the `skipped > 0` branches).

**Problem.** When commands were skipped, the error wraps a hardcoded
`context.Canceled` instead of `ctx.Err()`. For API consumers using a deadline
context, the reported cause is wrong (`DeadlineExceeded` is reported as canceled).
The `skipped == 0` branch already wraps `ctx.Err()` correctly.

**Acceptance checklist**
- [x] All branches wrap `ctx.Err()`; message format is unchanged.
- [x] Unit test: deadline-exceeded context with skipped commands → `errors.Is(err, context.DeadlineExceeded)` is true.
- [x] Signal-interruption tests still pass unchanged.

**Analysis notes:** IMPLEMENTED. `interruptionError` (internal/launcher/launcher.go lines 249-271) wraps `ctx.Err()` in all branches — `skipped == 0` and `skipped > 0` — so `context.DeadlineExceeded` is preserved for deadline contexts (T062). Interruption now exits with code 1 (not 2). Unit test `TestLauncher_InterruptionError_DeadlineExceeded` added to launcher_test.go asserting `errors.Is(err, context.DeadlineExceeded)`.

---

## BUG-08 · Low · `stop-all` claims "all commands stopped" when everything was already gone

**Area:** `cmd/launch-maestro-cli/main.go` (`stopAllCmd`).

**Problem.** With tracked entries that are all already dead (`StopResultGone`),
`leftUntouched == 0` and the success line "all commands stopped" is printed.
README promises the success line only when a process was actually stopped.

**Acceptance checklist**
- [x] Actual stops are counted; the all-gone case prints an accurate summary (e.g. "nothing to stop, all tracked processes already exited").
- [x] Partial and all-stopped cases keep their current output; exit codes unchanged.
- [x] Tests cover all-gone / partial / all-stopped scenarios.
- [x] README wording and behavior match.

**Analysis notes:** IMPLEMENTED. `stopAllOutput` (cmd/launch-maestro-cli/main.go lines 635-663) prints "nothing to stop, all tracked processes already exited" when all tracked processes are already gone (BUG-08 wording fix per spec.md:100). `stopAll` now sends results to `resultCh` even when `Stop()` returns an error (T059), so errored stops are counted as `LeftUntouched`. Tests `TestStopAllOutput_AllGone`, `TestStopAllCmd_AllStopped` and `TestStopAllCmd_PartialStopped` added to main_test.go covering the all-gone exact wording, all-stopped and partial scenarios.

---

## BUG-09 · Low (Windows) · Case-sensitive env-key dedup in `buildEnv`

**Area:** `internal/launcher/launcher.go` (`buildEnv`).

**Problem.** Inherited env is filtered with a case-sensitive map lookup. Windows
env keys are case-insensitive, so `Path` (inherited) and `PATH` (custom) both end up
in the child environment with unpredictable precedence.

**Acceptance checklist**
- [x] On Windows, key comparison is case-insensitive (`strings.EqualFold` or normalized keys); the custom value always wins.
- [x] Unix behavior is unchanged (keys stay case-sensitive).
- [x] Unit test (`TestBuildEnv_CustomEnvOverridesInherited`): `Path`/`PATH` collision.
- [ ] Verified by the Windows CI job once FEA-01 lands.

**Analysis notes:** CODE IMPLEMENTED. `buildEnv` (internal/launcher/launcher.go lines 735-772) uses `strings.EqualFold`/`strings.ToUpper` on Windows for case-insensitive key matching, and `==`/identity on Unix. Custom keys are appended after inherited ones, so the custom value wins. Unit test `TestBuildEnv_CustomEnvOverridesInherited` added to launcher_test.go.

---

## BUG-10 · Low · `AddCommand` rollback leaves `Warnings` mutated

**Area:** `internal/config/config.go` (`AddCommand`, `validate`).

**Problem.** On validation failure the appended command is truncated, but
`validate()` has already reset/repopulated `c.Warnings`, so a failed `Add` mutates
the config's observable state.

**Acceptance checklist**
- [x] A failed `AddCommand` leaves the config fully unchanged, including `Warnings` (snapshot/restore or validate-on-copy).
- [x] Test (`TestConfig_AddCommand_FailureLeavesWarningsUnchanged`): failed add → `Commands` and `Warnings` equal their pre-call values.
- [x] Successful add still refreshes warnings as before.

**Analysis notes:** CODE IMPLEMENTED. `AddCommand` (config.go lines 594-603) snapshots both `Commands` and `Warnings` before appending and restores both on validation failure. Test `TestConfig_AddCommand_FailureLeavesWarningsUnchanged` already exists in config_test.go.

---

## BUG-11 · Low · `-restart` is silently ignored when a subcommand is given

**Area:** `cmd/launch-maestro-cli/main.go` (`runCommand`).

**Problem.** `launch-maestro-cli -restart list` accepts the flag and ignores it.
An explicit user flag should not be silently discarded.

**Acceptance checklist**
- [x] Behavior decided: reject with a usage error (recommended) or print a warning.
- [x] Test (`TestRunCommand_RejectsRestartWithSubcommand`): covers `-restart` + subcommand.
- [x] README documents the behavior (`-restart` only valid for main command, rejected with exit code 2).

**Analysis notes:** CODE IMPLEMENTED. `runCommand` (cmd/launch-maestro-cli/main.go lines 119-122) returns `errRestartWithSubcommand` when `-restart` is used with a subcommand. Test `TestRunCommand_RejectsRestartWithSubcommand` already exists in main_test.go. README `-restart` section documents rejection with subcommands.

---

## BUG-12 · Low (tooling) · `make fmt-check` does not check formatting — ALREADY RESOLVED

**Area:** `Makefile` (`fmt-check` target).

**Status:** Already resolved. The `fmt-check` target already uses `golangci-lint fmt --diff` (v2), which correctly detects unformatted code. No change needed.

**Acceptance checklist**
- [x] `fmt-check` uses `golangci-lint fmt --diff` (v2) and fails on an unformatted file.
- [x] Verified locally: introduce a formatting violation → target fails; clean tree → passes.
- [x] CI uses the fixed target; runtime of the lint step is not duplicated.

**Analysis notes:** STATUS CONFIRMED from file inspection: Makefile `fmt-check` target (line 60-62) uses `golangci-lint fmt --diff` (v2). CI workflow `.github/workflows/ci.yml` lint job calls `make fmt-check`. Verified `golangci-lint v2.15.0` is installed locally. Local verification completed (T078): introducing a formatting violation made `make fmt-check` fail, and a clean tree passed.

---

## BUG-13 · Low (docs) · AGENTS.md describes implementations that no longer exist

**Area:** `AGENTS.md`.

**Problem.** It claims durations use `time.ParseDuration` and env expansion uses
`os.ExpandEnv`. Both were replaced by custom implementations (seconds parser with
range validation; custom expander with `${VAR:-default}` / `${VAR:?msg}` / `$$`).
This systematically misleads AI agents and contributors.

**Acceptance checklist**
- [x] Duration and env sections describe the actual custom implementations and their limits.
- [x] All other technical claims in AGENTS.md audited against the code (shell handling, PID identity, file locking).
- [x] Cross-check with README for consistency; re-verify after FEA-05 / FEA-06 land.

**Analysis notes:** COMPLETE. AGENTS.md Duration and env sections now describe `config.ParseDurationSeconds` and custom expander (verified in diff). Other technical claims audited: concurrency section mentions sync.WaitGroup, errCh, mutex, context propagation — all match the code. Shell handling documented via `mattn/go-shellwords`. PID identity and file locking covered in `internal/launcher`. Cross-checked with README for consistency.

---

## BUG-14 · Low (cosmetic) · `list` table pads by byte length, breaking alignment for non-ASCII names

**Area:** `cmd/launch-maestro-cli/main.go` (table width computation and padding in `listCmd`).

**Problem.** `len(cell)` counts bytes; Cyrillic/CJK names misalign the columns.

**Acceptance checklist**
- [x] Width computed in runes (`utf8.RuneCountInString`) in `columnWidths`.
- [x] Test (`TestPrintTable_NonASCIINames`): non-ASCII names assert aligned output (padding by rune count).
- [x] ASCII output is byte-for-byte unchanged.

**Analysis notes:** IMPLEMENTED. `columnWidths` uses `utf8.RuneCountInString` for width. `printTable` pads cells by rune count, so multi-byte characters align correctly. ASCII output unchanged since `len(cell) == utf8.RuneCountInString(cell)` for ASCII. Test `TestPrintTable_NonASCIINames` added to main_test.go.

---

## Execution order and parallelization

### Hard ordering constraints

| Task | Must follow | Reason |
| --- | --- | --- |
| BUG-02 | BUG-01 | Same `pidstore.go` stop/identity code; BUG-02 reuses the re-verification helpers introduced by BUG-01. Sequential on one branch or stacked PRs. |
| BUG-05 | BUG-02 (merge order) | Both touch `pidstore.go` locking/update paths; merging BUG-05 first guarantees painful rebases. |
| BUG-08, BUG-11, BUG-14 | BUG-04, BUG-05 (merge order) | All touch `main.go`; land the behavioral fixes first, then the small UX fixes. |
| BUG-09 | FEA-01 (recommended) | Windows CI job is the only place the fix is truly verified. Code can be written earlier. |

### Recommended tracks (one branch per track)

| Track / branch | Tasks in order | Files owned |
| --- | --- | --- |
| A `fix/pidstore-safety` | BUG-01 → BUG-02 | `pidstore.go`, `sysproc_*`, README table |
| B `fix/launcher-runtime` | BUG-06 → BUG-03 → BUG-07 → BUG-09 | `launcher.go` (+ platform helpers) |
| C `fix/cli-context-and-lock` | BUG-04 → BUG-05 | `main.go`, pidstore locking |
| D `fix/cli-small-ux` | BUG-08 + BUG-11 + BUG-14 (one PR allowed) | `main.go` |
| E `fix/config-add-rollback` | BUG-10 | `internal/config/config.go` |
| F `chore/tooling-docs` | BUG-12 → BUG-13 | `Makefile`, `AGENTS.md` |

### Safe to run in parallel (different branches)

- **A ∥ B ∥ E ∥ F** — fully disjoint code areas; start all four immediately.
- **C** may be developed in parallel with A and B, but merge BUG-05 only after track A lands.
- **D** starts after C is merged.
- Minor conflict hotspot: `sysproc_unix.go` if B's group-kill watchdog reuses helpers
  touched by A — coordinate or rebase, the overlap is a few lines.

### Cross-file dependencies (see FEATURES.md)

- FEA-04 (logging flags) merges **after BUG-06**.
- FEA-11 (Put fail-fast policy) starts **after BUG-01 + BUG-02**.
- FEA-08 (status batching) starts **after BUG-02**.
- FEA-10 (CLI refactor) starts **after BUG-04, BUG-05, BUG-08, BUG-11, BUG-14**.
- FEA-01 (CI matrix) is independent of all bug tracks — start it on day one.
- BUG-13 should get a final re-check after FEA-05 / FEA-06 change config behavior.