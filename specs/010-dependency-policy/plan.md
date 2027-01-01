# Implementation Plan: Dependency Policy and Binary-Size Budget

**Branch**: `010-dependency-policy` | **Date**: 2027-01-01 | **Spec**: [spec.md](./spec.md)

## Summary

Create the written dependency policy at `.agents/dependency-policy.md` (acceptance criteria, accepted set, rejected set with reasons, measurement instructions, recorded baseline, 200 KB phase budget), add a reproducible `make size` Makefile target that measures the production binary for linux/amd64 and windows/amd64, and cross-link the policy from `AGENTS.md` so no dependency change can land before the policy exists (REF-18).

## Technical Context

**Language/Version**: Go 1.27.5 (as declared in `go.mod`)

**Primary Dependencies**: None added. Existing approved set: `gopkg.in/yaml.v3`, `github.com/mattn/go-shellwords`, `golang.org/x/sys` (see `.specify/memory/constitution.md`, Technical Constraints).

**Storage**: N/A (documentation + Makefile target)

**Testing**: `go test -race ./...` (standard library only); this feature adds no Go code, so no new tests — validation is via `make size` reproducibility and document review against the spec checklist.

**Target Platform**: Linux (primary development), Windows amd64 (measured cross-build target); full cross-build matrix: linux/darwin/windows on amd64/arm64.

**Project Type**: Go CLI tool (this feature: documentation + build tooling)

**Performance Goals**: N/A. Size budget: 200 KB (0.2 MB) total for the accepted set of planned library migrations (REF-15/16/17).

**Constraints**: Production build flags `-trimpath -ldflags "-s -w"` (identical to the existing `build`/`cross-build` targets); `CGO_ENABLED=0`; uncompressed byte counts; no new runtime or test dependencies; all artifacts in English.

**Scale/Scope**: One policy document, one Makefile target, one cross-link in `AGENTS.md`, optionally a README pointer.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Modular Architecture | Pass | No Go code added; Makefile change only touches build tooling. |
| II. English-Only Artifacts | Pass | FR-012 mandates the policy and all recorded reasons in English. |
| III. Test-First Development | Pass (N/A) | Documentation feature; no behavior change, no new tests required. `make size` reproducibility is validated manually per SC-002. |
| IV. Automated Quality Gates | Pass | `make size` follows existing Makefile conventions; `make fmt && make vet && make test && make lint` remain green (unaffected). |
| V. Dependency Injection / Explicit State | Pass (N/A) | No runtime code. |
| VI. Cross-Platform Portability | Pass | Measurement covers linux/amd64 and windows/amd64; other matrix platforms unaffected. |
| VII. Structured Observability | Pass (N/A) | No logging changes. |
| VIII. Public API Stability | Pass (N/A) | No API, CLI flag, or YAML schema change. |
| Technical Constraints: approved deps | Pass | Feature adds zero dependencies. |
| Technical Constraints: secrets | Pass (N/A) | No config changes. |

**Gate result: PASS** — no violations, no Complexity Tracking entries needed.

## Project Structure

### Documentation (this feature)

```text
specs/010-dependency-policy/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output (measurement contract)
└── tasks.md             # Phase 2 output (/speckit.tasks)
```

### Source Code (repository root)

```text
.agents/
├── dependency-policy.md   # NEW: the dependency policy (criteria, sets, baseline, budget)
└── ...                    # existing agent docs (unchanged)

AGENTS.md                   # MODIFIED: add cross-link + "new deps only per policy" statement
Makefile                    # MODIFIED: add `size` target (and .PHONY entry)
README.md                   # MODIFIED (optional): pointer to the policy
```

**Structure Decision**: Documentation-only change in the existing `.agents/` directory plus a Makefile target. No new packages, no Go source files. The file name follows the clarified spec (`.agents/dependency-policy.md`), superseding the `.agents/dependencies.md` name suggested in `.agents/to-do/REFACTORING.md` (see [research.md](./research.md) — Decision R2).

## Complexity Tracking

> No Constitution Check violations — table intentionally empty.
