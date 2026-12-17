# Contract: CLI commands affected by the feature

**Feature**: `002-fix-seconds-overflow` | **Spec**: `specs/002-fix-seconds-overflow/spec.md`
**Date**: 2026-12-16

This contract covers the commands whose observable behavior changes. The
commands, the flags and the configuration schema are unchanged; only the
outcome for a duration value outside the accepted range changes.

## Streams

| Stream | Content |
|---|---|
| Standard output | The result lines of a successful action |
| Standard error | The structured log records and the errors |

The log format is JSON by default. The rejection of a duration value is an
error, not a log record: it ends the invocation with a non-zero exit status.

## `add`

| Situation | Standard output | Standard error | Exit status |
|---|---|---|---|
| The command was added | `command "<name>" added to <path>` | — | 0 |
| `--delay` or `--timeout` is outside the accepted range | — | The error that names the option and the value | 1 |
| `--delay` or `--timeout` is not a number, infinite or negative | — | The existing error | 1 |
| The configuration file already holds an out-of-range value | — | The error that names the setting, the value and the command | 1 |

Rules:

- A refused option never reaches the configuration file: the value is checked
  before the command is added, and the file is written only after the addition
  succeeded, so the file stays byte-for-byte identical (FR-007, SC-008).
- A configuration that already holds an out-of-range value is refused by the
  editing commands as well, so that an unusable file cannot be edited or
  extended while it stays unusable (FR-010). The operator repairs the file by
  correcting the offending value; the editing commands never silently drop or
  alter it.

## The default command (the launch)

| Situation | Standard output | Standard error | Exit status |
|---|---|---|---|
| The configuration is valid | — | The existing log records | 0 |
| The configuration holds an out-of-range value | — | The error that names every setting, value and command | 1 |

Rules:

- The rejection is an error and no command is started (FR-002).
- Every refused value of the file is reported in one error, so that the
  operator repairs the file in one pass (FR-017).

## `validate`

| Situation | Standard output | Standard error | Exit status |
|---|---|---|---|
| The configuration is valid | The existing validation result | — | 0 |
| The configuration holds an out-of-range value | — | The error that names every setting, value and command | 1 |

The `validate` command reads the configuration exactly like the launch does,
so it reports the same rejection.

## `stop` and `stop-all`

| Situation | Standard output | Standard error | Exit status |
|---|---|---|---|
| The configuration is refused, and the processes are tracked | The existing result line | A warning that the configuration was refused, naming the refused values | 0 |
| The configuration is refused, and nothing is tracked | The existing result line | The same warning | 0 |

Rules:

- A refused configuration never prevents the operator from stopping the
  processes that are already tracked: the tracked processes are stopped without
  dependency order, and the refused values are reported as a warning
  (FR-018, SC-015).
- `stop -name <command>` does not read the configuration at all, so it is not
  affected by a refused value.

## `remove`

| Situation | Standard output | Standard error | Exit status |
|---|---|---|---|
| The command was removed | `command "<name>" removed from <path>` | — | 0 |
| The configuration file holds an out-of-range value | — | The error that names the setting, the value and the command | 1 |

The editing commands share the refusal of `add`, because they read the same
file through the same loader (FR-010).

## The `api` package

Unchanged. The exported surface of `api` is not changed by this feature; the
behavior of the file-reading functions is described in
`contracts/api-package.md`.
