# Data Model: Process-signal and launcher-runtime safety

**Feature**: `007-process-signal-safety`
**Branch**: `007-process-signal-safety`
**Date**: 2026-12-25

This document defines the entities, attributes, relationships, validation rules, and state transitions for tracks A and B. No new data structures are introduced — the model documents existing entities and the constraints added by FR-001–FR-015.

---

## Entities

### Tracked entry

A command name associated with a process identifier and the identity of the process instance it belongs to. Read, replaced, and removed concurrently by several invocations of the tool.

| Field | Type | Constraint |
|---|---|---|
| name | string | Command name key; unique within the store |
| pid | int | Process ID of the tracked process; > 0 when valid |
| startTime | uint64 | Process instance start time; 0 when undetermined; used to detect PID reuse |

**Validation rules**:
- An entry with `startTime == 0` cannot have its identity confirmed; it is never signaled without an explicit override (FR-001, Edge Case: "no recorded instance identity").
- An entry whose PID has been reused by an unrelated process must not be signaled (FR-001, FR-003).
- Removal of an entry is conditional on the entry still matching the instance the stop acted on; an entry replaced under the same name survives (FR-004–FR-006).
- Both cleanup paths of a stop — identity inspection and post-stop removal — use conditional removal (FR-005).

**Relationships**:
- One tracked entry per command name in the PID store.
- Multiple tool invocations may concurrently read/replace/remove entries; serialized via advisory file lock (`lockPath`) and `sync.Mutex`.

### Pinned instance

A platform-level handle that binds a signal to one process instance rather than to a number.

| Field | Type | Constraint |
|---|---|---|
| ok | bool | Whether the platform can pin the instance |
| handle | platform-specific | Opaque OS handle (Windows HANDLE, or equivalent) |

**Validation rules**:
- When `ok == true`, the signal must be delivered to the pinned instance before any signal addressed by identifier (FR-002).
- When `ok == false`, start-time comparison is the strongest available check; the residual window is documented per platform (FR-007).

### Process group / process tree

The set of processes a single command launches; the unit that termination must reach.

**Validation rules**:
- On Unix: the process group is signaled on termination, so children die with the parent (FR-008).
- On Windows: the process tree is walked and all descendants killed (FR-008).
- A command that stops promptly on the polite signal must not receive a force kill (FR-011).

### Stop outcome

The operator-visible verdict that must match what actually happened.

| Value | Meaning |
|---|---|
| stopped | The process was signaled and is gone |
| gone | The process was not running anymore; nothing was signaled |
| left untouched | The process was left alone (identity unverifiable without override, or PID reused) |

**Validation rules**:
- A group signal that cannot be justified by a fresh identity check must be skipped, and the command reported as not stopped rather than as stopped (FR-003).
- Two stops of the same command run concurrently: one wins, the other reports the process as gone or reused (Edge Case).

---

## Validation rules (from FR-001–FR-015)

| ID | Rule | Entity |
|---|---|---|
| FR-001 | Re-verify identity before any signal by bare identifier; skip when it does not match | Tracked entry |
| FR-002 | Forced termination delivered to pinned instance before identifier signal | Pinned instance |
| FR-003 | Unjustified group signal skipped; reported as not stopped | Stop outcome |
| FR-004 | Entry removal conditional on matching instance | Tracked entry |
| FR-005 | Both stop cleanup paths use conditional removal | Tracked entry |
| FR-006 | Replaced entry left untouched; command reported as gone or reused | Tracked entry, Stop outcome |
| FR-007 | Documented per-platform residual window for every signal path | Pinned instance |
| FR-008 | Whole process group/tree killed on timeout/interrupt refusal | Process group/tree |
| FR-009 | Interrupt and timeout paths use same escalation policy | Process group/tree |
| FR-010 | Health-check probes use same escalation or documented exception | Process group/tree |
| FR-011 | No force kill when process stops on polite signal | Process group/tree |
| FR-012 | No argument values or full command line at default log level | Tracked entry (launch context) |
| FR-013 | Documentation explains verbose log level | N/A (documentation) |
| FR-014 | Error reports actual cause in every branch | N/A (error type) |
| FR-015 | Custom env var overrides case-variant inherited var on Windows | N/A (environment) |

---

## State transitions

```
[tracked] --(stop requested, identity verified)--> [signaled] --(exits within grace)--> [stopped]
[tracked] --(stop requested, PID reused)--> [left untouched] (entry removed, replacement survives)
[tracked] --(stop requested, identity unverifiable)--> [left untouched] (entry stays)
[tracked] --(process already gone)--> [gone] (entry removed)
[signaled] --(grace expired)--> [force killed] --(exits)--> [stopped]
[signaled] --(force kill, still alive)--> [failure reported]
```

No new state machine is added to code; transitions are implicit in `PIDStore.Stop`, `checkIdentity`, `waitForStop`, and `terminateTracked`.

---

## Data volume / scale assumptions

- Single-operator CLI tool; one tracking file per operator.
- Tracking file holds entries for currently detached processes only; entries are removed when processes exit or are stopped.
- Expected entry count: tens, not thousands. No sharding or partitioning needed.
- File format unchanged; entries from older versions keep working (startTime may be 0).
