# Feature Specification: Unify Process-Tree Termination (REF-01)

**Feature Branch**: `refactor/termination-core`

**Created**: 2026-12-31

**Status**: Draft

**Input**: User description: "Unify process-tree termination into a single component shared by the launch path, health-check probes and the stop path, with platform files exposing only policy-free primitives. Behavior-preserving. Scope: REF-01 in @.agents/to-do/REFACTORING.md."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - One termination protocol everywhere (Priority: P1)

As a maintainer of Launch Maestro, when a command finishes (or its health check fails, or the user runs `stop`/`stop-all`), the process tree is torn down by a single, shared termination component rather than two parallel implementations. The protocol is the same in every path: verify identity → graceful termination signal → wait out the grace period → verify and force-kill the whole group → wait for teardown.

**Why this priority**: The duplicated launch-path/stop-path implementations are the structural root cause of previously fixed stop-path bugs; unification eliminates the drift class entirely and is the core deliverable of this task.

**Independent Test**: Can be fully tested by triggering termination through all three paths (launch timeout/health failure, `stop <name>`, `stop-all`) and asserting the same observable sequence and end state (no surviving descendants, correct logging, identical messages) for each path.

**Acceptance Scenarios**:

1. **Given** a command in a process group with descendants, **When** the command exceeds its configured timeout during launch, **Then** the tree is terminated following the unified protocol and no descendants survive.
2. **Given** a tracked command with a failing health check, **When** the probe fails, **Then** the same unified component terminates the tree.
3. **Given** a tracked command recorded in the PID store, **When** the user runs `stop`, **Then** the same unified component terminates the tree with identical grace and escalation semantics as the launch path.
4. **Given** all pre-existing regression tests for the termination-related bugs (BUG-01…BUG-05, BUG-24) and the termination matrix tests, **When** they run against the unified code, **Then** they all pass unchanged.

---

### User Story 2 - Policy-free platform primitives (Priority: P2)

As a maintainer, the platform-specific files expose only small, policy-free primitives (send a graceful signal to the group, force-kill the group, ask whether the group is alive, ask whether a specific process is gone). All policy — grace periods, escalation, group-liveness decisions, identity re-verification before signalling — lives in the shared, platform-independent layer.

**Why this priority**: This separation is what makes the unification durable; it prevents platform backends from being called inconsistently again and keeps each platform file trivially reviewable.

**Independent Test**: Can be tested by inspection and by the existing platform test suites (Linux/darwin/other-unix/Windows) passing with no behavioural changes, plus race-free concurrent runs.

**Acceptance Scenarios**:

1. **Given** any platform backend file, **When** reviewed, **Then** it contains no grace timing, escalation decisions or identity-verification policy.
2. **Given** a process group that ignores the graceful signal, **When** the grace period elapses, **Then** the shared layer (not the platform file) decides to force-kill the verified group.
3. **Given** a PID whose identity changed (e.g. recycled), **When** termination is requested, **Then** the shared layer re-verifies identity before any signal is sent, on every path.

---

### User Story 3 - Documented protocol and clean residuals (Priority: P3)

As a contributor or AI agent working on the codebase, the termination protocol (grace/escalation semantics, residual windows) is documented in exactly one doc comment, and the known leftovers from the previous duplicated implementations — the delivery-vs-exit conflation (~50 ms window) and the redundant double force-kill — are removed while keeping the pinned-handle fast path.

**Why this priority**: Documentation in one place plus removal of the residual quirks ensures future fixes land once, not twice, and that the README residual-window table stays accurate.

**Independent Test**: Can be tested by verifying no redundant force-kill occurs (observable via signal-observing test processes) and that the README residual-window table matches the documented protocol.

**Acceptance Scenarios**:

1. **Given** a terminated process group, **When** teardown is observed by a signal-logging child, **Then** exactly one force-kill per escalation decision is delivered (no redundant double kill).
2. **Given** a graceful signal that is delivered but not yet acted on by the target, **When** liveness is checked, **Then** the check reflects actual process/group liveness rather than assuming delivery equals exit.
3. **Given** a process the launcher holds a pinned handle for, **When** the fast path applies, **Then** it still works as before.

---

### Edge Cases

- What happens when the group leader exits during the grace period but descendants remain? (Shared layer must keep waiting and escalate to a verified group kill.)
- What happens when identity verification fails (PID recycled / start time mismatch)? (No signal is sent; the path reports verification failure, identical to current behavior.)
- What happens when the context is cancelled mid-grace? (Termination aborts/cleans up as today; no leaked goroutines, `-race` green.)
- What happens on unsupported platforms without group operations? (Primitives degrade to process-level behaviour as today; cross-builds compile.)
- What happens when the store has no live entry for a name at stop time? (Same "not running" result and messages as before.)

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: The system MUST provide exactly one process-tree termination component used by the launch path (`waitForCommand` termination), health-check probe cleanup and the stop path (`PIDStore.Stop`).
- **FR-002**: The termination component MUST implement the protocol: verify identity → graceful signal to the group → grace period → verified group force-kill → await teardown, and this protocol MUST be documented in one doc comment.
- **FR-003**: Platform-specific files MUST expose only policy-free primitives (signal group, force-kill group, group liveness, process-gone); all grace, escalation, liveness and identity re-verification decisions MUST live in the shared platform-independent layer.
- **FR-004**: The refactor MUST be behavior-preserving: all existing termination-related regression tests (BUG-01…BUG-05, BUG-24) and the termination matrix tests MUST pass unchanged against the unified code.
- **FR-005**: The refactor MUST remove the residual delivery-vs-exit conflation (the ~50 ms assumption that signal delivery equals process exit) and the redundant double force-kill, while preserving the pinned-handle fast path.
- **FR-006**: All termination code MUST remain free of duplicated protocol logic: no second implementation of grace/escalation may remain in the launch or stop paths.
- **FR-007**: The suite MUST pass with the race detector enabled on Linux, and Unix/Windows cross-builds MUST compile.
- **FR-008**: User-visible CLI behavior (flags, messages, exit codes, residual-window table in README) MUST remain identical; any README statement affected by removing the residual quirks MUST be corrected to match actual behavior.

### Key Entities

- **Termination component**: The single shared entry point (e.g. a `terminateTree`-style function) owning grace handling, escalation and identity re-verification; parameterized by the entry to terminate, grace duration and caller-specific options.
- **Platform primitives**: Minimal OS-facing operations (signal group, force-kill group, group-alive check, process-gone check) implemented per platform behind the shared layer.
- **Tracked process entry**: The existing per-command record (PID, identity/start-time data, pinned handle) passed into the termination component by all three paths.
- **Termination policy**: Grace period, escalation threshold and teardown wait, defined once in the shared layer and applied identically to all paths.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Exactly one implementation of the termination protocol exists in the launcher package; the launch, health-check and stop paths all call it (verifiable by code inspection and absence of the former duplicated helpers).
- **SC-002**: 100% of existing termination-related regression tests and termination matrix tests pass unchanged (zero test rewrites to accommodate behaviour differences).
- **SC-003**: The full test suite passes with the race detector enabled on Linux, and all platform cross-builds (at minimum linux, darwin, windows) compile successfully.
- **SC-004**: No redundant force-kill is delivered in any termination path (verifiable via signal-observing test processes counting received signals), and the README residual-window documentation matches the implemented protocol.
- **SC-005**: Every platform backend file contains no timing, escalation or identity-verification policy (verifiable by review); each touched file has a single responsibility and doc comment.

## Assumptions

- BUGS.md is fully merged before this work begins (per the global sequence); this task carries no behavior fixes, only unification.
- No backward compatibility is required: internal `api`/launcher signatures may change freely since the project has no external consumers; all call sites and tests are updated in the same change.
- Windows test *execution* relies on FEA-01 CI; within this task, Windows correctness is verified by compilation and existing platform test code paths only.
- The health-check probe cleanup currently duplicating termination behavior joins the unified component; changes to health-check semantics themselves are out of scope.
- The 50 ms delivery-vs-exit conflation and the redundant double force-kill are known residuals from the bug fixes; removing them is in scope because it is required by REF-01, with any observable difference limited to the removal of redundant signals.
- Follow-up splits of `launcher.go` (REF-02) and `pidstore.go` (REF-03) are separate tasks; this task only moves termination logic into the shared component and adjusts call sites.
