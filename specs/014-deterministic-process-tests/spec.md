# Feature Specification: Deterministic and Hermetic Process-Test Infrastructure

**Feature Branch**: `refactor/test-infra (REF-13)`

**Created**: 2027-01-02

**Status**: Draft

**Input**: User description: "Make process tests deterministic and hermetic: shared helpers with ready-file synchronization for signal traps, PID-scoped assertions instead of global pattern kills, and seams for group liveness and lock acquisition. Scope: REF-13 in `.agents/to-do/REFACTORING.md`."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Trusted green test suite (Priority: P1)

A contributor runs the launcher and CLI process tests (locally or in CI) and gets the
same result every time: tests that exercise signal delivery, group termination and
stop orchestration never pass vacuously (signal arriving before the trap is
installed) and never fail because a sibling test's cleanup killed the wrong process.

**Why this priority**: Vacuous and flaky signal tests are the primary source of false
confidence in a process-management tool; every later change depends on being able to
trust these results.

**Independent Test**: Repeat the signal-trap and termination regression suites 10
times consecutively; every repetition passes with identical outcomes.

**Acceptance Scenarios**:

1. **Given** a test that sends SIGTERM to a launched process, **When** the process
   traps the signal, **Then** the test waits for an explicit readiness marker emitted
   after the trap is installed before signaling, so the test can only pass if the
   trap actually handled the signal.
2. **Given** multiple tests running in the same environment (shared CI runner,
   parallel packages), **When** a test starts or cleans up its helper processes,
   **Then** it only ever inspects or signals processes it launched itself, identified
   by PID — never by a global name/pattern match that could hit unrelated processes.

---

### User Story 2 - One shared helper, no drift (Priority: P2)

An AI agent or contributor writing a new launcher test reuses a single set of
documented helpers for spawning trapped processes, asserting on a specific PID's
liveness/exit, and waiting for synchronization — instead of copying and mutating a
helper from a neighboring test file.

**Why this priority**: Helper duplication has already drifted across test files;
consolidation is what keeps Story 1's guarantees true for every future test.

**Independent Test**: A new test written using only the shared helpers compiles,
passes deterministically, and required zero new helper code.

**Acceptance Scenarios**:

1. **Given** the launcher test suite, **When** a helper body is duplicated across two
   test files, **Then** the duplication is removed: one shared location provides the
   helper.
2. **Given** any test that previously used a fixed sleep to "wait for startup",
   **When** the suite is migrated, **Then** it synchronizes on an observable condition
   (ready-file, exit, liveness change) instead.

---

### User Story 3 - Injectable liveness and lock behavior (Priority: P3)

A contributor writing a failure-path test (group stays alive after SIGTERM, lock
acquisition fails or is interrupted) can express the scenario through documented
injection points rather than reproducing it with real OS timing tricks.

**Why this priority**: The termination and lock failure paths are exactly the ones
that cannot be left untestable, but they depend on OS behavior the test cannot
reliably trigger for real.

**Independent Test**: A test that simulates "group still alive after grace period"
and "lock acquisition fails" passes on Linux using the seams alone.

**Acceptance Scenarios**:

1. **Given** the launch/stop path, **When** a test injects "process group is still
   alive" via the group-liveness seam, **Then** the escalation-to-force-kill branch
   runs and is asserted without needing a stubborn real process.
2. **Given** the lock acquisition path, **When** a test injects an acquisition
   failure or cancellation through the seam, **Then** the degraded/interrupted
   behavior (warn-and-continue / prompt abort) is asserted deterministically.
3. **Given** the termination protocol, **When** the termination-matrix table test
   runs, **Then** it covers the documented combinations (trap/no-trap, exit within /
   beyond grace, group teardown) as data rows rather than ad-hoc per-file tests.

---

### Edge Cases

- What happens when the ready-file is never created (helper process crashed before
  trapping)? The helper must fail the test with a clear message rather than hang
  forever or silently skip the assertion.
- What happens when the CI runner already has unrelated processes with similar
  command lines? PID-scoped assertions must be unaffected — no pattern-based
  process lookup remains.
- What happens on platforms where group signaling differs (Windows)? Tests whose
  premise is Unix signal semantics must follow the documented platform-skip
  convention rather than being deleted or silently passing.
- What happens when tests run with `-race` and in parallel packages? Shared helpers
  must be safe for concurrent use and must not serialize unrelated tests behind
  global fixtures.
- What happens if a helper process outlives its test (leak)? Cleanup must terminate
  exactly the processes the test created, by PID, even on assertion failure paths.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The launcher test suite MUST provide a shared helper that starts a
  process with a signal trap and returns only after the process has confirmed the
  trap is installed (via a readiness file/marker created after trap setup). The
  helper waits for the marker for a default of 10 seconds (overridable via a helper
  option, cancellable via the test's context) and fails the test with a clear
  message on timeout.
- **FR-002**: All assertions about process state (running, terminated, exited with
  code N) MUST be scoped to the PIDs the test itself created; tests MUST NOT signal
  or probe processes by global name/pattern matching.
- **FR-003**: The suite MUST NOT use fixed sleeps as a synchronization mechanism for
  process readiness, signal delivery, or teardown; synchronization MUST use
  observable conditions (ready-file, exit, liveness change, store state).
- **FR-004**: Duplicated helper bodies across test files MUST be consolidated into a
  single shared location, so that each synchronization/assertion pattern has exactly
  one implementation.
- **FR-005**: The launcher MUST expose injection seams for (a) querying whether a
  process group is still alive and (b) file-lock acquisition, configurable through
  options, so failure and escalation paths are testable without real OS preconditions.
- **FR-006**: The suite MUST include a termination-matrix table test covering the
  documented termination scenarios (graceful exit within grace period, escalation
  when the group survives SIGTERM, verified identity before signaling) as data rows.
- **FR-007**: Tests whose premises hold only on specific platforms MUST follow the
  documented platform-skip convention, and the convention MUST be documented in
  `.agents/testing-standards.md`.
- **FR-008**: The helper and seam patterns MUST be documented in
  `.agents/testing-standards.md`, including when to use ready-file synchronization,
  how to assert on PIDs, and which seams exist.
- **FR-009**: The existing regression tests for process-termination and locking
  behavior MUST remain green and unchanged in their verified outcomes; this work
  MUST NOT change runtime (non-test) behavior.
- **FR-010**: Helper cleanup MUST guarantee that processes a test created are
  terminated by PID even when the test fails mid-assertion.

### Key Entities

- **TrappedProcess helper**: a test-owned process handle carrying its PID, the
  ready-file path used for trap synchronization, and a cleanup hook; created by the
  shared helper, destroyed with the test.
- **Readiness marker**: an observable file/event created by the helper process
  strictly after its signal trap is installed; the only gate between "start" and
  "signal".
- **PID-scoped assertion**: a check (liveness, exit status, termination) bound to a
  specific PID the test created, never to a name or command-line pattern.
- **Injection seam**: an option-configurable behavior boundary (group liveness
  query, lock acquisition) allowing tests to substitute deterministic behavior.
- **Termination matrix**: a table test whose rows enumerate termination scenarios
  and their expected observable outcomes.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: The signal-trap and termination regression suites pass 10 consecutive
  repetitions with zero flaky outcomes on Linux, verified by the developer/agent
  and documented in the PR; CI retains a single race-enabled run.
- **SC-002**: No test in the repository signals or probes processes by global
  name/pattern matching, and no test uses a fixed sleep for synchronization
  (verifiable by inspection and a repo-wide search).
- **SC-003**: Each shared synchronization/assertion pattern has exactly one
  implementation; a repo-wide duplicate-code check on test helpers reports no
  duplicated bodies.
- **SC-004**: The full test suite passes under the race detector on Linux, and
  cross-platform builds still compile.
- **SC-005**: Escalation and lock-failure paths are exercised by tests using the
  injection seams alone, without relying on real OS timing.

## Clarifications

### Session 2027-01-02

- Q: Where should the shared test helpers live so both the launcher and CLI process tests can use them? → A: A new internal test-utility package (e.g., `internal/testutil`), imported by both launcher and CLI tests.
- Q: Which test suites are in scope for migration to the shared helpers and PID-scoped assertions? → A: Both `internal/launcher` and `internal/cli` process tests migrate fully.
- Q: What is the default timeout a helper waits for the readiness marker before failing the test? → A: 10 seconds, overridable via helper option, cancellable via the test's context.
- Q: Where is the 10-consecutive-repetition determinism check (SC-001) required to run? → A: Developer/agent verification, documented in the PR; CI keeps a single race-enabled run.

## Assumptions

- Scope is REF-13 only: the `internal/launcher` and `internal/cli` process test files
  (both migrate fully to the shared helpers and PID-scoped assertions), shared test
  helpers, the minimal production seams those tests need, and
  `.agents/testing-standards.md`. No CLI behavior change, no other REFACTORING.md
  task is included.
- Shared helpers live in a new internal test-utility package (`internal/testutil`),
  importable by both launcher and CLI tests; no external test framework (testify,
  gomock) is introduced — the standard library and existing project conventions only.
- "10× repeat green" is the practical determinism bar; a stricter statistical flake
  budget is out of scope.
- Windows-specific process tests are exercised via the platform-skip convention
  documented here; running the Windows suite itself is out of scope for this task.
- The seams are added as options on existing components (consistent with the project's
  dependency-injection principle) and are internal/test-facing, not part of the
  public `api` surface.
