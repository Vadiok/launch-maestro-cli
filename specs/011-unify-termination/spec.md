# Feature Specification: Unify Process-Tree Termination (REF-01)

**Feature Branch**: `refactor/termination-core`

**Created**: 2027-01-01

**Status**: Draft

**Input**: User description: "Unify process-tree termination into a single component shared by the launch path, health-check probes and the stop path, with platform files exposing only policy-free primitives. Behavior-preserving. Scope: REF-01 in @.agents/to-do/REFACTORING.md ."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Maintainer fixes a termination bug once (Priority: P1)

As a maintainer of Launch Maestro, when I find or fix a bug in the
process-termination protocol (identity verification, grace period, escalation),
I want to change exactly one implementation so that the launch path, health-check
probe cleanup and the `stop` command all behave identically afterwards.

**Why this priority**: The duplicated launch-time and stop-time termination
implementations were the structural root cause of the stop-path bugs; every fix
had to be applied twice and drifted. Unification is the core deliverable of
REF-01.

**Independent Test**: A behavioral-equivalence suite (the existing BUG-01…BUG-05
and BUG-24 regression tests plus a termination matrix) passes unchanged against
the unified implementation, with zero duplicated termination protocol code left
in launcher or pidstore.

**Acceptance Scenarios**:

1. **Given** a command launched with dependencies and a grace timeout, **When**
   the launcher cancels it (timeout, health-check failure or context
   cancellation), **Then** the same protocol runs as `stop`: verify identity →
   SIGTERM → grace → verified group SIGKILL → await teardown.
2. **Given** a tracked PID in the store, **When** the user runs `stop`, **Then**
   termination goes through the single shared component, not a private pidstore
   copy.
3. **Given** a health-check probe fails, **When** the launched command tree is
   torn down, **Then** teardown uses the same shared component with the same
   grace and escalation semantics as the stop path.

---

### User Story 2 - Platform backend stays policy-free (Priority: P2)

As a platform-portability maintainer (Unix/Windows), when I add or modify
platform-specific process code, I want the platform files to expose only
policy-free primitives (signal the group, force-kill the group, query group
liveness, query whether a process is gone) so that grace timing, escalation
thresholds and identity re-verification live in one platform-independent layer.

**Why this priority**: Inconsistent platform-backend calls were one driver of
divergence; confining policy to one layer is what makes the unification durable.

**Independent Test**: Each platform file contains only primitive operations; all
grace/sleep/re-verification/retry logic is observable in the single shared
component and documented in one doc comment.

**Acceptance Scenarios**:

1. **Given** any platform backend, **When** termination is requested, **Then** the
   backend only sends signals or answers liveness queries; it never decides
   timing or escalation.
2. **Given** a new platform port, **When** it implements the four primitives,
   **Then** it inherits the full termination protocol without protocol-level
   tests of its own.

---

### User Story 3 - Cleaner termination semantics (Priority: P3)

As a maintainer reviewing the termination code, I want the leftover
delivery-vs-exit conflation (the 50 ms wait) and the redundant double SIGKILL
removed, while the pinned-handle fast path is kept, so that the protocol is as
simple as its documented description.

**Why this priority**: Behavior-preserving cleanup that becomes possible once the
two implementations are one; lower priority because it depends on Story 1
landing first.

**Independent Test**: Existing grace-window and residual-window tests (including
the README residual-window table's guarantees) pass with the conflation and the
redundant kill removed; the pinned-handle fast path is still exercised.

**Acceptance Scenarios**:

1. **Given** a process group that ignores SIGTERM, **When** the grace period
   expires, **Then** exactly one verified group SIGKILL is issued, followed by
   teardown verification.
2. **Given** a process that exits between identity verification and signaling,
   **When** termination proceeds, **Then** no stale-PID signal is delivered
   (identity re-verification holds).

### Edge Cases

- Process dies between identity verification and SIGTERM: no signal is sent to a
  recycled PID (identity re-verification must hold on both paths).
- Group already gone when SIGKILL escalation is due: escalation is a no-op with
  no error surfaced.
- Grace period of zero / unset: escalation follows immediately after SIGTERM
  (matching current documented behavior; README residual-window table must stay
  accurate).
- Detached child that re-groups itself: group-level queries reflect the actual
  OS process group, not assumptions.
- Stop of a PID whose entry was written by an older run and no longer matches
  the current process identity: skipped with the existing "not running / identity
  mismatch" behavior.
- Windows: group semantics are emulated by the platform backend; the shared
  layer must not assume Unix process groups (Windows tests run via FEA-01).

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The launcher MUST provide exactly one process-tree termination
  component used by the launch/wait path, the health-check probe cleanup, and
  the PID-store stop path.
- **FR-002**: The shared component MUST implement the full protocol: verify
  process identity → SIGTERM to the group → grace period → verified group
  SIGKILL → await group teardown.
- **FR-003**: Platform-specific files MUST expose only policy-free primitives:
  signal the process group, force-kill the process group, report whether the
  group is alive, and report whether a specific process is gone.
- **FR-004**: Grace timing, escalation decisions, group-liveness polling and
  identity re-verification MUST live only in the platform-independent shared
  layer.
- **FR-005**: The duplicate launch-time and stop-time termination
  implementations MUST be removed; the PID store's stop path and the launcher
  MUST call the same entry point.
- **FR-006**: The residual delivery-vs-exit conflation (50 ms wait) and the
  redundant second SIGKILL MUST be removed; the pinned-handle fast path MUST be
  preserved.
- **FR-007**: The termination protocol (grace and escalation semantics) MUST be
  documented in exactly one doc comment on the shared component, and the README
  residual-window table MUST remain accurate.
- **FR-008**: All observable CLI behavior (exit codes, output messages, timing
  guarantees, signal behavior) MUST remain identical to the pre-refactor
  implementation; this is a behavior-preserving change.
- **FR-009**: All existing termination-related regression tests (BUG-01…BUG-05,
  BUG-24) MUST pass unchanged against the unified implementation, and the
  termination matrix tests MUST pass on Unix.

### Key Entities

- **Termination request**: entry process (name, PID, identity), grace duration,
  and caller context (launch timeout, health-check failure, or explicit stop).
- **Platform primitives**: the four policy-free operations the platform backends
  provide (signal group, force-kill group, group alive, process gone).
- **Termination protocol**: the single ordered procedure the shared layer owns
  (verify → SIGTERM → grace → verified SIGKILL → await teardown).

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Exactly one implementation of the termination protocol exists; a
  search of the launcher package finds grace/escalation logic in one file only.
- **SC-002**: All existing termination regression tests (BUG-01…BUG-05, BUG-24)
  pass with no test modified to accommodate the refactor.
- **SC-003**: The full test suite passes under the race detector
  (`go test -race ./...`), and Windows/macOS cross-builds compile.
- **SC-004**: CLI behavior is byte-identical: exit codes, messages and
  residual-window guarantees match the pre-refactor tool as documented in README.
- **SC-005**: The protocol is documented in one place; a maintainer reading the
  shared component's doc comment can predict grace and escalation behavior
  without reading platform files.

## Assumptions

- REF-01 runs after BUGS.md is fully merged (per the REFACTORING.md ordering);
  the bug fixes' behavior is the baseline that must be preserved.
- No backward compatibility is required for internal Go API signatures; call
  sites, tests and docs are updated in the same change, with no deprecated
  wrappers.
- Platform `processHandle` files keep their shape; only their exported surface
  narrows to the four primitives where the shared layer needs them.
- Windows-specific test execution depends on FEA-01 (out of scope here); this
  task guarantees Windows compilation via cross-builds.
- The unified component lives in the launcher package
  (`internal/launcher/terminate.go`), per the recommended implementation in
  REFACTORING.md; the wider launcher/pidstore file splits are separate tasks
  (REF-02, REF-03) and out of scope.
- Scope is limited to REF-01; follow-up refactors (REF-02…REF-18) and feature
  work (FEA-*) are not included.
