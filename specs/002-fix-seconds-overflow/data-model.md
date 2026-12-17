# Data Model: Reject Out-of-Range Delay and Timeout Values

**Feature**: `002-fix-seconds-overflow` | **Spec**: `specs/002-fix-seconds-overflow/spec.md`
**Date**: 2026-12-16

The feature changes no persisted schema of the configuration file. It changes
when a duration value is accepted: a value that cannot be honored as a length
of time is refused instead of being accepted and then read as "not set". The
entities below are the ones the specification names; the internal types are
listed for the implementer.

## Duration setting

One of the configuration entries that expresses a length of time in seconds,
together with the command-line options that set the first two.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `setting` | string | yes | The setting the value belongs to: `delay`, `timeout`, `health_check.interval` or `health_check.timeout` |
| `value` | string | yes | The value as the operator wrote it, for example `1e10`; for a YAML scalar this is the scalar text without the surrounding quotes and without an explicit tag, and for a command-line option it is the option text |
| `command` | string | no | The name of the command the setting belongs to; empty for a value supplied on the command line, which has no command yet |

**Validation rules** (from the requirements):

- `setting` must be one of the four names above; a value of any other setting
  is not a duration (FR-001).
- `value` is the text of the value, never a reformatted number, so that the
  operator can find the offending line in the file (FR-003, SC-013); for a
  YAML scalar this is the scalar text without the surrounding quotes and
  without an explicit tag, and for a command-line option it is the option
  text.
- `command` names the command the setting belongs to, so that a report over
  several commands stays unambiguous (FR-003); it is empty for a value
  supplied on the command line, which has no command yet.

**State transitions**: none. A duration setting is read from the file or from
the command line and is either honored or refused; it is never rewritten
(FR-014).

## Representable duration range

The range of lengths of time the tool can express.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `lower_bound` | duration | yes | One nanosecond; a positive value below it cannot be represented (FR-016) |
| `upper_bound` | duration | yes | The largest length of time an `int64` nanosecond count can hold — strictly below 2^63 nanoseconds, exactly 9223372036.854775 seconds, roughly 292 years; the first value above it, 9223372036.854776 seconds, is refused (FR-005) |

**Validation rules**:

- The bounds are the same for every duration setting and for both ways of
  supplying a value (FR-004).
- The bounds are not configurable (FR-005).
- Zero is inside the range: it means "not set" and is honored as before
  (FR-009).
- A value inside the range that cannot be expressed exactly is honored at the
  whole nanosecond it rounds down to (FR-016).

## Out-of-range duration

A duration value outside the representable range.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `reason` | string | yes | Why the value was refused: it is above the upper bound, or it is a positive value below the lower bound |
| `setting` | string | yes | The setting the value belongs to |
| `value` | string | yes | The value as the operator wrote it, with the same text rule as `Duration setting.value` |
| `command` | string | no | The name of the command the setting belongs to; empty for a value supplied on the command line, which has no command yet |

**State transitions** (unchanged by this feature):

```text
written ──► in range ──► honored exactly as before
   │
   └────────► out of range ──► refused with an explicit error, nothing is started
```

## Rejection report

The operator-visible error returned when a configuration or a command-line
value holds a duration that cannot be honored.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `violations` | list | yes | One entry per refused value; never empty when the report is returned |
| `accepted_range` | string | yes | The accepted range, shown so that the operator can correct the value |

**Validation rules**:

- Every entry of `violations` names the setting, the value as written and the
  command when the value came from a configuration file (FR-003, SC-012).
- The report is returned as an error, never as a warning, and no command is
  started while it exists (FR-002).
- The report is produced for every refused value of the file, not only for the
  first one (FR-017).

## Duration default

The fallback the tool uses when a duration is not set at all — for example the
one-second probe interval and the ten-second probe timeout.

| Field | Type | Required | Meaning |
|---|---|---|---|
| `applies_to` | string | yes | An unset value only; never a refused one (FR-015) |

## Internal types

The implementer adds these to `internal/config`; they are not part of the
public `api` package, whose exported surface does not change (FR-013).

| Type | Purpose |
|---|---|
| `ErrSecondsOutOfRange` | The sentinel that lets a caller recognize the rejection with `errors.Is` |
| `DurationRangeError` | The named error type that carries the violations and wraps the sentinel |
| `DurationViolation` | One refused value: the setting, the value as written, the command and the reason |
| `ParseDurationSeconds` | The package-level guarded parser, exported within `internal/config` and not part of the public `api` package, shared by the YAML path and the command line |
| The collecting pass | The first reading of the configuration, which walks the YAML node tree and collects the violations |
