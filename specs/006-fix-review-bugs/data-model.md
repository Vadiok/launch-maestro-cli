# Data Model: Fix Remaining Code-Review Bugs

**Feature**: `006-fix-review-bugs` | **Spec**: `specs/006-fix-review-bugs/spec.md`
**Date**: 2026-12-18

This document describes the entities the feature introduces or changes, the
validation rules that apply to them, and the state transitions of the run. It
refers to the contracts in `contracts/` for the behavior that is visible from
the outside.

## Environment reference

The unit of the environment expansion. It is a piece of text inside a
configuration value, not a stored object: the scanner recognizes it while it
walks the value and produces the result directly.

| Field | Type | Description |
|---|---|---|
| `raw` | string | The reference as it was written, for example `${VAR:-default}` — used in the warning that names an unsupported form |
| `name` | string | The name of the variable, for example `VAR` |
| `form` | enum | `plain` (`$VAR`, `${VAR}`), `default` (`${VAR:-default}`), `required` (`${VAR:?message}`), `unsupported` (every other form) |
| `operand` | string | The default value of the `default` form, the message of the `required` form, empty otherwise |

Rules:

- The name is the longest run of `[A-Za-z_][A-Za-z0-9_]*` at the start of the
  reference. A name that is empty, or that is followed by an operator the tool
  does not know, makes the form `unsupported`.
- The operand of the `default` form is itself scanned for references, with the
  same rules. It is resolved only when the default is used.
- The operand of the `required` form is used verbatim; it is not scanned.

Relationships:

- A reference is resolved against the **environment of the command**: the `env`
  map of the command first, the environment of the process second.
- A reference that resolves to a value in the `env` map is resolved through the
  chain of the map, so a map entry can refer to another entry and to the
  environment of the process. A cycle between the entries of the map is an
  error (`errEnvVarCycle`); a reference to the entry itself uses the inherited
  value of the variable, as a shell does.

Validation:

| Situation | Result |
|---|---|
| `${VAR}` and `VAR` is set and not empty | The value of the variable, no warning |
| `${VAR}` and `VAR` is unset | An empty string, plus the warning "environment variable "VAR" is not set" |
| `${VAR:-default}` and `VAR` is set and not empty | The value of the variable, the default is not evaluated |
| `${VAR:-default}` and `VAR` is unset or empty | The expanded default, no warning |
| `${VAR:-default}` and the default refers to a variable that is unset | The empty string for that reference, plus its warning |
| `${VAR:?message}` and `VAR` is unset or empty | The configuration fails with `errEnvVarRequired` and the message |
| An unsupported form | An empty string, plus the warning that names the form; the configuration loads |

## Tracked process record

The information stored for one launched process in the tracking file. The
format on disk does not change; what changes is the meaning of a record
without a start time.

| Field | Type | Description |
|---|---|---|
| `pid` | int | The process identifier of the launched process. The identifier may be taken over by an unrelated process after the tracked one ends, which is why the instance is pinned before the process is signaled |
| `startTime` | uint64 | The moment the process started, in the unit of the platform — it identifies the process instance, so a PID that was taken over by another process is not mistaken for the tracked one. Zero when the start time could not be determined |

Relationships:

- A record belongs to one command name, which is the key of the record in the
  tracking file.
- A record is written by the launch path and removed by the stop path and by
  the clean-up of the entries whose process is gone.

Validation:

| Situation | Result |
|---|---|
| The record has a start time and the process has the same start time | The process is the tracked one; it may be signaled |
| The record has a start time and the process has a different start time | The PID was reused; the process is not signaled, the entry is removed, the operator is warned |
| The record has a start time and the start time cannot be read while the process is alive | The identity cannot be confirmed; the process is not signaled unless the override is used, the entry stays |
| The record has no start time (an entry written by an older version) and the process is alive | The identity cannot be confirmed; the same as above |
| The record has no start time and the process is not alive | The process is gone; the entry is removed, nothing is signaled |

## Tracking file and lock file

| File | Description |
|---|---|
| `<config>.pids.json` | The tracking file: a JSON object whose keys are the command names and whose values are the tracked process records. It is written atomically (a temporary file in the same directory, then a rename) with the permissions `0600` |
| `<config>.pids.json.lock` | The lock file: an empty file that carries the advisory lock that serializes the read-modify-write of the tracking file between the invocations of the tool. It is created with the permissions `0600` and stays on disk |

| Field | Type | Description |
|---|---|---|
| `path` | string | The path of the tracking file: `<config>.pids.json`, next to the configuration |
| `lockPath` | string | The path of the lock file: `<config>.pids.json.lock`. It is created with the permissions `0600` and stays on disk |
| `permissions` | int | The permissions of both files: `0600` |
| `writeSequence` | ordered steps | The write sequence: take the lock, read the file again, apply the change, write the result atomically, release the lock |

Rules:

- The lock covers the whole read-modify-write: take the lock, read the file
  again, apply the change, write the result, release the lock.
- The entries the store already knows are merged with the entries read under
  the lock, so that the entries of another invocation are not lost.
- A file that cannot be locked does not stop the run: the tool warns that the
  file cannot be locked and that concurrent invocations may lose entries, and it
  writes the file without the lock.
- A tracking file that holds the JSON value `null`, or an entry whose value is
  `null`, keeps its current behavior: it is treated as an unusable file, the
  entries the store already knows are kept, and a warning names the file.
- A tracking file that is not valid JSON, or not a JSON object, is an explicit
  error and the file is left untouched.

## Shell invocation

The combination of the command to run, its arguments, and the shell that
interprets them.

| Field | Type | Description |
|---|---|---|
| `cmd` | string | The raw command string. It is passed to the shell as it is written, so that the operators of a shell — a pipe, a redirection, a chaining — keep working |
| `args` | []string | The arguments. Each of them reaches the command exactly as it was configured, with the one exception that the specification names for Windows |
| `shell` | bool | Whether the command runs through a shell |
| `shellPath` | string | The shell to run. Empty means the documented default of the platform: `/bin/sh` on Unix-like systems, `cmd.exe` on Windows |

Rules:

- `shell_path` has an effect only when `shell` is `true`; otherwise the
  configuration produces the warning that a setting without an effect produces.
- `shell_path` is not expanded: it is used as it is written.
- The shell of the login environment (`$SHELL`) is never used.
- On Unix-like systems the arguments are quoted with single quotes, so that
  every character of an argument reaches the command unchanged.
- On Windows the arguments are encoded for the two parsers that read them — the
  argument parser of the C runtime and `cmd.exe` — as described in
  `contracts/shell-mode.md`.

## Command state during a run

The state of one configured command in one run. The run reports the commands
that it did not start. The states other than `skipped-interrupted` describe the
behavior that exists today; this feature changes only the interruption path.

| State | Meaning | How the run treats it |
|---|---|---|
| waiting | The command waits for its dependencies or for its delay | Nothing is started |
| launched | The process was started | The process is tracked |
| finished | The process ended (a command that does not run detached) | The entry is removed from the tracking file |
| failed | The command failed, timed out, or its health check did not succeed | Its dependents are skipped |
| skipped-dependency | The command was skipped because a dependency failed | It is treated as failed, so its own dependents are skipped as well |
| skipped-interrupted | The command was skipped because the run was interrupted | It is named in the report of the interrupted run, and it is written to the structured log |

Transitions:

```text
                    ┌──────────────► skipped-interrupted
                    │              (the context was canceled)
                    │
   waiting ─────────┼──────────────► launched ──────► finished
      │             │                   │
      │             │                   └───────────► failed
      │             │
      └─────────────┴──────────────► skipped-dependency ──► failed
```

Rules:

- No command moves from any state into `launched` after the run has been
  interrupted.
- The run ends with a non-zero status when at least one command was skipped
  because the run was interrupted.
- The report of the interrupted run names every command in the state
  `skipped-interrupted`, on standard error and in the structured log.

## Stop options

The explicit choice of the operator to stop a process whose identity cannot be
verified.

| Field | Type | Description |
|---|---|---|
| `allowUnverified` | bool | Stop the process even though its identity could not be confirmed. The default is false |

Rules:

- The option applies to one named command. `stop-all` has no such option.
- When the option is used, the tool writes a loud warning that names the
  command and states that the identity could not be verified, and it signals the
  process anyway.
- The option is available on the command line (`stop --force-unverified`) and in
  the public package (`api.Runner.StopUnverified`).

## Changes to the configuration schema

| Field | Type | Required | Description |
|---|---|---|---|
| `shell_path` | string | | The shell that runs the command in shell mode. Empty means the documented default of the platform |

The field is optional and additive: a configuration that does not use it stays
valid, and a configuration that uses it is rejected by the versions of the tool
that predate it — the normal cost of a new field in a schema whose unknown
fields are rejected.

The defaults of the other fields do not change: `detach` stays `true` and
`shell` stays `false`.
