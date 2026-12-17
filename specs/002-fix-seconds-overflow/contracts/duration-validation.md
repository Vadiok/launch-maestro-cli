# Contract: duration validation

**Feature**: `002-fix-seconds-overflow` | **Spec**: `specs/002-fix-seconds-overflow/spec.md`
**Date**: 2026-12-16

This contract covers the accepted range of the duration settings and the error
the operator sees for a value outside it. The configuration schema, the flags
and the public `api` package are unchanged.

## The accepted range

| Bound | Value | Meaning |
|---|---|---|
| Lower | 1 nanosecond (0.000000001 seconds) | A positive value below it cannot be represented and is refused |
| Upper | Strictly below 2^63 nanoseconds — 9223372036.854775 seconds, roughly 292 years | The largest length of time an `int64` nanosecond count can hold; the first value above it, 9223372036.854776 seconds, is refused |

Rules:

- The bounds are the same for `delay`, `timeout`, `health_check.interval`,
  `health_check.timeout`, `--delay` and `--timeout` (FR-004).
- The bounds are not configurable (FR-005).
- Zero is inside the range: it means "not set" and is honored as before
  (FR-009).
- A value inside the range that cannot be expressed exactly is honored at the
  whole nanosecond it rounds down to, for example 1.5 nanoseconds becomes one
  nanosecond (FR-016).
- A value at the upper bound is accepted; the first value above it is
  refused.

## The rejection

| Situation | Result |
|---|---|
| A duration value outside the accepted range | An explicit error; no command is started (FR-001, FR-002) |
| Several duration values outside the accepted range | One error that names all of them (FR-017) |
| A value that is not a number, infinite or negative | The existing errors, unchanged (FR-008) |

The error carries:

- the setting the value belongs to — `delay`, `timeout`,
  `health_check.interval` or `health_check.timeout`;
- the value as the operator wrote it — the text of the YAML scalar without the
  surrounding quotes and without an explicit tag, or the option text on the
  command line;
- the command the setting belongs to, when the value came from a file; a value
  supplied on the command line has no command yet;
- the accepted range.

The error is a named type that wraps the sentinel `ErrSecondsOutOfRange`, so a
caller can recognize the condition with `errors.Is` the way it recognizes the
other duration errors.

### The message

The wording is not fixed by the specification; it must carry the four pieces
of information above. A report over two commands looks like this:

```text
invalid duration values: command "api": delay: 1e10 is larger than the largest representable duration; command "web": health_check.timeout: 1e10 is larger than the largest representable duration (accepted range: 0.000000001s to 9223372036.854775s)
```

## The settings that are covered

| Setting | Where it is written | Covered |
|---|---|---|
| `delay` | In the `delay` entry of a command | yes (FR-001) |
| `timeout` | In the `timeout` entry of a command | yes (FR-001) |
| `health_check.interval` | In the `health_check` entry of a command | yes (FR-001) |
| `health_check.timeout` | In the `health_check` entry of a command | yes (FR-001) |
| `--delay` | On the command line of `add` | yes (FR-006) |
| `--timeout` | On the command line of `add` | yes (FR-006) |

## What the change does not do

- It does not clamp, round or replace a refused value (FR-014, FR-015).
- It does not change the YAML schema, the flags or the exported API of the
  public `api` package (FR-013).
- It does not change the values that are accepted today: whole seconds,
  fractional seconds, zero and the values at the upper bound are honored
  exactly as before (FR-009).
- It does not touch a duration that a program puts into a configuration in
  memory instead of reading one from a file; that path keeps its own contract
  (FR-019, and the Out of Scope section of the specification).
