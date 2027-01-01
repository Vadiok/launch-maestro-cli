# Research: Unify Process-Tree Termination (REF-01)

## Current-State Findings (code recon)

### 1. The two duplicated protocol implementations

**Launch path** (`internal/launcher/launcher.go`):
- `terminateProcessGroup(name, entry, grace, done, logMsg)` (line ~742):
  one-time unverified-identity warning → `signalGroupAfterVerify` (SIGTERM)
  → if withheld, reap an already-exited leader only → grace timer vs. leader
  `done` channel → on grace expiry `escalateProcessGroup(awaitDone=true)` +
  `waitForProcessGroupGone` (2 s deadline, 10 ms poll); if the leader exited in
  grace, `waitForRemainingGroup` polls `processGroupAlive` on a 10 ms ticker
  until the grace timer fires, then escalates with `awaitDone=false`.
- Callers: `waitForCommand` (two call sites, lines ~640/645) with
  `l.terminationGrace`, and `runHealthCheck` (line ~970) with
  `healthCheckProbeGrace` (2 s constant).

**Stop path** (`internal/launcher/pidstore.go`):
- `terminateTracked(entry, allowUnverified, force)` wraps
  `signalGroupAfterVerify` with `s.recheckStartTime` / `s.groupAlive` (both
  injectable via `WithStartTimeRecheck` / `WithGroupAlive` options).
- `Stop` → identity confirm → `terminateTracked(force=false)` →
  `waitForStop` polls `waitForStopPhase` at 100 ms until complete, then on
  grace expiry `terminateTracked(force=true)` (verified SIGKILL) and a second
  `waitForStopPhase` round.

**Shared helper already exists**: `signalGroupAfterVerify` (pidstore.go
~968) does identity re-check + conditional signaling and is used by both
paths — this is the seed of the shared component, but grace, polling and
escalation policy are still written twice with different polling intervals
(10 ms vs 100 ms) and different teardown waits.

### 2. Platform surface today

- `sysproc_unix.go`: `killProcessGroup`, `terminateProcess`,
  `killProcessGroupWithWatchdog(pid, force)` (already policy-free: just maps
  force→SIGKILL), `signalProcessGroup` (returns `os.ErrProcessDone` when the
  group is gone, never falls back to single-PID signaling),
  `processGone(pid)`, `processGroupAlive(pid)`.
- `sysproc_windows.go`: same primitive set plus tree-walking implementations
  (`killProcessTreeWithOps`, `processTreeAliveWithOps`,
  `treeHasLiveDescendant`, `processGoneWithOps`) with injectable
  `windowsProcessOps` for tests.
- `procid_*.go`: identity layer (`openProcessHandle`,
  `processHandle.confirmed(startTime)`, `processStartTime`) — already
  policy-free and out of scope for narrowing; spec says keep shape.
- `sysproc_darwin/linux/otherunix.go`: `isZombie`, `groupHasLiveProcess`.

**Conclusion**: the four required primitives already exist in every backend;
the work is confining callers to them and deleting policy from callers, not
inventing new primitives.

### 3. FR-006 residuals (50 ms conflation, double SIGKILL)

- Grep for `50 * time.Millisecond` in production code returns nothing — the
  delivery-vs-exit conflation wait survives only in tests as synchronization
  sleeps, not in the protocol. The launch path already reaps via the `done`
  channel / `processGroupAlive` polling instead of a fixed 50 ms wait.
- A "redundant double SIGKILL" is not visible in the current Unix launch path:
  `escalateProcessGroup` issues exactly one verified SIGKILL and
  `waitForProcessGroupGone` only observes afterwards. The stop path issues
  SIGTERM then one SIGKILL. Verification during implementation must confirm
  the Windows `killProcessGroupWithWatchdog`/taskkill path and any watchdog
  retry do not double-kill; if a redundant kill exists there, it is removed
  while keeping observable behavior identical.
- Pinned-handle fast path: `openProcessHandle` + `confirmed` (Linux/Windows)
  with fallback platforms returning unverified handles — must be preserved
  (BUG-10 one-time warning behavior in `warnUnverifiedIdentity`).

### 4. Timing constants to preserve (documented behavior)

| Constant | Value | Where |
|---|---|---|
| group-liveness poll (launch path) | 10 ms | `waitForRemainingGroup` |
| teardown wait deadline | 2 s | `waitForProcessGroupGone` |
| stop-phase poll | 100 ms | `waitForStopPhase` |
| health-check probe grace | 2 s | `healthCheckProbeGrace` |
| health-check probe timeout (fallback) | 10 s | `healthCheckProbeTimeout` |

The unified component parameterizes grace and takes the polling interval as
an internal constant chosen per call site so observable timing is unchanged.

## Decisions

### Decision 1: component location and entry point
- **Decision**: `internal/launcher/terminate.go` with one entry point,
  e.g. `terminateTree(ctx context.Context, entry trackedProcess, grace time.Duration, opts terminateOptions)`.
- **Rationale**: same package as both call sites, so no import cycles and no
  exported-API pressure; REFACTORING.md REF-01 recommends exactly this.
- **Alternatives considered**: a new `internal/terminator` package (rejected:
  violates the constitution's four-package layout and forces exporting
  `trackedProcess`); keeping helpers in pidstore (rejected: launch path would
  depend on the store).

### Decision 2: dependency injection shape
- **Decision**: an unexported struct (or options struct) carrying the
  injectable primitives — `recheckStartTime`, `groupAlive`, `signalGroup`,
  `forceKillGroup`, `processGone`, logger, and one-time-warning state —
  mirroring the existing `WithStartTimeRecheck` / `WithGroupAlive` pattern so
  pidstore tests keep overriding them.
- **Rationale**: constitution principle V (explicit state, testable in
  isolation); reuses the injection points the tests already exercise.
- **Alternatives considered**: package-level function variables (rejected:
  global mutable state); interface with platform impls (rejected as
  over-engineering: build-tagged functions are the established pattern).

### Decision 3: platform primitive surface
- **Decision**: platform files expose exactly `signalGroup(pid, sig)`,
  `forceKillGroup(pid)`, `processGroupAlive(pid)`, `processGone(pid)` (names
  aligned with existing functions where possible); `killProcessGroup`,
  `terminateProcess` and other convenience wrappers are inlined into the
  shared layer or deleted.
- **Rationale**: FR-003/FR-004; makes a new port inherit the protocol by
  implementing four functions.
- **Alternatives considered**: keeping the wider wrapper set (rejected:
  leaves policy-adjacent surface for drift).

### Decision 4: leader-exit channel vs. polling
- **Decision**: the component accepts an optional `done <-chan error` for the
  launch path (which owns the `exec.Cmd` wait) and a pure-polling mode for the
  stop path (no `exec.Cmd` handle exists there).
- **Rationale**: the launch path must reap the leader goroutine; the stop path
  must not block on a channel it does not own. Both modes run the same
  verify → SIGTERM → grace → verified SIGKILL → teardown state machine.
- **Alternatives considered**: always polling (rejected: launch path would
  lose the leader reap and change `logTermination` behavior).

### Decision 5: behavior-preserving verification strategy
- **Decision**: the existing BUG-01…BUG-05 / BUG-24 regression tests are the
  acceptance suite and must not be modified; add a termination-matrix test
  file (`terminate_test.go`) covering: TERM-ignoring group, leader-exits-first
  group, identity mismatch on both paths, grace=0, group-already-gone at
  escalation, unverified-platform fallback.
- **Rationale**: FR-009/SC-002; the tests are already written against
  observable behavior, which is exactly what "behavior-preserving" pins.
- **Alternatives considered**: golden-output comparison against the old binary
  (rejected: heavier than the existing regression coverage, which already
  asserts messages and exit codes).

## Resolved Clarifications

None remained NEEDS CLARIFICATION after recon; all technical-context fields
were answerable from the repository. Open items that are implementation-time
verifications, not blockers, are recorded in Finding 3 (Windows double-kill
audit) and in quickstart.md's verification steps.
