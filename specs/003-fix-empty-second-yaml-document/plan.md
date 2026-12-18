# Implementation Plan: Reject Any Second YAML Document

**Branch**: `003-fix-empty-second-yaml-document` | **Date**: 2026-12-16 | **Spec**: `specs/003-fix-empty-second-yaml-document/spec.md`

**Input**: Feature specification from `/specs/003-fix-empty-second-yaml-document/spec.md`

## Summary

The tool currently accepts a second YAML document when it holds no commands (e.g. `commands: []`), silently dropping anything after `---`. This contradicts the documented contract ("a file with several YAML documents is rejected"). The fix rejects any second YAML document. Because `yaml.v3` reports a trailing `---` and a `---` followed by a second document with the same signal, document separators are identified in the raw file text (a `---` line at column 0; only a `---` line that is the last line of the file is tolerated), and the file is decoded document by document; more than one document is an error. The change touches `unmarshalConfig` and the error path in `Load`/`LoadRaw`, plus a regression test covering the empty second document while preserving the existing trailing-separator acceptance test.

## Technical Context

**Language/Version**: Go 1.27.5 (declared in go.mod)

**Primary Dependencies**: `gopkg.in/yaml.v3` (YAML parsing, already the only YAML dependency)

**Storage**: files (YAML configuration read from disk; no database)

**Testing**: Go standard library testing (`go test`, `go test -race`); no assertion/mocking frameworks per constitution

**Target Platform**: linux, darwin, windows (amd64/arm64, CGO_ENABLED=0)

**Project Type**: CLI

**Performance Goals**: N/A — a config-loading validation change with no runtime performance impact

**Constraints**: Change confined to `internal/config` (`unmarshalConfig` and the error path in `Load`/`LoadRaw`); no new runtime dependency; no change to YAML schema, CLI flags, or public API; error messages in English

**Scale/Scope**: Single bug fix, two functions (`unmarshalConfig` and the error path in `Load`/`LoadRaw`), one table-driven regression test

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Gate | Status | Rationale |
|-----------|------|--------|-----------|
| I. Modular Architecture | Change confined to `internal/config`; no cross-package reach | PASS | `unmarshalConfig` lives in `internal/config`; fix does not touch launcher/logger/cmd |
| II. English-Only Artifacts | Error message in English | PASS | `errMultipleYAMLDocuments` message is already English; T005 adds the absolute path to the same message, which is path data, not prose |
| III. Test-First Development | Regression test added; suite runs under the race detector | PASS | T003 adds the table-driven `TestLoad_RejectsSecondDocument` (empty, whitespace-only, comments-only, `commands: []`, unrelated mapping, two separators); T011 runs `make test`, which executes `go test -v -race -coverprofile=coverage.out ./...` |
| IV. Automated Quality Gates | `make fmt && make vet && make test && make lint` | PASS | T011 runs the four mandated make targets; T012 checks the `config` ≥ 90% coverage floor |
| V. Dependency Injection | No package-level mutable state added | PASS | Pure function change; no globals |
| VI. Cross-Platform Portability | Pure stdlib + yaml.v3; no platform syscalls | PASS | No build-tagged changes needed |
| VII. Structured Observability | No logging added/changed | PASS | Error returned via existing path; no new log lines |
| VIII. Public API Stability | No schema, flag, or exported API change | PASS | Internal function only; user-facing contract unchanged (tightened, not altered) |

All gates pass. No violations → Complexity Tracking table not needed.

| Workflow requirement | Gate | Status | Rationale |
|----------------------|------|--------|-----------|
| Documentation consistency | `README.md` updated in the same change | PASS | T013 clarifies that a second document is rejected even when it is empty; the README already states that a file with several YAML documents is rejected and that a final `---` line is tolerated. No `AGENTS.md` or `.agents/*.md` file documents the multi-document rule, so none needs an update. |
| CI pipeline | `test`, `lint`, `vuln`, `cross-build` jobs | PASS | T014 opens the pull request; the four jobs are defined in `.github/workflows/ci.yml` and run on every pull request. |

## Project Structure

### Documentation (this feature)

```text
specs/003-fix-empty-second-yaml-document/
├── plan.md              # This file (/speckit.plan command output)
├── research.md          # Phase 0 output (/speckit.plan command)
├── data-model.md        # Phase 1 output (/speckit.plan command)
├── quickstart.md        # Phase 1 output (/speckit.plan command)
├── contracts/           # Phase 1 output — not applicable (see below)
└── tasks.md             # Phase 2 output (/speckit.tasks command - NOT created by /speckit.plan)
```

### Source Code (repository root)

```text
internal/config/
├── config.go            # unmarshalConfig rejects any second document; Load/LoadRaw add the file path to the error
└── config_test.go       # New regression test: second document rejected, single document accepted
```

**Structure Decision**: Single Go project (DEFAULT option). The source tree is the existing repository layout under `internal/config/`. No new directories, packages, or project splits are introduced because the change is confined to one existing function in one existing package.

## Complexity Tracking

Not applicable — no Constitution Check violations to justify.

---

## Phase 0: Outline & Research

No unknowns (no `[NEEDS CLARIFICATION]` markers remain in the spec). Consolidated decision below.

**research.md**

- Decision: Reject any second YAML document. Document separators are identified in the raw file text: a line that consists of `---` at column 0 (optionally followed by spaces or tabs) is a separator, an indented `---` inside a block scalar is content, and a separator that opens the file starts the first document. Exactly one separator is tolerated — one that is the last line of the file, with only its line terminator after it. Any separator followed by further content (including a blank line or a comment-only line) means a second document and is rejected. The file is then decoded document by document, and any document after the first is decoded into `yaml.Node`, so that an unknown field in a second document cannot mask the multiple-documents error.
- Rationale: Brings the code into alignment with the README (`specs/.../spec.md` FR-001..FR-006) and the bug tracker's recommended fix; preserves the existing trailing-separator acceptance (`TestLoad_AcceptsTrailingDocumentSeparator`); minimal change confined to `internal/config`. The raw-text step is required because a YAML parser reports a trailing `---` and a `---` followed by a second document with the same signal — document counting alone cannot distinguish them.
- Alternatives considered: (a) Align README with lenient code — rejected because it weakens the documented contract and silently drops operator-intended configuration; (b) reject only non-empty second documents — rejected because this is the current buggy behavior being fixed.

## Phase 1: Design & Contracts

### data-model.md

The canonical data model lives in `data-model.md`; this plan does not restate it. It defines the entities *Configuration file*, *YAML document*, *Second document*, and *Multiple-documents error*, the validation rules of FR-001, FR-002, FR-004, FR-005, FR-006, FR-010, and FR-011, and the stateless state transition of `unmarshalConfig(data []byte) (*Config, error)`.

The rule that decides the accept/reject split is the separator rule of the specification: a `---` line at column 0 separates documents, an indented `---` inside a block scalar is content, a separator that opens the file starts the first document, and only a separator that is the last line of the file (with nothing after it) is tolerated.

### contracts/

Not applicable. This is a CLI tool whose user-facing contract (YAML schema, CLI flags, exit codes) is unchanged by the fix — only tightened validation within an already-rejected category. There are no external interfaces (public API, HTTP endpoints, grammars, UI contracts) to document. The `api/` package is not affected.

### quickstart.md

**Prerequisites**: Go toolchain 1.27+, the repository checked out.

**Setup**: None beyond `go build ./...` / `go test ./...`.

**Validation scenarios**:

1. **Empty second document is rejected**
   - Command: create a temp YAML file with one command document, then `---`, then `commands: []`; run `go run ./cmd/launch-maestro-cli validate --config <file>` (or `Load` via test).
   - Expected: exit non-zero; error states multiple YAML documents are not supported and names the file.

2. **Whitespace-only second document is rejected**
   - Command: same as above but second document contains only spaces/newlines.
   - Expected: exit non-zero with multiple-documents error.

3. **Trailing separator accepted**
   - Command: one command document followed by a final `---` line and EOF.
   - Expected: exit zero; the single command is loaded.

4. **Two command-carrying documents rejected**
   - Command: two documents each with `commands:` entries.
   - Expected: exit non-zero with multiple-documents error (pre-existing behavior).

5. **Single valid document unaffected**
   - Command: one document with one or more commands.
   - Expected: exit zero; commands loaded/started exactly as before the fix.

6. **Two trailing separators rejected**
   - Command: one command document followed by `---` and a second `---`.
   - Expected: exit non-zero with multiple-documents error.

7. **No command is started on a rejected file**
   - Command: create a temp YAML file whose first document launches a command with an observable side effect (for example `touch <marker>`), then `---`, then `commands: []`; run `go run ./cmd/launch-maestro-cli --config <file>`.
   - Expected: exit non-zero; the error names the file; the marker file does not exist.

Run the full suite: `make fmt && make vet && make test && make lint`

---

## Mandatory Post-Execution Hooks

`.specify/extensions.yml` does not exist → no `hooks.after_plan` hooks to dispatch.

## Completion Report

- **Branch**: `003-fix-empty-second-yaml-document`
- **IMPL_PLAN path**: `specs/003-fix-empty-second-yaml-document/plan.md`
- **Generated artifacts**: `research.md`, `data-model.md`, `quickstart.md` (Phase 1 design); `contracts/` not applicable

**Next suggested command**: `/speckit.tasks` to generate the dependency-ordered implementation task list (writing the `unmarshalConfig` fix and the regression test).
