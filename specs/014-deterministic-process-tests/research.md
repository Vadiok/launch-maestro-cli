# Research: Deterministic Process-Test Infrastructure (REF-13)

## Current state (codebase recon, 2027-01-02)

- Duplicated helpers live in `internal/launcher/testhelpers_test.go`
  (`waitForProcessGone`, `waitForGroupGone`, `waitForReadyFile`, `waitForStoreEntry`,
  `killTestProcess`, `newShortGracePIDStore`, …). All poll with `time.Sleep(10ms)`
  loops — condition-based but package-private, so CLI/cmd tests cannot reuse them.
- Global pattern kills: `internal/launcher/processgroup_linux_test.go` uses
  `pkill -f 'sleep …'` / `pkill -9 -f '<pattern>'` in ≥10 places (lines 63, 119, 176,
  196, 201, 243, 248, 325, 327) — non-hermetic on shared CI runners.
- Fixed sleeps as synchronization: `cmd/launch-maestro-cli/main_test.go:361` (200ms)
  and `:1741–1744` (50ms "let the shell install its SIGTERM trap") — the latter is
  exactly the vacuous-pass race (signal can arrive before the trap).
- Seams today: `PIDStore` has `groupAlive` and `lockFile` injectable fields
  (`internal/launcher/pidstore.go:177–235`, defaulting to `processGroupAlive` /
  `acquireFileLock`) and an exported `WithGroupAlive` option; `TerminateOptions`
  carries `groupAlive` (terminate.go:109–145). No exported option exists for the
  lock acquisition path (`lockFile` is settable only from inside the package).
- `.agents/testing-standards.md` exists but documents no ready-file, PID-scoping, or
  platform-skip conventions.
- Regression tests reference BUG-01…BUG-09 across launcher/cmd test files.

## Decisions

### D1. Shared helpers location: new `internal/testutil` package

- **Decision**: create `internal/testutil` (non `_test.go` files) imported by
  `internal/launcher`, `internal/cli`, and `cmd/launch-maestro-cli` tests.
- **Rationale**: Go test helpers defined in `_test.go` files are unimportable from
  other packages; the spec (Clarifications 2027-01-02) chose an importable internal
  package. Matches the REF-13 note (`internal/testutil`) and constitution principle I.
- **Alternatives**: launcher-internal helpers + `exports_test.go` (only usable by
  external test packages of `launcher`, awkward for `cli`); per-package duplication
  (rejected — FR-004).
- **Note**: because `internal/testutil` ships as a regular package, it needs its own
  tests (constitution: a new package MUST include a test file) and must not import
  any package under test (avoid import cycles); it depends only on the stdlib.

### D2. Ready-file synchronization contract

- **Decision**: `testutil.StartTrappedProcess(t, script, opts)` writes a shell script
  that installs the trap and only then `touch`es a per-test ready file (path under
  `t.TempDir()`, unique per test). The helper returns only after the file exists,
  waiting up to a 10-second default (option-overridable, `context`-cancellable); on
  timeout it fails the test with the process's PID, command, and ready-file path.
- **Rationale**: closing the "SIGTERM before trap installed" vacuous-pass race
  (FR-001); 10s default bound comes from Clarifications 2027-01-02.
- **Alternatives**: pipe/stdio handshake (more moving parts on Windows); polling
  `Signal` probes (non-deterministic).

### D3. PID-scoped cleanup replaces pattern kills

- **Decision**: every helper returns a `TrappedProcess` handle with the child's PID
  (and PGID where applicable); `t.Cleanup` issues `syscall.Kill(pid, SIGKILL)` /
  process-group-kill scoped to that PID; `waitForProcessGone`/`waitForGroupGone`
  poll `pidfd`/`kill(pid, 0)`-style liveness for that PID only. All `pkill -f` uses
  are deleted.
- **Rationale**: FR-002, FR-010; hermetic on shared runners (SC-002).
- **Alternatives**: unique marker patterns per test (still pattern-based; rejected
  by FR-002).

### D4. Lock seam: exported option on PIDStore

- **Decision**: add `WithLockAcquisition(func(ctx context.Context, path string) (LockHandle, error))`-style option wiring the existing `lockFile` field of `PIDStore`, mirroring `WithGroupAlive`. No production behavior change (default stays `acquireFileLock`).
- **Rationale**: FR-005 requires lock-acquisition injection "configurable through
  options"; today `lockFile` is only settable inside the package, so a CLI-level
  degraded-lock test cannot inject a failure.
- **Alternatives**: interface-based `LockAcquirer` (heavier; option function-field
  matches existing project convention).

### D5. Group-liveness seam: reuse the existing option

- **Decision**: keep `WithGroupAlive` on `PIDStore` and the `TerminateOptions`
  `groupAlive` field; add tests injecting "still alive" to drive the
  escalation-to-force-kill branch (terminate.go:351–363) and verify-before-signal
  path without a stubborn real process.
- **Rationale**: the seam already exists and follows conventions; REF-13 calls the
  seams "partial" only because they lacked tests/options on the lock side.

### D6. Termination matrix as a data-row table test

- **Decision**: new `internal/launcher/termination_matrix_test.go` with rows:
  trap/no-trap × exit-within-grace × group-teardown × escalation, plus the
  lock-failure rows (acquire fails → warn-and-continue; acquire cancelled → prompt
  abort) via the D4 seam.
- **Rationale**: FR-006; table rows make the documented combinations auditable.

### D7. `cmd/launch-maestro-cli/main_test.go` (the behavioral oracle)

- **Decision**: keep all assertions and scenarios; only replace the fixed sleeps
  (lines 361, 1741–1744) with `internal/testutil` ready-file synchronization. The
  "unmodified behavioral oracle" wording in AGENTS.md is about not rewriting the
  oracle's wiring coverage; REF-13 explicitly lists this file in its area, and
  the 50ms "wait for trap" sleep is the exact vacuous-pass defect this feature
  removes (FR-009 requires unchanged *outcomes*, not unchanged code).
- **Alternatives**: leave the oracle untouched (leaves a known flake and a
  pattern-kill/sleep in the repo, violating SC-002's repo-wide search).

### D8. Platform-skip convention

- **Decision**: Unix-signal tests stay in build-tagged files
  (`*_linux_test.go`, `//go:build unix` where semantics demand); Windows-only
  divergence uses `t.Skipf` with a uniform message prefix, documented in
  `.agents/testing-standards.md` (FR-007). Cross-compile must remain green.

### D9. 10× determinism verification

- **Decision**: developer/agent runs the 10-repetition loop locally
  (`go test -race -count=10 -run 'Signal|Term|Interrupt|Group' ./internal/launcher/...`),
  pastes the result into the PR; CI keeps a single race-enabled run
  (Clarifications 2027-01-02, SC-001).

## Open items → none blocking

All Technical Context "NEEDS CLARIFICATION" candidates were resolved by the spec
Clarifications section and the decisions above.
