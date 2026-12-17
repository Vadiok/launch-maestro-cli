# Research: Reject Out-of-Range Delay and Timeout Values

**Feature**: `002-fix-seconds-overflow` | **Spec**: `specs/002-fix-seconds-overflow/spec.md`
**Date**: 2026-12-16

All NEEDS CLARIFICATION items from the Technical Context of `plan.md` are resolved
below. Each decision states what was chosen, why, and what was rejected.

## R-001 — Where the guard lives and what it compares

**Decision**: The guard lives in a new file `internal/config/durations.go`. It
converts a number of seconds into a `time.Duration` only after the nanosecond
product has been checked: the product must be strictly below `2^63`
nanoseconds — `float64(math.MaxInt64)` is exactly `2^63`, so this is the
largest value an `int64` nanosecond count can hold — and a positive product
must be at least one nanosecond.

**Rationale**: The defect is an unchecked conversion. `time.Duration(seconds *
float64(time.Second))` multiplies a `float64` and then converts it to an
`int64`; above roughly 9.22e9 seconds the product exceeds the range of
`int64` and the conversion wraps around to a negative number. The runtime
reads a negative delay as "do not wait" and a negative timeout as "no
timeout", so the operator's value is silently discarded. Comparing the
nanosecond product *before* the conversion is the only place where the
overflow is still visible, because after the conversion the information is
gone. The same check also catches the opposite end: a positive value below one
nanosecond would be truncated to zero, which the runtime reads as "not set"
(FR-016).

The accepted range therefore is one nanosecond up to the largest representable
length of time — about 9223372036.854775 seconds, roughly 292 years. The
first value above it is rejected.

**Alternatives considered**:
- *Clamp the value to the maximum*: rejected. FR-015 forbids substituting a
  value for a rejected one, and a clamped delay of 292 years is not what the
  operator wrote.
- *Introduce a practical, smaller cap*: rejected. FR-005 forbids an arbitrary
  limit and a configurable bound.
- *Detect the overflow after the conversion*: impossible. The wrapped negative
  value is indistinguishable from a value the operator actually wrote.
- *Convert through `int64` arithmetic*: the product already overflows before
  the conversion, so the arithmetic would have to be checked with the same
  comparison.

## R-002 — `ParseSeconds` keeps its contract

**Decision**: `ParseSeconds` continues to validate the number only — the
format, `NaN`, infinity and a negative value — and keeps returning a
`float64`. The range guard is a separate exported helper,
`ParseDurationSeconds(value string) (time.Duration, error)`, which calls
`ParseSeconds` first and then applies the guard of R-001.

**Rationale**: FR-008 requires the errors for values that are not numbers,
infinite or negative to stay exactly as they are, and the existing table test
`TestParseSeconds` pins them. Extending `ParseSeconds` itself would change an
exported contract for reasons that have nothing to do with the defect, and the
function returns a `float64` — it cannot carry the "value as the operator
wrote it" that FR-003 requires for the per-setting report.

**Alternatives considered**:
- *Extend `ParseSeconds` with the range check*: rejected, it changes an
  exported contract and cannot carry the per-setting context.
- *Repeat the number checks in the new helper*: rejected, the number checks
  stay in `ParseSeconds` and the new helper reuses them.

## R-003 — How the YAML path reports every rejected value at once

**Decision**: The configuration is read twice. The first pass walks the YAML
node tree and collects every duration that cannot be represented, together with
the setting it belongs to, the command it belongs to and the text the operator
wrote. When that pass found nothing, the normal strict decoding runs, and it
applies the same guard, so a setting the first pass ever missed is still
refused instead of being silently accepted.

**Rationale**: FR-017 requires a single report that names every offending
setting, and the strict decoder stops at the first error, so it cannot produce
that report. The node tree is the only representation that keeps both the raw
text of a value and the command it belongs to, which FR-003 and SC-013
require. The second pass keeps the strict behavior of the tool: unknown fields
are still rejected, the document count is still checked, and the defaults and
the environment expansion still happen exactly as before (FR-010).

**Alternatives considered**:
- *Collect the violations while decoding*: the decoder aborts on the first
  error, so the report would hold a single entry.
- *Decode into a lenient duplicate of the schema first*: the duplicate would
  drift from the real schema and would have to be maintained with it.

## R-004 — What the first pass does not report

**Decision**: The first pass reports range violations only. A value that is
not a number, infinite or negative keeps failing in the strict pass with its
existing error (FR-008). A file that holds both kinds of problem reports the
range violations first; the operator repairs them and meets the others next.

**Rationale**: FR-008 requires those errors to keep their identity. Folding
them into the aggregate report would change the error an operator already
knows for a value that is already refused correctly, and the specification
only asks for an aggregate report for values that are *out of range*.

**Alternatives considered**:
- *Aggregate every kind of violation in one report*: rejected, it would change
  the existing error text for values that are already rejected correctly.

## R-005 — The shape of the rejection error

**Decision**: The rejection is a named error type, `DurationRangeError`, that
wraps the sentinel `ErrSecondsOutOfRange`. It carries the list of violations
— the setting, the value as the operator wrote it and the command — and its
message states the accepted range.

**Rationale**: `.golangci.yml` enables `err113`, which rejects errors that are
created dynamically. A sentinel plus a named type satisfies it and lets a
caller recognize the condition with `errors.Is`, the way the package already
does for the other duration errors (`ErrInvalidSecondsFormat`,
`ErrSecondsNegative`). The message satisfies FR-003 and SC-009 and SC-013: the
operator can find the offending line and correct it without opening the file.

**Alternatives considered**:
- *`fmt.Errorf` with the sentinel wrapped in*: it cannot carry the list of
  violations.
- *A plain string error*: it cannot be recognized by a caller.

## R-006 — The command-line path

**Decision**: `buildCommand` in `cmd/launch-maestro-cli/main.go` uses the
same guarded parser as the YAML path, so `--delay` and `--timeout` are refused
before the command is added.

**Rationale**: FR-006 requires the same bounds on both paths, and FR-007
requires that a refused addition leaves the configuration file unchanged. The
file is written by `cfg.Save` only after `cfg.AddCommand` has succeeded, so
refusing the value in `buildCommand` leaves the file byte-for-byte unchanged
(SC-008) without a rollback.

**Alternatives considered**:
- *Validate the value after the command was added*: the file would have to be
  written and then restored.
- *Give the CLI its own bound*: rejected, FR-004 requires the same bounds on
  every path.

## R-007 — The stop path keeps working

**Decision**: No change. `stopAllCmd` already falls back to stopping the
tracked processes without dependency order when `config.Load` fails, and it
logs the load error as a warning; `stopCmd` never reads the configuration.

**Rationale**: FR-018 requires that a rejected configuration does not prevent
the operator from stopping the tracked processes. The existing fallback
already does exactly that, and the warning carries the rejection message,
which names the offending values (SC-015). The behavior is pinned by a test
rather than by new code.

**Alternatives considered**:
- *Add a separate branch for an out-of-range configuration*: it would
  duplicate the existing fallback and its message.

## R-008 — Where the guard applies in the library

**Decision**: The guard is applied inside `unmarshalConfig`, which both
`config.Load` and `config.LoadRaw` call. The public `api.LoadConfig` and
`api.LoadConfigRaw` therefore return the same rejection as the command line
(FR-019). Durations that a program puts into a configuration in memory are
not touched.

**Rationale**: The defect is in the file path, and `api` delegates to
`config.Load`. The specification keeps the in-memory contract of the library
out of scope, so the guard stays where the file is read.

**Alternatives considered**:
- *Apply the guard in `api.LoadConfig` as well*: rejected, it would duplicate
  the rule and leave `config.Load` and the library on different contracts.

## R-009 — Test strategy

**Decision**: The behavior is covered at the layer that owns it: the
boundaries and the report in `internal/config/durations_test.go`, the
load-level behavior in `internal/config/config_test.go`, the command line in
`cmd/launch-maestro-cli/main_test.go`, and the library path in
`api/api_test.go`.

**Rationale**: The constitution requires table-driven tests named
`Test<Function>_<Scenario>` in the same package as the code, the standard
library only, `t.TempDir()` for filesystem isolation, and the race detector.
FR-011 requires a check for `delay`, for `timeout`, for the health-check
values and for the command-line values.

**Alternatives considered**:
- *Only an end-to-end CLI test*: it would not pin down the boundaries of the
  accepted range.

## R-010 — Documentation and the bug tracker

**Decision**: The README documents the accepted range of the duration settings
and the error the operator sees. The BUG-2 section of `.agents/to-do/BUGS.md`
is removed once the fix and its regression tests are in place; the title, the
other sections and the remaining rows of the prioritized fix plan stay
untouched.

**Rationale**: The plan lists both as required actions, and the constitution
requires the documentation to stay consistent with the behavior. The release
notes of the next release mention the change, because values that were
silently accepted before are now refused.
