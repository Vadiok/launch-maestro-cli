# Data Model: Fix PID Store Null-File Panic

**Feature**: `001-fix-pid-null-panic` | **Spec**: `specs/001-fix-pid-null-panic/spec.md`
**Date**: 2026-12-15

The feature changes no persisted schema of the configuration file. It changes
how one persisted artifact — the process tracking file — is interpreted. The
entities below are the ones the specification names; the internal types are
listed for the implementer.

## Process tracking file

The file `<config-path>.pids.json`, written next to the configuration file. It
records the detached processes that belong to the configuration, so they can be
stopped after the CLI has exited.

**Identity rule**: entries are keyed by command name. A command name appears
once; recording it again replaces the entry.

**Lifecycle**:

```text
missing ──► (empty) ──► populated ──► entries pruned as processes exit
   │           │             │
   └───────────┴─────────────┴──► unusable (null / null entry) ──► repaired on the next write
```

| State | Content | Effect on the run |
|---|---|---|
| Missing | file does not exist | Empty store, no error, no warning |
| Empty | zero bytes | Empty store, no error, no warning |
| Empty object | `{}` | Empty store, no error, no warning |
| Populated | JSON object of entries | Entries are loaded as they are |
| Unusable — whole file | `null` | Treated as an empty store, warning, repaired on the next write |
| Unusable — one entry | an entry whose value is `null` | The entry is dropped, the other entries are kept, warning, repaired on the next write |
| Broken | not valid JSON, or not a JSON object | Explicit error naming the file and the reason; the file is left untouched |

**Validation rules** (from the requirements):

- The file content must be a JSON object; anything else is an error (FR-006).
- A whole-file `null` is not an error and never blocks a launch (FR-001,
  FR-002).
- An entry whose value is `null` carries no process identity: it is dropped,
  and the remaining entries are kept (FR-009, FR-016).
- A missing or empty file is an empty store, without an error (FR-007).
- The older format — a command name mapped to a process id — keeps producing
  the same entries (FR-008).
- Reading the file never modifies it (FR-013).

**Scale**: one entry per command of the configuration. The file is read and
written as a whole, so the number of commands is the only factor; the feature
does not change that.

## Tracked process entry

The record of a single command.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `pid` | integer | yes | The process id of the tracked process |
| `startTime` | unsigned integer | no | The start time of the process instance; absent when it could not be determined |

The start time distinguishes the tracked process from an unrelated process that
reuses the same process id. A process id that is owned by an unrelated process
is never signaled.

**State transitions** (unchanged by this feature):

```text
recorded ──► running ──► stopped (entry removed)
                 │
                 └─► pid reused by another process (entry removed, process untouched)
```

## Unusable tracking file warning

The operator-visible diagnostic emitted when the tracking file exists but
cannot be used as it is.

| Attribute | Value |
|---|---|
| `channel` | The tool's structured log output on standard error |
| `content` | The path of the affected file and the statement that the previous tracking data was not usable |
| `dropped entries` | The names of the entries that were dropped, when only single entries were unusable |
| `frequency` | Once per load of an unusable file; the file stays unusable until the next write |

## Unusable tracking entry

An entry whose value is `null`. It carries no process identity, so it is
dropped when the file is loaded, and the file is repaired at the next write.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `value` | JSON `null` | yes | The absence of any process identity for the entry |

## Operator-facing results of the stop commands

Not persisted, but part of the contract of the feature.

| Situation | `report` | `exit status` |
|---|---|---|
| A tracked process was stopped | The existing result line on standard output | 0 |
| The command is not tracked | A warning in the structured log on standard error | 0 |
| `stop-all` with tracked processes | The existing result line on standard output | 0 |
| `stop-all` without tracked processes | A report in the structured log on standard error that there is nothing to stop | 0 |

## Internal types

The implementer adds these to `internal/launcher`; they are not part of the
public `api` package.

| Type | Purpose |
|---|---|
| Parsed store content | The decoded entries, the names of the dropped entries, and whether the whole file was unusable |
| `ErrCommandNotTracked` | The exported sentinel that lets the CLI recognize the "not tracked" condition |
| `Launcher.TrackedProcesses()` | The names of all tracked processes, used by the CLI to detect that there is nothing to stop |
