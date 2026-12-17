# Research: Fix PID Store Null-File Panic

**Feature**: `001-fix-pid-null-panic` | **Spec**: `specs/001-fix-pid-null-panic/spec.md`
**Date**: 2026-12-15

All NEEDS CLARIFICATION items from the Technical Context of `plan.md` are resolved
below. Each decision states what was chosen, why, and what was rejected.

## R-001 — Detect an unusable tracking file

**Decision**: Parse the file into `map[string]json.RawMessage` first, then decode
each entry into the current or the legacy shape. A file whose whole value is
`null` is reported as unusable; an entry whose value is `null` is dropped and
reported; a file that is not a JSON object at all keeps failing with an
explicit error.

**Rationale**: `json.Unmarshal([]byte("null"), &entries)` leaves the map `nil`
without an error, and `Put` then panics with "assignment to entry in nil map".
Decoding into `json.RawMessage` is the only way to tell a `null` value from an
absent one, because the current struct decoding maps both to the zero value.
The raw-message pass keeps the two supported formats working: an entry that
decodes into the current shape is kept, an entry that only decodes into the
legacy shape is converted, and anything else keeps the existing "unsupported
pid store format" error.

**Alternatives considered**:
- *Normalize the nil map after the current decode* (the fix suggested in
  `.agents/to-do/BUGS.md`): stops the panic but cannot detect a `null` entry
  value, because the struct decode turns `null` into a zero-valued entry.
- *Pre-check the trimmed content for the literal `null`*: detects the whole-file
  case only, and duplicates the JSON parser's rules for whitespace.
- *Treat `null` as a corrupt file and refuse the launch*: rejected by the spec;
  `null` carries no data, so refusing would block a recoverable start.

## R-002 — Report the unusable file

**Decision**: The store logs a single warning through its injected
`*slog.Logger` when it loads an unusable file. The warning names the file and
states that the previous tracking data was not usable; dropped entry names are
added as a structured attribute.

**Rationale**: `internal/logger` is a pure dependency-injection package and
`PIDStore` already holds a `*slog.Logger` and uses it for persistence warnings.
`Load` returns only `error`, so a warning has no other channel inside the
store. The CLI's logger writes JSON to standard error, which satisfies the
spec's requirement that the warning reach the operator.

**Alternatives considered**:
- *Return a warning as an error from `Load`*: every caller would have to
  distinguish it from a real failure, and the launcher would have to treat it
  as success. That spreads the special case across the codebase.
- *Add a second output channel (plain text on stdout)*: rejected by the spec's
  assumption that no new output channel is introduced.

## R-003 — Repair the file on the next write

**Decision**: The file is repaired when the store is next written — by recording
or removing a tracked process — and not when it is read. Reading alone never
modifies the file.

**Rationale**: This is the behavior the operator confirmed. It keeps read-only
commands free of write side effects, keeps the warning meaningful for the
whole life of the unusable file, and still repairs the file in the common
case, because the first detached process that is recorded rewrites it.

**Alternatives considered**:
- *Repair the file while loading it*: rejected. It would make `status` and
  `list` write to disk, and an unwritable file would produce a second
  persistence warning on every read-only command.

## R-004 — Tell the CLI that a command is not tracked

**Decision**: Export the existing sentinel `errCommandNotTracked` from
`internal/launcher` as `ErrCommandNotTracked`, keeping its message and the
`%w` wrapping. The CLI matches it with `errors.Is` and reports a warning
instead of an error.

**Rationale**: The CLI cannot match an unexported error from another package.
Exporting the sentinel is the idiomatic Go way to let a caller distinguish one
expected condition from a real failure. `internal/launcher` is not a public
package, so the exported API of `api/` does not change, which the spec
requires.

**Alternatives considered**:
- *Check `store.Get(name)` before stopping*: a check-then-act race, and it
  duplicates the store's own lookup.
- *Make `Stop` return `nil` for an untracked command*: the library would lose
  the distinction between "stopped" and "was never tracked", which the public
  `api.Runner.Stop` contract relies on.

## R-005 — Keep the library contract, change the CLI contract

**Decision**: `internal/launcher` and the public `api` package keep returning
an error for an untracked command. Only the CLI translates it into a warning
and a successful exit.

**Rationale**: The spec forbids a change to the public API. A programmatic
consumer of `api.Runner.Stop` needs to distinguish "stopped" from "not
tracked", so the error must stay. The CLI is the layer that decides how a
condition is presented to a human operator.

**Alternatives considered**:
- *Change `api.Runner.Stop` to return a boolean*: rejected, it is a breaking
  change to the public API.

## R-006 — Detect that there is nothing to stop

**Decision**: Add `Launcher.TrackedProcesses() []string` to
`internal/launcher`, mirroring the existing `RunningProcesses()`, and use
`PIDStore.All()` in the CLI path that has no configuration. The CLI reports
"nothing to stop" when the tracked set is empty.

**Rationale**: The spec's condition is "no process is tracked", not "no
process is running": a tracked process that has already died is still an entry
in the file, and the operator asked to stop everything that is recorded.
`RunningProcesses()` cannot be used, because it filters out dead processes.
`Launcher.StopAll` cannot return the stopped names, because its result would
have to change the signature of the public `api.Runner.StopAll`.

**Alternatives considered**:
- *Change `StopAll` to return the stopped names*: rejected, it changes the
  public API.
- *Use `RunningProcesses()`*: rejected, it answers a different question.
- *Load the store a second time in the CLI just to count the entries*: rejected,
  it duplicates the load and can disagree with the store the launcher uses.

## R-007 — Where the new operator messages go

**Decision**: The "command is not tracked" warning and the "nothing to stop"
report are emitted through the CLI's structured logger, which writes JSON to
standard error. The existing result lines on standard output are kept for
successful outcomes and are not printed when nothing was stopped.

**Rationale**: The operator chose the structured log for the new messages, and
the same channel carries the unusable-file warning, so all three diagnostics
are read in one place. Keeping the positive results on standard output
preserves the existing behavior for scripts that read it.

**Alternatives considered**:
- *Plain text on standard output*: rejected, it would split the diagnostics
  across two streams.

## R-008 — Test strategy

**Decision**: Cover the behavior at the layer that owns it: the store for the
parsing and repair rules, the launcher for "the launch is not refused", and
the CLI for the exit status and the messages.

**Rationale**: The project mandates table-driven tests named
`Test<Function>_<Scenario>`, the standard library only, and `t.TempDir()` for
filesystem isolation. The regression test for the panic belongs in
`internal/launcher/pidstore_test.go`, next to the existing
`TestPIDStore_Load_CorruptFile` and `TestPIDStore_Stop_Unknown` cases, so it
fails before the fix and passes after it.

**Alternatives considered**:
- *Only an end-to-end CLI test*: it would not pin down the parsing rules, and
  the CLI test cannot observe the warning that the store emits.
