# Implementation Plan: Fix PID Store Null-File Panic

**Branch**: `001-fix-pid-null-panic` | **Date**: 2026-12-15 | **Spec**: [spec.md](spec.md)

**Input**: Feature specification from `specs/001-fix-pid-null-panic/spec.md`

## Summary

The process tracking file (`<config>.pids.json`) is decoded into a map. The
JSON value `null` decodes into that map without an error but leaves it `nil`,
so the first recorded process panics with "assignment to entry in nil map" and
the run dies right after the processes were spawned. The fix decodes the file
through raw JSON values, so that a `null` file and a `null` entry are
recognized as unusable, treated as an empty store, and reported as a warning
through the existing structured logger. The file is repaired when the store is
next written, so reading it never has a side effect.

The same change turns "this command is not tracked" from an error into a
warning with a successful exit in the `stop` and `stop-all` commands, and
reports that there is nothing to stop instead of claiming that all commands
were stopped. The library and the public `api` package keep their contract:
only the CLI changes its exit status.

## Technical Context

**Language/Version**: Go 1.27.5 (the version declared in `go.mod`; the linter
runs with `run.go: "1.27"`)

**Primary Dependencies**: `gopkg.in/yaml.v3`, `github.com/mattn/go-shellwords`,
`golang.org/x/sys` — the three approved modules of `go.mod`. The feature adds
none (FR-011).

**Storage**: one JSON file next to the configuration file
(`<config-path>.pids.json`); no database, no cache

**Testing**: Go standard `testing` with the race detector, table-driven tests
named `Test<Function>_<Scenario>`, `t.TempDir()` for filesystem isolation, no
third-party assertion library

**Target Platform**: Linux, macOS and Windows on amd64 and arm64. The change
is in shared, platform-independent code; no build-tagged file is added or
modified.

**Project Type**: CLI, plus the public `api` library package

**Performance Goals**: the store is read once per invocation and written once
per recorded process, exactly as today. The extra work per read is one JSON
pass over the entries of a file that holds one entry per command; no new
latency budget applies.

**Constraints**: standard library only (FR-011); the public `api` surface, the
CLI flags and the YAML schema are unchanged (FR-012); the tracking file is
written atomically with restrictive permissions; all messages are in English
and go through the structured logger

**Scale/Scope**: one entry per command of a configuration, one tracking file
per configuration; the change is local to the tracking store and to the two
stop commands

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Gate applied | Result |
|---|---|---|
| I. Modular Architecture | The fix stays in `internal/launcher` (the tracking store) and `cmd/launch-maestro-cli` (the reporting). `api/` is not touched. | PASS |
| II. English-Only Artifacts | Every new message and comment is English. | PASS |
| III. Test-First Development and Coverage Gates | Regression tests in the same package as the code, named `Test<Function>_<Scenario>`, passing under `-race`, using `t.TempDir()` and the standard library only. | PASS |
| IV. Automated Quality Gates | `make fmt && make vet && make test && make lint` must pass; `.golangci.yml` is unchanged, so the enabled linter set and the thresholds stay as they are. | PASS |
| V. Dependency Injection and Explicit State | The warning travels through the injected `*slog.Logger`; no package-level mutable state is added; errors are wrapped with `%w`; the fix removes a panic instead of adding one. | PASS |
| VI. Cross-Platform Portability | Only shared files change; `make cross-build` must still succeed for linux, darwin and windows. | PASS |
| VII. Structured Observability | The warning is a structured log record with the path of the affected file and the names of the dropped entries; no `fmt.Println` is added to a production path; no environment value is logged. | PASS |
| VIII. Public API Stability and Semantic Versioning | The `api` package, the CLI flags and the YAML schema are unchanged. The exit status of `stop` and `stop-all` changes, which is a user-facing behavior change and must be stated in the README and in the release notes of the next release. | PASS, with required documentation actions |

**Required actions before the change is merged**:

1. `README.md` — document the new reporting of `stop` and `stop-all`, and the
   rules for an unusable tracking file.
2. `.agents/process-management.md` — document the PIDStore behavior for an
   unusable file and the reporting of the stop commands.
3. `.agents/to-do/BUGS.md` — remove the BUG-1 section once the fix and its
   regression test are in place; the other sections stay untouched.
4. The release notes of the next release mention the changed exit status.

**Complexity Tracking**: no violations were identified, so no entry is needed.
The change adds no package, no dependency and no abstraction beyond the two
small additions that the reporting requires.

## Project Structure

### Documentation (this feature)

```text
specs/001-fix-pid-null-panic/
├── plan.md              # This file (/speckit.plan command output)
├── research.md          # Phase 0 output (/speckit.plan command)
├── data-model.md        # Phase 1 output (/speckit.plan command)
├── quickstart.md        # Phase 1 output (/speckit.plan command)
├── contracts/           # Phase 1 output (/speckit.plan command)
│   ├── cli-commands.md
│   └── pid-file-format.md
├── checklists/
│   └── requirements.md  # Specification quality checklist
└── tasks.md             # Phase 2 output (/speckit.tasks command - NOT created by /speckit.plan)
```

### Source Code (repository root)

```text
internal/launcher/
├── pidstore.go        # changed: decode through raw JSON values, warn about an unusable file
├── launcher.go        # changed: TrackedProcesses(), the tracked set the CLI reports on
├── pidstore_test.go   # changed: regression tests for the null file, the null entry, the repair
└── launcher_test.go   # changed: the launcher does not refuse to launch with an unusable store

cmd/launch-maestro-cli/
├── main.go            # changed: the reporting and the exit status of stop and stop-all
└── main_test.go       # changed: the exit status and the messages of the stop commands

README.md                       # changed: the new reporting and the tracking file rules
.agents/process-management.md   # changed: the PIDStore behavior
.agents/to-do/BUGS.md           # changed: the BUG-1 section is removed when the work lands
```

**Structure Decision**: single project, unchanged. The feature needs no new
package and no new file: the tracking store already owns the reading of the
file, and the CLI already owns the reporting. The two additions that do not
exist yet — the exported sentinel for an untracked command and the accessor
for the tracked processes — belong to the packages that already own the
corresponding behavior, and `api/` is left alone, so that the public API stays
stable.
