# Implementation Plan: Agent-Facing Documentation Refresh & Repository Hygiene (REF-14)

**Branch**: `015-agent-docs-hygiene` | **Date**: 2027-01-02 | **Spec**: [spec.md](./spec.md)

## Summary

Documentation-only hygiene pass (REF-14, last in the REFACTORING sequence): audit every technical claim in AGENTS.md and `.agents/*.md` against the post-fix codebase and correct mismatches (lock model, unified termination protocol, per-run state, duration parsing, env expansion, shell behavior, defaults); delete the historical review artifact `analysis-report.md` from the root (git history is the retrieval path); document that `.opencode/commands/` and `.qwen/commands/` are generated mirrors of a single source; add a module map (`.agents/module-map.md`, linked from AGENTS.md) and a single platform capability matrix (`.agents/platform-matrix.md`, linked from README); and link `.agents/dependency-policy.md` from AGENTS.md. No production code or CLI behavior changes; `make lint`/`make fmt-check` stay green.

## Technical Context

**Language/Version**: Go 1.27.5 (as declared in `go.mod`)

**Primary Dependencies**: `gopkg.in/yaml.v3`, `github.com/mattn/go-shellwords`, `golang.org/x/sys` (fixed approved set; no new dependencies needed — this feature touches Markdown only)

**Storage**: N/A (filesystem text documents)

**Testing**: Verification is content-based, not unit-test-based: claim-by-claim audit recorded in `specs/015-agent-docs-hygiene/audit.md`; `make lint` and `make fmt-check` must stay green (FR-009, SC-005). Existing `go test -race ./...` suite must remain untouched and passing since no code changes land.

**Target Platform**: N/A (cross-platform Go CLI; docs describe linux/darwin/windows behavior via build-tagged files)

**Project Type**: CLI tool with a public Go API package

**Performance Goals**: N/A

**Constraints**: FR-008 — MUST NOT change CLI behavior or production code; only docs, deletions, and hygiene edits. All documentation in English (Constitution II).

**Scale/Scope**: ~8 `.agents/*.md` files + AGENTS.md + README.md to audit; 2 new docs (`module-map.md`, `platform-matrix.md`); 1 root deletion (`analysis-report.md`); broken-reference repair across docs/specs.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Modular Architecture | PASS | No code moves; the module map documents the existing five-package layout + `api/` without altering it. |
| II. English-Only Artifacts | PASS | All edited/new docs are English. |
| III. Test-First Development & Coverage | N/A | No behavior change (FR-008); no new tests required. Coverage gates unaffected because no source changes. |
| IV. Automated Quality Gates | PASS | `make lint`/`make fmt-check` must remain green (FR-009, SC-005); Markdown edits do not affect Go linting. |
| V. Dependency Injection & Explicit State | N/A | No runtime code touched. |
| VI. Cross-Platform Portability | PASS | Platform matrix *documents* build-tagged behavior; no build files change. |
| VII. Structured Observability | N/A | No logging code touched. |
| VIII. Public API Stability & SemVer | PASS | No API/flag/schema change; defaults `detach: true`, `shell: false` stay documented as-is. |
| Tech Constraints & Security | PASS | No new dependencies, no secrets touched. |
| Development Workflow ("Documentation MUST be updated in the same change whenever behavior changes") | PASS | This change IS the documentation update. |

No violations → no Complexity Tracking entries needed.

## Project Structure

### Documentation (this feature)

```text
specs/015-agent-docs-hygiene/
├── plan.md              # This file
├── research.md         # Phase 0 output (audit findings, mirror source, drift)
├── data-model.md       # Phase 1 output (doc-structure entities)
├── quickstart.md        # Phase 1 output (validation scenarios)
├── contracts/           # Phase 1 output (doc contracts: links & file inventory)
└── audit.md             # Claim-by-claim audit deliverable (produced during implementation, SC-001)
```

### Source Code (repository root)

```text
# Documentation surface touched (no .go files change)
AGENTS.md                       # corrected claims; links module-map.md + dependency-policy.md
README.md                       # links .agents/platform-matrix.md
.agents/
├── module-map.md               # NEW: package → responsibility → key files
├── platform-matrix.md          # NEW: single per-OS capability matrix
├── dependency-policy.md        # existing (REF-18); linked from AGENTS.md
├── api-package.md              # audited/corrected
├── contributing.md             # audited/corrected
├── development-setup.md        # audited/corrected
├── linting-config.md           # audited/corrected
├── process-management.md       # audited/corrected (lock model, termination, per-run state)
├── quick-reference.md          # audited/corrected (durations, env, shell, defaults)
├── testing-standards.md        # audited/corrected
└── to-do/                      # exactly BUGS.md, FEATURES.md, REFACTORING.md
analysis-report.md              # DELETED from root (git history retains)
.opencode/commands/ + .qwen/commands/   # documented as generated mirrors (not hand-edited)
```

**Structure Decision**: Single-project Go layout unchanged; this feature's "source" is the documentation tree itself. Deliverables are corrections to existing docs plus two new orientation artifacts and one deletion.

## Complexity Tracking

> No Constitution Check violations — nothing to justify.
