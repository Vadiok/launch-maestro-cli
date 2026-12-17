# Implementation Plan: Reject Out-of-Range Delay and Timeout Values

**Branch**: `002-fix-seconds-overflow` | **Date**: 2026-12-15 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/002-fix-seconds-overflow/spec.md`

## Summary

A duration setting in a configuration file is written as a number of seconds and
converted into a length of time by multiplying it with one billion. The
conversion has no range check: a value above the largest length of time the
machine can hold wraps around into a *negative* number, and the runtime reads a
negative delay or timeout as "not set at all". The operator asks for a delay of
ten billion seconds and gets no delay; the operator asks for a timeout and gets
a command that runs forever, with no message in either case.

The fix guards the conversion where the number becomes a length of time, so
every duration setting is either honored exactly as written or explicitly
refused. The guard is shared by the configuration file and by the `--delay` and
`--timeout` options of the `add` command, which are the two ways a duration
enters the tool. The accepted range is the full range the tool can represent:
from one nanosecond up to roughly 9.22 billion seconds (about 292 years).

Because the specification asks for *every* rejected setting to be reported in
one message, the configuration is read twice: a first pass over the document
tree collects every duration that cannot be represented, together with the
command it belongs to and the text the operator wrote; the normal strict
reading follows only when that pass found nothing. The second, strict reading
still applies the same guard, so a setting the first pass ever missed is still
refused instead of silently accepted.

The public library package, the command-line flags and the configuration schema
do not change.

## Technical Context

**Language/Version**: Go 1.27.5 (the version declared in `go.mod`; the linter
runs with `run.go: "1.27"`)

**Primary Dependencies**: `gopkg.in/yaml.v3`, `github.com/mattn/go-shellwords`,
`golang.org/x/sys` — the three approved modules of `go.mod`. The feature adds
none (FR-012).

**Storage**: one YAML configuration file per invocation; no database, no cache.
The process-tracking file is not touched.

**Testing**: Go standard `testing` with the race detector, table-driven tests
named `Test<Function>_<Scenario>`, `t.TempDir()` for filesystem isolation, no
third-party assertion library

**Target Platform**: Linux, macOS and Windows on amd64 and arm64. The change is
in shared, platform-independent code; no build-tagged file is added or
modified.

**Project Type**: CLI, plus the public `api` library package

**Performance Goals**: a configuration file is read once per invocation. The
change adds a second reading pass over the same bytes, which is linear in the
size of the file: a configuration holds a handful of commands, so the pass
costs microseconds and is not on any latency path.

**Constraints**: standard library only (FR-012); the public `api` surface, the
CLI flags and the YAML schema are unchanged (FR-013); every message is in
English; errors are returned, never raised as panics; the accepted range is
the full range the tool can represent and is not configurable

**Scale/Scope**: one configuration file per invocation with a handful of
commands; the change is local to the configuration package and to the one
command-line helper that builds a command

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Gate applied | Result |
|---|---|---|
| I. Modular Architecture | The guard belongs to `internal/config` (the package that owns parsing and validation); the command-line helper in `cmd/launch-maestro-cli` calls it. `api/` is not touched. | PASS |
| II. English-Only Artifacts | Every new message, comment and document is English. | PASS |
| III. Test-First Development and Coverage Gates | Regression tests in the same package as the code, named `Test<Function>_<Scenario>`, passing under `-race`, using `t.TempDir()` and the standard library only. The `config` coverage floor of 90% must still hold. | PASS |
| IV. Automated Quality Gates | `make fmt && make vet && make test && make lint` must pass; `.golangci.yml` is unchanged, so the enabled linter set and the thresholds stay as they are. The new error type satisfies `err113` (a sentinel plus a wrapped, named error type) and `revive` (exported names documented). | PASS |
| V. Dependency Injection and Explicit State | No package-level mutable state is added; the guard is a pure function over its input; errors are wrapped with `%w`; the fix removes a silent misbehavior instead of adding a panic. | PASS |
| VI. Cross-Platform Portability | Only shared files change; `make cross-build` must still succeed for linux, darwin and windows. | PASS |
| VII. Structured Observability | The rejection is returned as an error and printed by the existing error path on standard error; no `fmt.Println` is added to a production path; no environment value is logged. | PASS |
| VIII. Public API Stability and Semantic Versioning | The `api` package, the CLI flags and the YAML schema are unchanged. Values that were silently accepted before are now refused, which is a user-facing behavior change and must be stated in the README and in the release notes of the next release. | PASS, with required documentation actions |

**Required actions before the change is merged**:

1. `README.md` — document the accepted range of the duration settings and the
   error the operator sees for a value outside it.
2. `.agents/to-do/BUGS.md` — remove the BUG-2 section once the fix and its
   regression tests are in place; the title, the other sections and the
   remaining rows of the prioritized fix plan stay untouched.
3. The release notes of the next release mention that out-of-range duration
   values are now refused instead of silently ignored.

**Complexity Tracking**: no violations were identified, so no entry is needed.
The change adds no package, no dependency and no abstraction beyond the small
set of helpers the guarded conversion and the report need.

## Project Structure

### Documentation (this feature)

```text
specs/002-fix-seconds-overflow/
├── plan.md              # This file (/speckit.plan command output)
├── research.md          # Phase 0 output (/speckit.plan command)
├── data-model.md        # Phase 1 output (/speckit.plan command)
├── quickstart.md        # Phase 1 output (/speckit.plan command)
├── contracts/
│   ├── duration-validation.md  # the accepted range and the error contract
│   ├── cli-commands.md         # the command-line surface of the change
│   └── api-package.md          # the public library surface (unchanged)
├── checklists/
│   └── requirements.md  # Specification quality checklist
└── tasks.md             # Phase 2 output (/speckit.tasks command - NOT created by /speckit.plan)
```

### Source Code (repository root)

```text
internal/config/
├── durations.go        # new: the guarded seconds parser, the accepted range, the violation type, the report
├── durations_test.go   # new: the range boundaries, the aggregation, the message shape
├── config.go           # changed: the guarded parser replaces the raw conversion; the reading gains the first pass
└── config_test.go      # changed: the seconds table gains the out-of-range cases; loading refuses them

cmd/launch-maestro-cli/
├── main.go             # changed: the command-line helper uses the guarded parser
└── main_test.go        # changed: an out-of-range option is refused and the file stays unchanged

README.md                       # changed: the accepted range and the error
.agents/to-do/BUGS.md           # changed: the BUG-2 section is removed when the work lands
```

**Structure Decision**: single project, unchanged. The guard belongs in
`internal/config`, the package that already owns parsing, validation and the
duration types, and it follows the pattern of `internal/config/env.go`, which
keeps one user-input concern in its own file. The command-line helper stays in
`cmd/launch-maestro-cli` and calls the same parser, so the two entry points
cannot drift apart. No new package, no new file outside `internal/config`, and
`api/` is left alone, so the public surface stays stable.

## Post-Design Constitution Re-Check

Re-evaluated after the Phase 1 design (`research.md`, `data-model.md`,
`contracts/`, `quickstart.md`):

| Principle | Result after design | Reason |
|---|---|---|
| I. Modular Architecture | PASS | The parsing and the report stay in `internal/config`; the command-line package only calls the exported parser; `api/` is untouched. |
| II. English-Only Artifacts | PASS | The contract documents, the error messages and the comments are English. |
| III. Test-First Development and Coverage Gates | PASS | The quickstart lists the automated checks per rule; the tests live next to the code and use the standard library only. |
| IV. Automated Quality Gates | PASS | No new linter exceptions; the error type is a named type that wraps a sentinel, which satisfies `err113`, and the helper functions stay small enough for `gocyclo` (15) and `cyclop`. |
| V. Dependency Injection and Explicit State | PASS | The guard and the report are pure functions; no global state; errors are wrapped with `%w`. |
| VI. Cross-Platform Portability | PASS | Shared files only; no build-tagged file is touched. |
| VII. Structured Observability | PASS | The operator message travels through the existing error path; no unstructured output is added. |
| VIII. Public API Stability and Semantic Versioning | PASS | The exported API of `api/`, the flags and the schema are unchanged; the behavior change is documented in the README and the release notes. |

No gate failed before or after the design, so no violation needs to be
justified in the Complexity Tracking table.
