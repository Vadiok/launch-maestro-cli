# Implementation Plan: Project Formatting Standard

**Branch**: `001-formatting-standard` | **Date**: 2026-12-24 | **Spec**: [spec.md](./spec.md)

**Input**: Feature specification from `/specs/001-formatting-standard/spec.md`

## Summary

Make the repository's formatting standard authoritative, enforceable and documented. The
lint configuration already enables `gofumpt`, `goimports` (local prefix
`github.com/vadiok/launch-maestro-cli`) and `gci` in the v2 `formatters:` block, and the tree is
currently formatter-clean (`golangci-lint fmt --diff` → exit 0). The remaining work is: repair the
broken `fmt-check` target (it invokes `golangci-lint run --fast=false`, and `--fast` was removed in
v2, so the target always errors), add an explicit formatting gate to CI, align the documentation
that still claims no formatters are configured, and prove the acceptance criteria with recorded
evidence. No production code, test or dependency changes.

## Technical Context

**Language/Version**: Go 1.27.5 (declared in `go.mod`); `run.go: "1.27"` in `.golangci.yml`

**Primary Dependencies**: `golangci-lint` v2 config schema (`version: "2"`), pinned to `v2.15.0` in
CI; formatters bundled with it (`gofumpt`, `goimports`, `gci`). No new runtime or test dependency.

**Storage**: N/A

**Testing**: Existing Go suite (`go test -race ./...`) must pass unchanged; feature verification is
by command exit codes and diffs (`golangci-lint fmt --diff`, `golangci-lint run`, `git status`).

**Target Platform**: Contributor workstations on Linux/macOS/Windows; CI on `ubuntu-latest`

**Project Type**: Single Go module — CLI (`cmd/launch-maestro-cli`) plus library (`api/`,
`internal/`)

**Performance Goals**: `fmt-check` completes in seconds because it runs formatters only, with no
linters

**Constraints**: Must stay on the golangci-lint v2 schema and pinned `v2.15.0`; must not change the
enabled linter set, thresholds or exclusions; must not alter command execution, config parsing or
logging; documentation in English only

**Scale/Scope**: 44 Go files / ~12.5k lines; 115 tracked files. Changes touch 8 files: `.golangci.yml`
(verification only), `Makefile`, `.github/workflows/ci.yml`, `README.md`, `AGENTS.md`,
`.agents/linting-config.md`, plus existing `.editorconfig` and `.gitattributes` (already compliant).

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Gate | Status |
|-----------|------|--------|
| IV. Automated Quality Gates | `make fmt && make vet && make test && make lint` must pass; `.golangci.yml` stays v2, `run.go` 1.27, `run.tests: true`; `gofumpt` + `goimports` with local prefix enabled; `golangci-lint run` reports no formatter findings; `.editorconfig` + `.gitattributes` with LF | PASS — all already satisfied; this plan repairs `fmt-check` and proves the gate |
| IV. Linter set unchanged | Enabled/disabled linter list and thresholds must not be reduced | PASS — no linter changes; only the `fmt-check` target and CI wiring change |
| III. Test-First Development | New/changed behavior needs tests; coverage floors hold | PASS (N/A) — no behavior changes; the change is build/docs configuration, and the existing suite must pass untouched (FR-012) |
| II. English-Only Artifacts | Docs, comments, messages in English | PASS — new documentation text in English |
| V. Dependency Injection and Explicit State | No new globals/singletons | PASS — N/A |
| VI. Cross-Platform Portability | Platform-specific behavior in build-tagged files; cross-build works | PASS — no source changes; `make fmt`/`fmt-check` are POSIX shell in a Makefile that already requires `make` |
| VII. Structured Observability | Logging only via `internal/logger` | PASS — N/A |
| VIII. Public API Stability | Only `api/` public; no breaking changes | PASS — N/A |
| Governance | Docs updated in the same change when behavior changes | PASS — README, AGENTS.md and `.agents/linting-config.md` updated (FR-013–FR-015) |

No violations, so Complexity Tracking stays empty.

## Project Structure

### Documentation (this feature)

```text
specs/001-formatting-standard/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── checklists/
│   └── requirements.md  # Spec quality checklist
└── tasks.md             # Phase 2 output (/speckit.tasks — not created here)
```

`contracts/` is intentionally omitted: this feature exposes no external interface. Its observable
contracts are Make target names, exit codes and CI job behavior, which are covered by
`data-model.md` and `quickstart.md` instead of a schema document.

### Source Code (repository root)

```text
.golangci.yml                  # v2 formatters block (verify only; no changes expected)
.editorconfig                  # LF, tabs for Go/Makefile, 2 spaces for YAML/JSON/MD (verify only)
.gitattributes                 # * text=auto eol=lf (verify only)
Makefile                       # fmt (unchanged), fmt-check (repair), help text, .PHONY list
.github/workflows/ci.yml       # lint job: add explicit formatting check step
README.md                      # Development section: fmt / fmt-check, authoritative config
AGENTS.md                      # Code Style: formatter names, import grouping, gates
.agents/linting-config.md      # formatters section, remove stale "no formatters" note
internal/**, cmd/**, api/      # Go sources: no semantic edits; reformat commit only if a diff exists
```

**Structure Decision**: Single Go module, flat repository root for tooling configuration. The change
is confined to configuration, build targets, CI wiring and documentation; no package is added,
moved or modified.

## Implementation Phases

### Phase A — Tooling repair (commit 1, part 1)

1. `Makefile`: replace the `fmt-check` recipe (`golangci-lint run --fast=false`, invalid in v2) with
   `golangci-lint fmt --diff`, which exits 1 when any file deviates and 0 when clean. Keep `fmt` as
   `golangci-lint fmt`.
2. `Makefile`: add `fmt` and `fmt-check` to the `.PHONY` line, and fix the stale help text
   ("gofmt + goimports" → formatter-accurate description), listing both targets.
3. Confirm `.golangci.yml` already satisfies FR-001/FR-002 (formatters, local prefix, v2 schema,
   `run.go`, `run.tests`) and leave the linter set untouched.

### Phase B — CI enforcement (commit 1, part 2)

4. `.github/workflows/ci.yml`: in the `lint` job, add a step named for formatting that runs
   `make fmt-check` before the `golangci/golangci-lint-action` step, so an unformatted file fails
   with an attributable message. The action continues to enforce everything else (it already reports
   formatter findings — verified: `internal/config/config.go:15: File is not properly formatted (gci)`).
   *Pending confirmation (clarify Q3): default is the explicit step; the alternative is relying on
   the action alone.*

### Phase C — Documentation (commit 1, part 3)

5. `README.md` Development section: list `make fmt` and `make fmt-check` with accurate descriptions
   and name `.golangci.yml` as authoritative.
6. `AGENTS.md` Code Style: replace "Use `gofmt` and `goimports`" with the actual standard —
   `gofumpt`, `goimports` with the module path as local prefix, `gci` grouping; state that
   `golangci-lint run` and CI fail on formatter findings.
7. `.agents/linting-config.md`: document the `formatters:` block, remove the false claim that no
   formatters section exists, describe `golangci-lint fmt`, `fmt --diff` and how CI reports
   formatting.
8. Normalize only the three documentation files edited here (final newline / trailing whitespace) per
   clarify Q2 = C.

### Phase D — Reformat commit and verification (commit 2)

9. Run `golangci-lint fmt`; if it produces a diff, commit only those Go changes as the separate
   reformat commit. If it produces no diff (current state), record the existing history commit
   `34b8bca "Auto formatter"` as the reformat commit in the PR description instead of creating an
   empty commit.
10. Verify: `make fmt` leaves a clean tree; `make fmt-check` exits 0 on the clean tree; a probe file
    with a formatting-only deviation makes `make fmt-check` and `golangci-lint run` exit non-zero;
    `go test -race ./...` passes with no test-file changes; `make lint` reports 0 issues.

## Risks & Mitigations

| Risk | Mitigation |
|------|-----------|
| `fmt-check` semantics regress into a full lint run again | FR-004 fixes formatting-only behavior; quickstart scenario 2 asserts attribution to the formatter |
| Local golangci-lint (2.16.0) drifts from CI's pinned 2.15.0, so `fmt --diff` output differs | Verify the acceptance probes with the pinned version (`go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 fmt --diff`) before pushing |
| `gci` and `goimports` disagree, producing non-idempotent formatting | `fmt --diff` on a clean tree is the idempotence probe; the tree currently returns exit 0 |
| Documentation drifts again (the current stale claim proves it happens) | FR-015/SC-006 require a contradiction review of all three docs in the same change |
| Bulk normalization of untouched docs bloats the diff | Clarify Q2 = C restricts normalization to files this change edits |

## Complexity Tracking

No constitution violations, so this section is intentionally empty.
