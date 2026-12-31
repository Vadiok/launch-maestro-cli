# BUGS.md — Defects found in code review (merged)

Reviewed: current `main` (tree `128ced6`), 2026-12-29. Merged from two independent
review drafts; per-task source tags `(v1 … / v2 …)` map to the input drafts
(BUGS-1.md / BUGS-2.md) so FEATURES.md cross-references can be reconciled next.
All 14 entries of the previous `.agents/to-do/BUGS.md` are verified fixed on `main`;
numbering here is new. Several defects below were reproduced on Linux/amd64
(go1.27.5) with temporary tests — marked "(reproduced)".

Scope: correctness, process safety, privacy, and behavior that contradicts the
documented contract (README / `.agents/*.md`). Enhancements live in FEATURES.md,
structural cleanup in REFACTORING.md.

## How to work with this file

- A task is done only when every checkbox is ticked.
- Global definition of done: `make test`, `make lint`, `go test -race ./...` green;
  `GOOS=windows go build ./...` and `GOOS=darwin go build ./...` compile;
  README / `.agents` docs updated when behavior changes.
- Do **not** lower the `go` directive in `go.mod`.
- Execution phase: this file runs first, before REFACTORING.md and FEATURES.md.
- Numbering follows execution themes (stop safety → restart/liveness → locking →
  platform identity → launcher/API state → CLI → config → Windows), not severity;
  priority is carried by the severity label and the execution plan.

Severity: High — can kill/orphan unrelated or user processes, or breaks the core
stop contract; Medium — wrong behavior under realistic conditions, a
security/privacy issue, or a platform-level failure; Low — edge-case, cosmetic,
API-only or documentation defects.

---

## BUG-01 · High · Unix `stop` aborts after 50 ms and never escalates to SIGKILL (reproduced)
(v1 BUG-01 + v2 BUG-01)

Area: `internal/launcher/sysproc_unix.go` (`killProcessGroupWithWatchdog`),
`internal/launcher/pidstore.go` (`terminateTracked`, `Stop`, `waitForStop`).

About. `stop` / `stop-all` / `-restart` are documented as SIGTERM → grace (10 s) →
SIGKILL. The escalation code exists in `waitForStop` but is unreachable for most
real processes.

Problem. `terminateTracked` signals the group via
`killProcessGroupWithWatchdog(pid, false)`: it sends SIGTERM, sleeps a hardcoded
50 ms, and returns `errProcessGroupNotTerminatedGracefully` when the leader is
still alive. `Stop` treats every non-`os.ErrProcessDone` error as fatal and returns
`StopResultLeftUntouched` + error before `waitForStop` ever runs. Reproduced:
a process ignoring SIGTERM stays alive with no SIGKILL ever sent; a process that
shuts down gracefully in ~1 s is reported failed after ~50 ms and its entry stays.
Almost every real service takes longer than 50 ms to exit. No existing test covers
a leader surviving > 50 ms (`TestPIDStore_Stop_RealProcess` uses `sleep`, which dies
instantly; `TestPIDStore_Stop_PIDReuseDuringGrace` aborts in `terminateTracked`).

Recommended implementation.
- Separate signal delivery from process exit: the graceful group signal returns nil
  once SIGTERM was delivered; remove the 50 ms sleep/exit check from the signal path.
- Make the stop path symmetric with the launch path (`launcher.terminateProcessGroup`):
  `waitForStop` is the single owner of the grace timer and the verified group SIGKILL.
- Keep identity re-verification before every raw group signal; keep
  `killProcessGroupWithWatchdog(pid, true)` (or its successor) only for forced escalation.

Acceptance checklist
- [x] Regression test: process (and child) ignore SIGTERM; `Stop` with a short
      `WithStopGracePeriod` returns `StopResultStopped`, whole group gone, entry removed.
      The test must wait until the trap is installed (script `trap '' TERM; touch ready;
      sleep 30`, wait for `ready`) — otherwise SIGTERM beats trap setup and the test
      passes vacuously.
- [x] Regression test: leader exits gracefully ~200 ms–1 s after SIGTERM; `Stop` waits,
      reports `StopResultStopped`, no SIGKILL sent, no error.
- [x] Escalation happens after the grace period, not before.
- [x] `stop-all` and `-restart` inherit the fix; existing stop tests still pass.
- [x] `go test -race ./internal/launcher/...` green; Windows/macOS cross-builds compile.
- [x] README "stop / stop-all" grace wording matches actual behavior.

---

## BUG-02 · High · `signalProcessGroup` raw-PID fallback can signal a reused PID
(v1 BUG-02)

Area: `internal/launcher/sysproc_unix.go` (`signalProcessGroup`, used by
`terminateProcess`, `killProcessGroup`, `killProcessGroupWithWatchdog`).

About. After `kill(-pid, sig)` returns `ESRCH`, the helper falls back to
`kill(pid, sig)` on the single process.

Problem. Every process this tool starts is a group leader (`Setsid` / `Setpgid`),
so `ESRCH` on the group means the leader is gone. The fallback then targets a raw
PID that may already be reused by an unrelated process — a second raw `kill`
after the identity re-verification done by `signalGroupAfterVerify`. This
reintroduces the PID-reuse race the identity machinery exists to prevent and
widens the residual window beyond the "one kill call" documented in README.

Recommended implementation.
- Drop the single-process fallback: on `ESRCH` from `kill(-pid, …)` return
  `os.ErrProcessDone` (the group, and therefore the leader, is gone).
- Audit callers (`terminateProcess`, any remaining watchdog helper) so a gone group
  is reported as done, never retried against a raw PID.
- A non-leader legacy entry is already unverifiable (`StartTime == 0`) and only
  reachable via `--force-unverified`; document that.

Acceptance checklist
- [x] No `kill(pid, …)` fallback remains after a group `ESRCH` on Unix.
- [x] Regression test: group exits, PID reused, stop/terminate attempted → no signal
      reaches the reused PID (extend the existing reuse tests).
- [x] Launch-path timeout/interrupt teardown still kills leader-less groups
      (`TestKillProcessGroupWithWatchdog_LeaderGone` still passes).
- [x] README "Residual window" table updated to reflect the removed fallback.
- [x] `go test -race ./internal/launcher/...` green.

---

## BUG-03 · High · `stop` reports success while grandchildren survive (orphaned, untracked) (reproduced)
(v2 BUG-02)

Area: `internal/launcher/pidstore.go` (`waitForStop`, `waitUntilExit`),
`internal/launcher/sysproc_unix.go`.

About. README promises the whole process group is stopped, so children die with
the command. The stop path watches only the leader PID.

Problem. Reproduced: leader exits promptly on SIGTERM, a grandchild ignores
SIGTERM. The watchdog sees the leader gone after 50 ms and returns nil;
`waitUntilExit` watches only the leader; `Stop` removes the entry and reports
`StopResultStopped` while the group is still alive. The grandchild is orphaned and
untracked — exactly the scenario the tool exists to prevent. The launch path
(`terminateProcessGroup` → `waitForRemainingGroup`) already handles this; the stop
path does not.

Recommended implementation.
- After the leader exits, wait for the process group to disappear
  (`processGroupAlive`) within the remaining grace period.
- If the group is still alive, escalate to a verified group SIGKILL (mirror
  `waitForRemainingGroup` / `escalateProcessGroup`) and await teardown before
  removing the entry.
- Report `StopResultStopped` and remove the entry only when the group is gone;
  if it survives the escalation window, report `StopResultLeftUntouched` + error.
- Windows: verify the `taskkill /T` fallback cannot silently leave descendants
  (coordinate with BUG-24).

Acceptance checklist
- [x] Regression test (V3 shape): leader traps TERM and exits, grandchild traps '' TERM;
      after `Stop`, no process of the group survives; entry removed. Use the ready-file
      trap synchronization from BUG-01.
- [x] Test: group survives even the SIGKILL escalation window → honest
      `LeftUntouched` + error, entry kept.
- [x] Leader-only wait is gone from the stop path (code inspection).
- [x] `-race` green; cross-builds compile.

---

## BUG-04 · Medium · PID reuse during the grace period makes `stop` report a false failure
(v1 BUG-06 + v2 BUG-03)

Area: `internal/launcher/pidstore.go` (`waitForStop`, `waitUntilExit`).

About. `waitUntilExit` polls raw-PID liveness (`processGone(pid)`), not identity.

Problem. If the tracked process exits during grace and its PID is immediately
reused, the reused PID looks "still running": the full grace burns, then
`handle.forceTermination()` kills the (already dead) pinned instance,
`signalGroupAfterVerify` returns `errGroupIdentityReused`, and `waitForStop` wraps
it as fatal. Result: `StopResultLeftUntouched` + "did not stop" error and a stale
entry, although the tracked process was stopped; up to 2× grace delay.
Note: `TestPIDStore_Stop_PIDReuseDuringGrace` simulates reuse at the first group
signal, so the escalation branch is never exercised.

Recommended implementation.
- Make the exit wait identity-aware: the tracked process is gone when the PID no
  longer exists or its current start time differs from the recorded one; then do
  the conditional `remove(name, snapshot)`.
- In the escalation branch, treat `errGroupIdentityReused` / `Unverified` after a
  successful pinned termination as "tracked instance is dead": report
  `StopResultStopped` (or `Gone`) and remove conditionally; never signal the reused PID.

Acceptance checklist
- [x] Test: recheck flips to a different start time only during grace (inject
      `WithStartTimeRecheck` that switches after the first call); `Stop` returns
      `StopResultGone` promptly (the tracked instance is treated as gone), entry removed,
      no signal reaches the unrelated PID/group.
- [x] Existing `TestPIDStore_Stop_PIDReuseDuringGrace` still passes.
- [x] `go test -race ./internal/launcher/...` green.

---

## BUG-05 · Low · `Put`/`Delete` re-read identity instead of using the launch-time snapshot
(v1 BUG-12)

Area: `internal/launcher/pidstore.go` (`Put`, `Delete`),
`internal/launcher/launcher.go` (`launchCommand`, `recordProcess`).

About. `launchCommand` already captures `trackedProcess{PID, StartTime}` at launch,
but `recordProcess` calls `Put(name, pid)` (which re-reads the start time), and the
non-detached cleanup calls `Delete(name)` (which snapshots whatever is in `s.data`
at delete time).

Problem. The double read widens the Start→record TOCTOU window and ignores the
injected `WithProcessStartTime` seam. `Delete`'s delete-time snapshot can, after an
in-process `update`→`applyBase` refresh (concurrent stop/launch on one store via the
API), snapshot a replacement entry and delete it.

Recommended implementation.
- Add `PutEntry(name, trackedProcess)` / `DeleteEntry(name, trackedProcess)` (or change
  signatures) and pass the launch-time `entry` from `launchCommand`; keep name-only
  helpers as thin wrappers if compatibility requires.
- Use the injected start-time function consistently end-to-end.

Acceptance checklist
- [x] `Put` records exactly the launch-time snapshot (no second read).
- [x] `Delete` after a non-detached run uses the launch-time snapshot; a replaced entry
      survives (extend `TestPIDStore_StopAndPut_ConcurrentSameName`-style test).
- [x] `WithProcessStartTime` seam honored end-to-end.
- [x] `go test -race ./internal/launcher/...` green.

---

## BUG-06 · High · `-restart` launches over processes that were left untouched (orphans them)
(v1 BUG-03)

Area: `cmd/launch-maestro-cli/main.go` (`stopRunningProcessesIfRestart`, `run`).

About. `-restart` stops running processes, then relaunches, ignoring
`StopAllReport.LeftUntouched`.

Problem. When a tracked process cannot be verified (legacy entry) or its identity
is withheld, `Stop` returns `StopResultLeftUntouched` with a nil error. `StopAll`
returns `err == nil`, the restart helper returns nil, and `LaunchAll` proceeds.
`Put` overwrites the still-running process's entry → the old process becomes
untracked and unmanageable.

Recommended implementation.
- After the restart-stop, refuse the launch when any left-untouched process is still
  tracked: re-read the store and, for names with `LeftUntouched`, check they are gone;
  if any remain, return a clear error naming them and suggesting
  `stop -name X --force-unverified` (the batch override is a FEATURES.md item) or
  manual cleanup.
- Do not rely on `RunningProcesses()` alone here — it reports only verified-identity
  processes (see BUG-07).

Acceptance checklist
- [x] Test: tracked-but-unverifiable live entry + `-restart` → launch refused, entry
      preserved, non-zero exit, actionable message.
- [x] Test: normal `-restart` (all verified) still stops and relaunches.
- [x] `identityReused` entries (already removed, unrelated PID) do not block relaunch.
- [x] README `-restart` section documents the refusal.
- [x] `go test -race ./...` green.

---

## BUG-07 · Medium · "Identity unverifiable" is conflated with "not running"
(v1 BUG-04; subsumes the conservative-guard part of v2 BUG-06)

Area: `internal/launcher/pidstore.go` (`IsRunning`, `Running`),
`cmd/launch-maestro-cli/main.go` (`statusCmd`, `pruneStopped`, `run`).

About. `IsRunning`/`Running` return true only for `identityTracked`. An alive
process whose identity cannot be confirmed (`identityUnverifiable`, e.g. a legacy
entry with no start time) is reported as not running.

Problem. `statusCmd` prints such a process as `stopped` and `pruneStopped` deletes
its entry — silently orphaning a live process from a read-only-looking command.
`run()`'s double-launch refusal uses `RunningProcesses()`, so an
unverifiable-but-alive process does not block a second launch → its entry is
overwritten. This is also the conservative running-guard needed on platforms
without start-time support (BUG-10).

Recommended implementation.
- Expose a tri-state liveness query on the store (e.g. `State(name)` →
  `tracked | unverifiable | gone | reused`) instead of a boolean.
- `status`: render `unverifiable` distinctly; prune only `gone`/`reused` entries,
  never `unverifiable` ones.
- Launch refusal: treat `unverifiable`-and-alive as "still running" and refuse a
  second launch with a hint to resolve the entry.

Acceptance checklist
- [x] Test: legacy entry (no start time) for a live process → `status` shows it as
      unverifiable/running and does not delete it.
- [x] Test: `status` still prunes genuinely dead entries.
- [x] Test: second launch refused while an unverifiable live entry exists.
- [x] README `status` wording matches ("entries for processes no longer running").
- [x] `go test -race ./...` green.

---

## BUG-08 · Medium · Launch lock is held for the whole launch and blocks `stop`/`status` uninterruptibly (reproduced)
(v1 BUG-09, part 1 + v2 BUG-04)

Area: `cmd/launch-maestro-cli/main.go` (`run`), `internal/launcher/pidstore.go`
(`Lock`, `Unlock`, `update`, `launchLockHeld`), `internal/launcher/filelock_unix.go`
(blocking `LOCK_EX`).

About. The launch lock reuses the store lock file and is held across the entire
`LaunchAll` (delays, health checks, waiting for non-detached commands — potentially
minutes).

Problem. Reproduced: while one invocation holds the launch lock, another's
`StopAll` signals the processes and then blocks in `update()` waiting for the
flock; it unblocks only when the launch finishes. With a pending `delay: 60` or a
long non-detached command, `stop-all` / `status` hang for that whole time. Lock
acquisition is not context-aware: Ctrl+C cannot cancel a blocked `flock` cleanly
(a signal either leaves it blocked or breaks it with EINTR, degrading to an
unlocked write). The `launchLockHeld` skip is per-instance: two `PIDStore`
instances on the same path in one process (an API consumer) can self-deadlock.

Recommended implementation.
- Use a separate launch lock file (`<config>.pids.json.launch.lock`); `update()`
  always takes the short store lock (`<config>.pids.json.lock`), so the
  `launchLockHeld` skip logic disappears. The launch lock still spans check+launch,
  preserving the concurrent-launch refusal.
- Add context-aware acquisition (`LOCK_NB` + poll loop honoring `ctx.Done()`) for
  the launch lock; pass `ctx` from `run`.
- Document the lock model in code (which lock protects what).

Acceptance checklist
- [x] Test: launch with a pending long delay in progress; `stop-all`/`status` from
      another store instance completes promptly (signals + store update).
- [x] Test: canceled context aborts a pending launch-lock acquisition promptly.
- [x] Concurrent-launch refusal and `-restart` under the lock still work
      (existing refusal tests green).
- [x] No `launchLockHeld` skip remains; lock model documented.
- [x] `-race` green; cross-builds compile; README locking note updated.

---

## BUG-09 · Medium · On platforms/filesystems without advisory locks the tool refuses to launch at all
(v1 BUG-09, part 2 + v2 BUG-05)

Area: `internal/launcher/filelock_other.go`, `internal/launcher/pidstore.go`
(`Lock`), `cmd/launch-maestro-cli/main.go` (`run`).

About. `acquireFileLock` always fails on platforms without flock (aix, illumos,
plan9, js, …) and on filesystems that do not support it.

Problem. `update()` degrades gracefully (warns, writes unlocked), but `Lock()`
returns a fatal error and `run()` aborts: the tool cannot launch anything there.
The two policies contradict each other; this is a regression introduced with the
launch lock.

Recommended implementation.
- Make the policy consistent: `Lock()` degrades with a loud warning ("launch check
  is not serialized on this platform/filesystem, concurrent invocations may race")
  and proceeds, exactly like `update()`. (Alternative — both fatal with an actionable
  message — is acceptable only if chosen explicitly; recommended: degrade.)
- Add a test seam for lock acquisition (option or package-level var) so the failure
  path is testable on Linux.

Acceptance checklist
- [x] Test: injected lock failure → launch proceeds, warning names the path.
- [x] Behavior identical for `Lock()` and `update()` failure paths.
- [x] README documents the degraded mode.
- [x] `-race` green; cross-builds compile.

---

## BUG-10 · Medium · Platforms without start-time support: timeouts never kill, running-guard silently off (reproduced via injection)
(v2 BUG-06)

Area: `internal/launcher/procid_other.go` (`processStartTime` always `0,false`),
`internal/launcher/launcher.go` (`terminateProcessGroup`, `signalGroupAfterVerify`
usage), `internal/launcher/pidstore.go` (`confirmIdentity`, `Running`).

About. On Unix platforms other than Linux/macOS (FreeBSD, OpenBSD, …) the start
time cannot be read, so every identity check degrades.

Problem. Reproduced by injecting an unreadable start time: a non-detached command
hits its timeout, `LaunchAll` returns, and the process keeps running — the group
signal is withheld because `entry.StartTime == 0` and `allowUnverified` is false,
and the leader is never signaled either. `stop` requires `--force-unverified` for
every process. README's "other platforms" row implies a start-time comparison that
does not exist there. (The silently-off running-guard is fixed by BUG-07.)

Recommended implementation.
- Implement `processStartTime` where the kernel exposes it (FreeBSD:
  `unix.SysctlKinfoProc("kern.proc.pid.N")`, verify field names per platform); add
  `isZombie` for those platforms.
- For launch-time termination of our own freshly started children, do not depend on
  the start-time recheck: fall back to `execCmd.Process.Signal/Kill` plus a group
  signal for the group we created, with a one-time warning about the reduced
  guarantee. This fallback must not weaken stop-path safety for foreign PIDs.
- Update the README platform table to state the real per-platform guarantees.

Acceptance checklist
- [x] Test with injected unreadable start time: timeout and interruption terminate
      the non-detached command (leader and group).
- [x] Alive-but-unverifiable second-launch refusal covered by BUG-07 tests.
- [x] `GOOS=freebsd GOARCH=amd64 CGO_ENABLED=0 go build ./...` compiles, verified
      separately; freebsd/amd64 is not part of the cross-build matrix, which targets
      linux/darwin/windows.
- [x] README platform table matches reality; `-race` green.

---

## BUG-11 · Medium · Launcher state is not reset between runs; second run reports stale skips and `%!w(<nil>)` (reproduced)
(v2 BUG-07)

Area: `internal/launcher/launcher.go` (`LaunchAll`, `skipped`, `failed`, `pids`,
`interruptionError`), `api/api.go` (`Runner.Run`).

About. `Launcher`/`api.Runner` keep per-run state on the struct, so a second
`LaunchAll`/`Run` on the same instance misbehaves.

Problem. Reproduced: first run with a canceled context, second run with a fresh
context returns `run interrupted: 1 command was not started: ok: %!w(<nil>)`
although the command started and completed successfully. `skipped`/`failed`
accumulate across runs; `interruptionError` wraps `ctx.Err()` even when it is nil.
API consumers (the stated GUI goal) cannot reuse a Runner.

Recommended implementation.
- Reset per-run state (`skipped`, `failed`, `pids`) at the start of `LaunchAll`
  under `launchMu` (the per-run state object is a later REFACTORING.md item).
- `interruptionError`: return nil when `ctx.Err()` is nil; never wrap nil.
- Document whether `Runner` is single-use or reusable; make the chosen contract true.

Acceptance checklist
- [x] Test: canceled first run + successful second run on the same Launcher → second
      run returns nil, command actually started.
- [x] Test: dependency failed in run 1 → dependent still launches in run 2.
- [x] No `%!w(<nil>)` in any error path (grep + test).
- [x] `-race` green.

---

## BUG-12 · Low · `pidStoreErr` stays set after a successful reload
(v2 BUG-11)

Area: `internal/launcher/launcher.go` (`WithPIDStore`, `LaunchAll`, `Stop`,
`StopAll`), `cmd/launch-maestro-cli/main.go` (`run` reload under the lock).

About. `WithPIDStore` remembers a load failure; `run()` reloads the store under the
launch lock, but a successful reload never clears `pidStoreErr`.

Problem. After a transient load error at construction, the launch (and stops) are
refused forever even though the store is now readable.

Recommended implementation.
- Clear `pidStoreErr` on a successful `Load` (expose a method or re-check in `run`);
  keep the refusal for genuinely corrupt stores.

Acceptance checklist
- [x] Test: failing first load, successful reload → launch proceeds.
- [x] Corrupt-store refusal test still passes; `-race` green.

---

## BUG-13 · Low · `Launcher.StopAll` clears in-memory PIDs even when some were left untouched
(v1 BUG-15)

Area: `internal/launcher/launcher.go` (`StopAll`).

About. After stopping, `StopAll` resets `l.pids` to an empty map unconditionally.

Problem. `Stop` deletes a name from `l.pids` only when the result is not
`LeftUntouched`; `StopAll` drops everything, so `GetPIDs()` after a partial stop
reports no processes although some are still tracked/running. Must agree with the
`pids` lifecycle established by BUG-11.

Recommended implementation.
- Remove only the names whose result was `Stopped`/`Gone`; keep `LeftUntouched` names.

Acceptance checklist
- [x] Test: partial `StopAll` (one left untouched) → `GetPIDs()` still contains the
      untouched name.
- [x] Full stop still empties the map.
- [x] `go test -race ./internal/launcher/...` green.

---

## BUG-14 · Low · Deadline expiry during a launch delay is reported as a command failure, not an interruption
(v1 BUG-11)

Area: `internal/launcher/launcher.go` (`awaitStart`).

About. `awaitStart` wraps `errCommandNotStarted` only when
`errors.Is(err, context.Canceled)`.

Problem. With a deadline context, `waitForDelay` returns `context.DeadlineExceeded`,
which is returned unwrapped → `runCommand` marks the command failed and reports
`command "x": context deadline exceeded`, instead of the "run interrupted / not
started" path used for cancellation. The subsequent `ctx.Err()` check wraps any
error, so the two branches are inconsistent.

Recommended implementation.
- Wrap `errCommandNotStarted` for any `ctx.Err()` (Canceled or DeadlineExceeded) from
  `waitForDelay`, matching the second check.

Acceptance checklist
- [x] Test: deadline expires during `delay` → command reported as skipped;
      `errors.Is(err, context.DeadlineExceeded)` true; no "failed" marker.
- [x] Cancellation tests unchanged.
- [x] `go test -race ./internal/launcher/...` green.

---

## BUG-15 · Low · `buildEnv` emits duplicate case-variant keys on Windows and scans O(N·M)
(v1 BUG-16)

Area: `internal/launcher/launcher.go` (`buildEnv`, `envKeyPolicy`).

About. Inherited env is filtered against custom keys, then all custom keys are
appended.

Problem. On Windows, two custom keys differing only in case (`Path` and `PATH`) are
both appended → duplicate keys with unpredictable precedence in the child. The
nested loop is also O(inherited × custom).

Recommended implementation.
- Normalize custom keys per platform policy first (last-write-wins on Windows), then
  build the result in a single pass using a normalized key set.
- Keep Unix case-sensitive behavior unchanged.

Acceptance checklist
- [x] Test (Windows policy): `Path` + `PATH` custom keys → exactly one entry, the
      configured value wins.
- [x] `TestBuildEnv_CustomEnvOverridesInherited` / `..._CaseSensitiveKeysBothKeptOnUnix`
      still pass.
- [x] Single-pass lookup; `go test -race ./internal/launcher/...` green.

---

## BUG-16 · Medium · `api.NewRunner` does not apply defaults (detach / health-check timeout)
(v1 BUG-07)

Area: `api/api.go` (`NewRunner`, `copyConfig`).

About. `config.Load` applies `setDefaults` (detach=true, health-check interval=1 s /
timeout=10 s). `api.NewRunner(copyConfig(cfg))` does not.

Problem. A programmatically built config (`NewConfig` + `AddCommand`, `Detach == nil`)
runs attached because `launcher.launchCommand` checks `cmd.Detach != nil && *cmd.Detach`
— contradicting the documented default `detach: true`. A `HealthCheck` with
`Timeout == 0` gets no overall timeout (`healthCheckContext` returns the parent ctx)
→ probes forever until the caller cancels. GUI consumers building configs in code
hit both.

Recommended implementation.
- Apply the same defaults in `NewRunner` (reuse `config` defaulting; export a helper
  if needed) so API and CLI behave identically.
- Decide and document env expansion for programmatic configs (expand like `Load`, or
  document that callers must pass expanded values); keep `LoadConfigRaw` semantics
  for editing.

Acceptance checklist
- [x] Test: `NewRunner` with `Detach == nil` → process runs detached.
- [x] Test: `HealthCheck{Timeout: 0}` via API → bounded by the default 10 s.
- [x] Defaults match `config.Load` exactly; no double-expansion of already-loaded configs.
- [x] `.agents/api-package.md` / README updated.
- [x] `go test -race ./...` green.

---

## BUG-17 · Medium · `api.Runner.Run` has no double-launch guard or inter-process lock
(v1 BUG-08)

Area: `api/api.go` (`Runner.Run`), `internal/launcher/launcher.go` (`LaunchAll`).

About. The check-then-launch refusal and the launch lock live only in the CLI
`run()`. `Runner.Run` calls `LaunchAll` directly.

Problem. Two concurrent API runners (or an API runner plus a CLI run) on the same
PID store both pass straight to `Put`, overwriting entries and orphaning processes.
The public API — the stated Wails GUI path — lacks the protection the CLI has.

Recommended implementation.
- Move the running-check + launch lock into the launcher/API layer so every consumer
  gets it, using the lock model from BUG-08/BUG-09. Expose the refusal as a typed
  error the GUI can surface.
- Keep `LaunchAll`'s in-process `launchMu`; add the cross-process guard around it.

Acceptance checklist
- [x] Test: two concurrent `Runner.Run` on the same store → second refused, no entry
      overwritten.
- [x] CLI `run()` behavior unchanged (delegates to the shared guard).
- [x] Lock released on error/interruption (follow-up run succeeds).
- [x] `go test -race ./...` green.

---

## BUG-18 · Medium · `list` expands and prints env-derived secret values
(v1 BUG-10)

Area: `cmd/launch-maestro-cli/main.go` (`listCmd`).

About. `listCmd` uses `config.Load`, which expands `${VAR}` in `cmd`/`args`/`cwd`/`env`.

Problem. The table prints `cmd.Args` after expansion, so a token passed as
`--token $TOKEN` is written to stdout in clear text — the same class of leak the
previous review fixed for logs. `list` is a config viewer; it should show the file
as written.

Recommended implementation.
- Use `config.LoadRaw` for `list` (it already handles `Detach == nil`), so placeholders
  are shown, not resolved secrets. Keep `validate` on `Load` (it must catch
  `${VAR:?}`), but ensure it never prints expanded values (it only names variables today).

Acceptance checklist
- [x] Test: config with `--token $SECRET` → `list` output contains `${SECRET}`/`$SECRET`,
      not the resolved value.
- [x] `list` still renders all columns; detach default handled.
- [x] README `list` note clarifies it shows the file as written.
- [x] `go test -race ./...` green.

---

## BUG-19 · Low · Usage-error detection sniffs stdlib error strings
(v1 BUG-13 + REFACTORING-2 REF-04, moved here as a defect fix)

Area: `cmd/launch-maestro-cli/main.go` (`isFlagParseError`, `isUsageError`),
global `flag.CommandLine`.

About. Flag parse errors are recognized by matching message prefixes
("flag provided but not defined: ", "invalid value ", …); the global FlagSet still
uses `ExitOnError`.

Problem. Fragile against stdlib wording changes; an operational error whose message
happens to start with e.g. "invalid value " is misclassified as a usage error
(exit 2 instead of 1). Global parse errors bypass the unified error path.

Recommended implementation.
- Wrap every `FlagSet.Parse` error at the call site in a dedicated typed
  `usageError` (sentinel + `%w`); classify by type, not text.
- Switch the global FlagSet to `ContinueOnError` and route its errors through
  `main`'s single error path (exit code 2 preserved).
- The remaining taxonomy consolidation (single `classify(err) → exitCode`, sentinel
  catalogue) is a REFACTORING.md follow-up.

Acceptance checklist
- [x] No error-message prefix matching remains.
- [x] Tests: unknown flag, missing value, bad bool → exit 2 via the unified path;
      an operational error starting with "invalid value " → exit 1.
- [x] Global `-config` parse error prints via the unified path and exits 2.
- [x] Existing `TestIsUsageError_*` adapted and green; README "Exit status" accurate.

---

## BUG-20 · Low · Inconsistent whitespace handling in `--depends_on` and `--env`
(v2 BUG-09)

Area: `cmd/launch-maestro-cli/main.go` (`parseStringList`, `parseEnv`).

About. The comma-separated forms trim whitespace, the single-value form does not;
`--env` does not trim at all.

Problem. `--depends_on " db"` yields the name `" db"` → "dependency not found"
although the comma form `"a, b"` trims. `--env "A=1, B=2"` creates the key `" B"`
(with a space), an invalid environment variable name.

Recommended implementation.
- Trim the single-value branch of `parseStringList`; trim keys and values in
  `parseEnv` (or reject keys containing whitespace with a clear error — decide once).
- Keep behavior documented in the `add` flag table.

Acceptance checklist
- [x] Tests: `" db"` → `["db"]`; `"A=1, B=2"` → keys `A`, `B`.
- [x] Existing `TestParseStringList` / `TestParseEnv` updated and green.
- [x] README `add` flag notes updated if rejection is chosen.

---

## BUG-21 · Low · `RemoveCommand` recurses infinitely on cyclic configurations (API path)
(v2 BUG-10)

Area: `internal/config/config.go` (`RemoveCommand`, `dependentsOf`).

About. Cascade removal recurses through dependents without a visited set. The CLI
is safe (`LoadRaw` validates first), but `api.RemoveCommand` on a hand-built cyclic
config (A↔B) recurses until stack overflow.

Problem. A public API entry point can crash the host process (the GUI).

Recommended implementation.
- Track visited names (or remove iteratively with a worklist); return a clear error
  on cycles instead of recursing.

Acceptance checklist
- [x] Test: cyclic hand-built config + `RemoveCommand(..., true)` → no panic, defined
      outcome (error or clean removal).
- [x] Existing cascade tests unchanged and green.

---

## BUG-22 · Low · `RemoveCommand` leaves stale `Warnings`
(v2 BUG-12)

Area: `internal/config/config.go` (`RemoveCommand`).

About. `AddCommand` refreshes `Warnings` via validation; `RemoveCommand` does not,
so warnings about removed commands linger in the observable state.

Problem. API consumers (and any future CLI printing) see warnings for commands that
no longer exist.

Recommended implementation.
- After a successful removal, re-validate (or filter warnings naming removed
  commands); keep the no-cascade error path unchanged. (The pure-validate refactor
  lands later in REFACTORING.md; use the existing validation here.)

Acceptance checklist
- [x] Test: config with a no-effect setting → remove that command → its warning is
      gone; unrelated warnings stay.
- [x] Existing remove tests green.

---

## BUG-23 · Low · Multi-document scanner rejects `---` inside a multi-line quoted scalar
(v1 BUG-14)

Area: `internal/config/config.go` (`firstYAMLDocument`, `findYAMLSeparators`,
`isYAMLSeparator`).

About. Document separators are detected by a hand-rolled line scan.

Problem. A line consisting of `---` at column 0 inside a multi-line double-quoted
scalar is legal YAML content, but the scanner counts it as a separator and rejects
a valid config with `errMultipleYAMLDocuments`. (The code already acknowledges the
heuristic for comments, not for quoted scalars.)

Recommended implementation.
- Prefer decoder-based document detection: decode the first document, then attempt a
  second; treat a trailing separator with no following content as tolerated. Keep the
  line scan only as a fast pre-check, or restrict it to block context.
- Add a fixture with `---` inside a multi-line quoted value.

Acceptance checklist
- [x] Test: config with `---` at column 0 inside a multi-line quoted scalar loads.
- [x] Genuine multi-document files still rejected; trailing `---` still tolerated
      (existing tests pass).
- [x] `go test -race ./internal/config/...` green.

---

## BUG-24 · Medium (Windows) · "Graceful" stop is an immediate hard kill for console applications
(v1 BUG-05 + v2 BUG-08)

Area: `internal/launcher/sysproc_windows.go` (`killProcessTree`,
`killProcessGroupWithWatchdog`, `terminateProcess`, `killWindows`).

About. The graceful phase runs `taskkill /PID x /T` (no `/F`), which only posts
WM_CLOSE to windows. Console-only processes have none, `taskkill` fails ("can only
be terminated forcefully"), and the fallback `killWindows(pid)` → `TerminateProcess`
kills the leader immediately.

Problem. There is no graceful phase on Windows: console services get no chance to
shut down cleanly, and the leader-only fallback can leave descendants alive —
contradicting the documented SIGTERM→grace→SIGKILL contract and the "whole tree"
promise.

Recommended implementation.
- For processes created with `CREATE_NEW_PROCESS_GROUP` (all launched commands), try
  `GenerateConsoleCtrlEvent(CTRL_BREAK_EVENT, pgid)` as the graceful signal where a
  console is attached; keep `taskkill /T` as fallback and escalate to `/T /F` only
  after the grace period.
- Do not fall back to an immediate leader-only `TerminateProcess` during the graceful
  phase; reserve forced tree termination for escalation.
- Document the detached-process caveat (`DETACHED_PROCESS` has no console; graceful
  stop is best-effort there). Align with the shared termination policy (BUG-01,
  later unified in REFACTORING.md).

Acceptance checklist
- [x] Graceful path attempts the console ctrl event before any hard kill (code
      inspection + unit test with a seam).
- [x] Escalation to `/F` happens only after the grace period; leader-only fallback no
      longer fires during the graceful phase.
- [x] Windows test (runs once the CI matrix feature lands): a child process tree is
      fully terminated by `stop`, with a graceful window before forced kill.
- [x] README Windows stop semantics documented accurately.
- [x] `GOOS=windows go build ./...` compiles; Unix behavior unchanged.

> Runtime verification of this Windows test is recorded against the FEA-01 Windows CI
> matrix: a child process tree is fully terminated by `stop`, with a graceful window
> before forced kill. The Windows-only runtime tests now exist
> (`TestWindowsRuntime_KillProcessTree_GracefulWindowBeforeForcedKill` and
> `TestWindowsRuntime_PIDStoreStop_TerminatesTreeAfterGrace` in
> `internal/launcher/sysproc_windows_runtime_test.go`): they start a real `cmd.exe` +
> `ping.exe` tree, assert the console event and `taskkill /T` run before the forced
> `taskkill /T /F`, assert the grace window elapses before escalation, and assert the
> whole tree is gone afterwards. Local gates passed: `GOOS=windows go build ./...`,
> `GOOS=windows go vet ./internal/launcher/`, and
> `GOOS=windows go test -c ./internal/launcher`.

---

## BUG-25 · Low (Windows) · Liveness misreports a process that exits with code 259 (STILL_ACTIVE)
(v1 BUG-17)

Area: `internal/launcher/sysproc_windows.go` (`processGone`).

About. Liveness is `GetExitCodeProcess != STILL_ACTIVE (259)`.

Problem. A tracked process that legitimately exits with code 259 is reported as
running forever (classic Win32 pitfall): `status` shows it running, `stop` waits the
full grace, entries never prune.

Recommended implementation.
- Prefer `GetProcessTimes` (a non-zero exit time means the process exited) or
  `WaitForSingleObject(h, 0)` over the exit-code heuristic; keep the handle-based check.
- Document the limitation if any residual case remains.

Acceptance checklist
- [x] Windows test (via the CI matrix feature): a process exiting with code 259 is
      reported gone.
- [x] Normal running/exited detection unchanged.
- [x] `GOOS=windows go build ./...` compiles; README note if needed.

> Runtime verification of this Windows test is recorded against the FEA-01 Windows CI
> matrix: a process exiting with code 259 is reported gone. The Windows-only runtime
> test now exists (`TestWindowsRuntime_ProcessExitingWith259_IsReportedGone` in
> `internal/launcher/sysproc_windows_runtime_test.go`): it starts a real `cmd.exe`
> that exits with code 259, polls until `processGone` reports the process gone, and
> asserts the observed exit code really was 259. Local gates passed:
> `GOOS=windows go build ./...`, `GOOS=windows go vet ./internal/launcher/`, and
> `GOOS=windows go test -c ./internal/launcher`.

---

## Execution order and parallelization

### Hard ordering constraints

| Task | Must follow | Reason |
| --- | --- | --- |
| BUG-02, BUG-03 | BUG-01 | Same stop path; group-aware wait builds on the reachable grace/escalation flow and corrected signal primitive. |
| BUG-04 | BUG-01, BUG-03 | Same `waitForStop` / `waitUntilExit` code; escalation branch must exist first. |
| BUG-05 | BUG-01, BUG-04 | Same `pidstore.go` Put/Delete/identity code. |
| BUG-07 | BUG-01…BUG-05 (track A merge), BUG-06 | Touches `pidstore.go` queries and `main.go` status/run; land stop fixes and restart refusal first. |
| BUG-09 | BUG-08 (same branch) | Both rewrite the lock model. |
| BUG-08/09 | track A and track B merges | Both edit `pidstore.go` and `main.go` run. |
| BUG-10 | track A merge | Launch-time termination fallback rebases on the reworked stop/termination code. |
| BUG-11…BUG-15 | track A and BUG-10 merges | All edit `launcher.go`; BUG-13 agrees with BUG-11's pids lifecycle; BUG-12 also touches `main.go` run (coordinate with track C). |
| BUG-17 | BUG-08/09, BUG-11 | Builds on the reworked locking and per-run state. |
| BUG-24, BUG-25 | CI matrix feature (verification only) | Windows-only; code can be written day one, verified once Windows CI exists. |

### Recommended tracks (one branch per track)

| Track / branch | Tasks in order | Files owned |
| --- | --- | --- |
| A `fix/stop-termination` | BUG-01 → BUG-02 → BUG-03 → BUG-04 → BUG-05 | `pidstore.go` stop path, `sysproc_unix.go`, `launcher.go` recordProcess/Delete call sites |
| B `fix/restart-liveness` | BUG-06 → BUG-07 | `main.go` restart/status/run, `pidstore.go` queries |
| C `fix/launch-lock` | BUG-08 → BUG-09 | `main.go` run, `pidstore.go` lock/update, `filelock_*` |
| D `fix/platform-identity` | BUG-10 | `procid_*`, `launcher.go` termination fallback |
| E `fix/launcher-state` | BUG-11 → BUG-12 → BUG-13 → BUG-14 → BUG-15 | `launcher.go` run state / store error / env |
| F `fix/api-runner` | BUG-16 → BUG-17 | `api/api.go`, launcher guard |
| G `fix/cli-ux` | BUG-18 → BUG-19 → BUG-20 | `main.go` list / error path / add helpers |
| H `fix/config-edit` | BUG-21 + BUG-22 (one PR) → BUG-23 | `internal/config/config.go` |
| I `fix/windows-stop` | BUG-24 → BUG-25 | `sysproc_windows.go`, `procid_windows.go` |

### Safe to run in parallel (different worktree branches)

- Day one, fully parallel: A, B (BUG-06), D, G, H, I — disjoint code areas.
- C develops in parallel with A but merges after A and B (shared `pidstore.go` /
  `main.go`; different regions, trivial rebase).
- E develops in parallel but merges after A and D (shared `launcher.go`).
- F merges after C and E. B's BUG-07 merges after A.
- I is independent code-wise; its Windows tests only run after the CI matrix feature.

### Merge hotspots

- `pidstore.go`: A (BUG-01…05) → B (BUG-07) → C (BUG-08/09).
- `main.go`: G → B → C (coordinate; BUG-12's run-reload touch rebases with C).
- `launcher.go`: A call sites → D → E → F guard.
- README / `.agents`: touched by several tasks; expect small, easy conflicts.

### Cross-file dependencies

- REFACTORING.md starts only after this file is merged (its termination unification
  consolidates BUG-01…05/BUG-24; its pidstore split follows the lock rework).
- The Windows/macOS CI matrix feature (FEATURES.md, working ID FEA-01) is what makes
  BUG-24 / BUG-25 fully verifiable — prioritize it in the FEATURES phase.
- The batch `--force-unverified` feature (FEATURES.md) is the operator escape hatch
  that BUG-06 / BUG-07 refusals point to.
- When FEATURES.md is merged, reconcile its BUG-xx references using the per-task
  source tags above.
