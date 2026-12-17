# Implementation Plan: Reject Any Second YAML Document

**Branch**: `003-fix-empty-second-yaml-document` | **Date**: 2026-12-16 | **Spec**: `specs/003-fix-empty-second-yaml-document/spec.md`

**Input**: Feature specification from `/specs/003-fix-empty-second-yaml-document/spec.md`

## Summary

The tool currently accepts a second YAML document when it holds no commands (e.g. `commands: []`), silently dropping anything after `---`. This contradicts the documented contract ("a file with several YAML documents is rejected"). The fix rejects any second YAML document. Because `yaml.v3` reports a trailing `---` and a `---` followed by a second document with the same signal, the tolerated trailing separator is identified in the raw file text (a final `---` line with nothing after it), and the remaining bytes are decoded; more than one document is an error. The change touches `unmarshalConfig` and the error path in `Load`/`LoadRaw`, plus a regression test covering the empty second document while preserving the existing trailing-separator acceptance test.

## Technical Context

**Language/Version**: Go 1.27.5 (declared in go.mod)

**Primary Dependencies**: `gopkg.in/yaml.v3` (YAML parsing, already the only YAML dependency)

**Storage**: files (YAML configuration read from disk; no database)

**Testing**: Go standard library testing (`go test`, `go test -race`); no assertion/mocking frameworks per constitution

**Target Platform**: linux, darwin, windows (amd64/arm64, CGO_ENABLED=0)

**Project Type**: CLI

**Performance Goals**: N/A — a config-loading validation change with no runtime performance impact

**Constraints**: Change confined to `internal/config` (`unmarshalConfig` and the error path in `Load`/`LoadRaw`); no new runtime dependency; no change to YAML schema, CLI flags, or public API; error messages in English

**Scale/Scope**: Single bug fix, one function, one regression test

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Gate | Status | Rationale |
|-----------|------|--------|-----------|
| I. Modular Architecture | Change confined to `internal/config`; no cross-package reach | PASS | `unmarshalConfig` lives in `internal/config`; fix does not touch launcher/logger/cmd |
| II. English-Only Artifacts | Error message in English | PASS | `errMultipleYAMLDocuments` message already English; no user-visible text added |
| III. Test-First Development | Regression test added under race detector | FAIL | No task adds a test for an *empty* second document; only `commands: []` is planned. T003 adds the table-driven cases and T011 runs the module-wide suite under the race detector. |
| IV. Automated Quality Gates | `make fmt && make vet && make test && make lint` | FAIL | T011 runs the four mandated make targets; T012 checks the `config` ≥ 90% coverage floor. The previous task set ran only `go test -race ./internal/config/...`, `gofmt -l internal/config/`, and `go vet ./internal/config/...`, which is narrower than the mandated gate. |
| V. Dependency Injection | No package-level mutable state added | PASS | Pure function change; no globals |
| VI. Cross-Platform Portability | Pure stdlib + yaml.v3; no platform syscalls | PASS | No build-tagged changes needed |
| VII. Structured Observability | No logging added/changed | PASS | Error returned via existing path; no new log lines |
| VIII. Public API Stability | No schema, flag, or exported API change | PASS | Internal function only; user-facing contract unchanged (tightened, not altered) |

All gates pass. No violations → Complexity Tracking table not needed.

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
├── config.go            # unmarshalConfig fixed to reject any second document
└── config_test.go       # New regression test: empty second document rejected
```

**Structure Decision**: Single Go project (DEFAULT option). The source tree is the existing repository layout under `internal/config/`. No new directories, packages, or project splits are introduced because the change is confined to one existing function in one existing package.

## Complexity Tracking

Not applicable — no Constitution Check violations to justify.

---

## Phase 0: Outline & Research

No unknowns (no `[NEEDS CLARIFICATION]` markers remain in the spec). Consolidated decision below.

**research.md**

- Decision: Reject any second YAML document. The tolerated trailing separator is identified in the raw file text — a final line that is exactly `---` (optionally followed by spaces or tabs) with nothing after it — and removed before decoding. If the remainder still ends with a `---` separator line, the file holds more than one document and is rejected. Otherwise the remainder is decoded and more than one document is an error. Any document after the first is decoded into `yaml.Node`, so that an unknown field in a second document cannot mask the multiple-documents error.
- Rationale: Brings the code into alignment with the README (`specs/.../spec.md` FR-001..FR-006) and the bug tracker's recommended fix; preserves the existing trailing-separator acceptance (`TestLoad_AcceptsTrailingDocumentSeparator`); minimal change confined to `internal/config`. The raw-text step is required because a YAML parser reports a trailing `---` and a `---` followed by a second document with the same signal — document counting alone cannot distinguish them.
- Alternatives considered: (a) Align README with lenient code — rejected because it weakens the documented contract and silently drops operator-intended configuration; (b) reject only non-empty second documents — rejected because this is the current buggy behavior being fixed.

## Phase 1: Design & Contracts

### data-model.md

**Entity: Configuration file**
- A YAML file read from disk describing commands to launch.
- Must contain exactly one YAML document; documents are separated by `---`.

**Entity: YAML document**
- A single YAML document block within the file.
- First document is parsed into `Config`; any subsequent document triggers rejection.

**Entity: Multiple-documents error**
- The operator-visible error returned when the file contains more than one YAML document.
- Names the absolute path of the loaded file, added by the loader when it wraps `errMultipleYAMLDocuments`.

**Validation rules (from requirements)**
- FR-001/FR-005: Any second document (empty, whitespace-only, comments-only, `commands: []`, or command-carrying) → rejected.
- FR-004: Final line is exactly `---` with nothing after it → accepted as one document.
- FR-006: Two command-carrying documents → rejected (pre-existing behavior preserved).
- FR-010: Single valid document → parsed/started exactly as before.
- FR-011: The rejection names the absolute path of the loaded file.

**State transitions**: None — this is a stateless validation function (`unmarshalConfig(data []byte) (*Config, error)`): identify the tolerated trailing separator in the raw bytes, decode the first document, then decode any further document; more than one document is an error.

### contracts/

Not applicable. This is a CLI tool whose user-facing contract (YAML schema, CLI flags, exit codes) is unchanged by the fix — only tightened validation within an already-rejected category. There are no external interfaces (public API, HTTP endpoints, grammars, UI contracts) to document. The `api/` package is not affected.

### quickstart.md

**Prerequisites**: Go toolchain 1.27+, the repository checked out.

**Setup**: None beyond `go build ./...` / `go test ./...`.

**Validation scenarios**:

1. **Empty second document is rejected**
   - Command: create a temp YAML file with one command document, then `---`, then `commands: []`; run `go run ./cmd/launch-maestro-cli validate <file>` (or `Load` via test).
   - Expected: exit non-zero; error states multiple YAML documents are not supported and names the file; no command started.

2. **Whitespace-only second document is rejected**
   - Command: same as above but second document contains only spaces/newlines.
   - Expected: exit non-zero with multiple-documents error.

3. **Trailing separator accepted**
   - Command: one command document followed by a final `---` line and EOF.
   - Expected: exit zero; the single command is loaded/started.

4. **Two command-carrying documents rejected**
   - Command: two documents each with `commands:` entries.
   - Expected: exit non-zero with multiple-documents error (pre-existing behavior).

5. **Single valid document unaffected**
   - Command: one document with one or more commands.
   - Expected: exit zero; commands loaded/started exactly as before the fix.

6. **Two trailing separators rejected**
   - Command: one command document followed by `---` and a second `---`.
   - Expected: exit non-zero with multiple-documents error.

Run the full suite: `make fmt && make vet && make test && make lint`

---

## Mandatory Post-Execution Hooks

`.specify/extensions.yml` does not exist → no `hooks.after_plan` hooks to dispatch.

## Completion Report

- **Branch**: `003-fix-empty-second-yaml-document`
- **IMPL_PLAN path**: `specs/003-fix-empty-second-yaml-document/plan.md`
- **Generated artifacts**: `research.md`, `data-model.md`, `quickstart.md` (Phase 1 design); `contracts/` not applicable

**Next suggested command**: `/speckit.tasks` to generate the dependency-ordered implementation task list (writing the `unmarshalConfig` fix and the regression test).
