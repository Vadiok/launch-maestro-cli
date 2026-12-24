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

## BUG-01 · High · Raw-PID group signals reintroduce the PID-reuse race in the stop path

**Area:** `internal/launcher/pidstore.go` (`waitForStop`, `terminateTracked`),
`internal/launcher/sysproc_unix.go` (`terminateProcess`, `forceKillProcess`), `README.md`.

**Problem.** After the grace period expires, `waitForStop` calls
`forceKillProcess(entry.PID)` — a `kill(-pid, SIGKILL)` by raw PID, not through the
pinned handle. If the tracked process exited right after SIGTERM and the PID was
reused (realistic in containers with a small `pid_max`), an unrelated process group
gets SIGKILL. `terminateTracked` has the same, smaller window: the group SIGTERM is
sent by raw PID right after the pinned signal. The README table claims
"Residual window: None" for Linux/Windows, which is overstated for the group-signal path.

**Fix.** Re-verify identity (start time) immediately before every raw-PID group
signal; on Linux deliver the escalated SIGKILL through the pidfd first and only then
signal the group after a fresh identity check. Correct the README guarantees table.

**Acceptance checklist**
- [ ] `waitForStop` no longer sends SIGKILL to a raw PID/group without a fresh identity re-verification.
- [ ] On Linux the escalation signals the pinned instance via pidfd before any group kill.
- [ ] `terminateTracked` skips or re-verifies the raw-PID group SIGTERM when identity cannot be re-confirmed.
- [ ] Regression test (inject a seam for identity/kill if needed): tracked process exits, PID is reused during the grace period → no signal reaches the unrelated PID/group.
- [ ] README "Residual window" table matches the actual guarantees per platform.
- [ ] `go test -race ./internal/launcher/...` green.

---

## BUG-02 · High · Unconditional PID-store entry removal can orphan a concurrently restarted process

**Area:** `internal/launcher/pidstore.go` (`Stop`, `checkIdentity` — the
`identityReused` / `identityGone` branches, `remove`, `update`).

**Problem.** After stopping (or finding the process gone/reused), the entry is
deleted by name unconditionally. A concurrent `-restart` may have already written a
*new* PID under the same name; the delete then removes the new record and the new
process becomes untracked and unmanageable.

**Fix.** Compare-and-delete: remove the entry only if `PID` and `StartTime` still
match the snapshot taken when the stop began, inside the same file-locked
read-modify-write (`update`).

**Acceptance checklist**
- [ ] `remove` (or a new conditional variant) deletes only when PID + StartTime match the snapshot.
- [ ] Both `checkIdentity` branches and the post-stop removal use the conditional delete.
- [ ] Test: stop of an old entry interleaved with `Put` of a new entry under the same name → the new entry survives.
- [ ] When the entry was already replaced, the command is reported as gone/reused and the new record is untouched.
- [ ] `go test -race ./internal/launcher/...` green.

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
- [ ] After Cancel + grace, the whole process group receives SIGKILL on Unix; Windows terminates the tree.
- [ ] Unix regression test: command spawns a background child that traps/ignores SIGTERM; after `timeout`, the child is gone.
- [ ] The interruption path (SIGINT/SIGTERM to the tool) uses the same escalation.
- [ ] Health-check probes: same treatment or an explicit documented decision.
- [ ] Existing interrupt tests still pass; `go test -race` green; Windows/macOS cross-builds compile.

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
- [ ] No `context.Background()` remains in subcommand handlers; all receive `ctx` from `main`.
- [ ] Test: a canceled context aborts the `stop-all` wait promptly and returns an interruption error.
- [ ] All subcommand FlagSets use `ContinueOnError`; parse errors print via the unified path.
- [ ] Exit code for usage errors is decided (keep `2`), documented in README "Exit status", and covered by a test.
- [ ] Manual check: Ctrl+C during `stop-all` exits non-zero with a clear message.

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
- [ ] The running-check and the launch are protected by one inter-process lock (or an atomic re-check).
- [ ] Test: two concurrent launches of the same config → the second is refused with the stop hint; no PID entries are overwritten.
- [ ] `-restart` still works: stop + relaunch happen under the same lock.
- [ ] The lock is released on error and on interruption (verified by a follow-up launch in the test).
- [ ] Concurrency test passes with `-race`.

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
- [ ] Info-level entries no longer contain argument values or the full command line.
- [ ] Full argv is available only at Debug (or in redacted form).
- [ ] Test captures log output and asserts argument values are absent at the default level.
- [ ] README notes how to enable debug logging (cross-ref FEA-04).

---

## BUG-07 · Low · `interruptionError` hardcodes `context.Canceled`

**Area:** `internal/launcher/launcher.go` (`interruptionError`, the `skipped > 0` branches).

**Problem.** When commands were skipped, the error wraps a hardcoded
`context.Canceled` instead of `ctx.Err()`. For API consumers using a deadline
context, the reported cause is wrong (`DeadlineExceeded` is reported as canceled).
The `skipped == 0` branch already wraps `ctx.Err()` correctly.

**Acceptance checklist**
- [ ] All branches wrap `ctx.Err()`; message format is unchanged.
- [ ] Unit test: deadline-exceeded context with skipped commands → `errors.Is(err, context.DeadlineExceeded)` is true.
- [ ] Signal-interruption tests still pass unchanged.

---

## BUG-08 · Low · `stop-all` claims "all commands stopped" when everything was already gone

**Area:** `cmd/launch-maestro-cli/main.go` (`stopAllCmd`).

**Problem.** With tracked entries that are all already dead (`StopResultGone`),
`leftUntouched == 0` and the success line "all commands stopped" is printed.
README promises the success line only when a process was actually stopped.

**Acceptance checklist**
- [ ] Actual stops are counted; the all-gone case prints an accurate summary (e.g. "nothing to stop, all tracked processes already exited").
- [ ] Partial and all-stopped cases keep their current output; exit codes unchanged.
- [ ] Tests cover all-gone / partial / all-stopped scenarios.
- [ ] README wording and behavior match.

---

## BUG-09 · Low (Windows) · Case-sensitive env-key dedup in `buildEnv`

**Area:** `internal/launcher/launcher.go` (`buildEnv`).

**Problem.** Inherited env is filtered with a case-sensitive map lookup. Windows
env keys are case-insensitive, so `Path` (inherited) and `PATH` (custom) both end up
in the child environment with unpredictable precedence.

**Acceptance checklist**
- [ ] On Windows, key comparison is case-insensitive (`strings.EqualFold` or normalized keys); the custom value always wins.
- [ ] Unix behavior is unchanged (keys stay case-sensitive).
- [ ] Unit test with `Path`/`PATH` collision (add an injection seam for the inherited environ if needed).
- [ ] Verified by the Windows CI job once FEA-01 lands.

---

## BUG-10 · Low · `AddCommand` rollback leaves `Warnings` mutated

**Area:** `internal/config/config.go` (`AddCommand`, `validate`).

**Problem.** On validation failure the appended command is truncated, but
`validate()` has already reset/repopulated `c.Warnings`, so a failed `Add` mutates
the config's observable state.

**Acceptance checklist**
- [ ] A failed `AddCommand` leaves the config fully unchanged, including `Warnings` (snapshot/restore or validate-on-copy).
- [ ] Test: failed add → `Commands` and `Warnings` equal their pre-call values.
- [ ] Successful add still refreshes warnings as before.

---

## BUG-11 · Low · `-restart` is silently ignored when a subcommand is given

**Area:** `cmd/launch-maestro-cli/main.go` (`runCommand`).

**Problem.** `launch-maestro-cli -restart list` accepts the flag and ignores it.
An explicit user flag should not be silently discarded.

**Acceptance checklist**
- [ ] Behavior decided: reject with a usage error (recommended) or print a warning.
- [ ] Test covers `-restart` + subcommand.
- [ ] README documents the behavior.

---

## BUG-12 · Low (tooling) · `make fmt-check` does not check formatting

**Area:** `Makefile` (`fmt-check` target), `.github/workflows/ci.yml` if it calls the target.

**Problem.** The target runs `golangci-lint run --fast=false`. In golangci-lint v2
formatters are separate from linters, so this runs the full lint suite and never
detects unformatted code.

**Acceptance checklist**
- [ ] `fmt-check` uses `golangci-lint fmt --diff` (v2) and fails on an unformatted file.
- [ ] Verified locally: introduce a formatting violation → target fails; clean tree → passes.
- [ ] CI uses the fixed target; runtime of the lint step is not duplicated.

---

## BUG-13 · Low (docs) · AGENTS.md describes implementations that no longer exist

**Area:** `AGENTS.md`.

**Problem.** It claims durations use `time.ParseDuration` and env expansion uses
`os.ExpandEnv`. Both were replaced by custom implementations (seconds parser with
range validation; custom expander with `${VAR:-default}` / `${VAR:?msg}` / `$$`).
This systematically misleads AI agents and contributors.

**Acceptance checklist**
- [ ] Duration and env sections describe the actual custom implementations and their limits.
- [ ] All other technical claims in AGENTS.md audited against the code (shell handling, PID identity, file locking).
- [ ] Cross-check with README for consistency; re-verify after FEA-05 / FEA-06 land.

---

## BUG-14 · Low (cosmetic) · `list` table pads by byte length, breaking alignment for non-ASCII names

**Area:** `cmd/launch-maestro-cli/main.go` (table width computation and padding in `listCmd`).

**Problem.** `len(cell)` counts bytes; Cyrillic/CJK names misalign the columns.

**Acceptance checklist**
- [ ] Width computed in runes (`utf8.RuneCountInString`) at minimum; full-width handling (go-runewidth) optional and justified.
- [ ] Test with non-ASCII names asserts aligned output.
- [ ] ASCII output is byte-for-byte unchanged.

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