# Quickstart: Validating the Dependency Policy and Size Measurement

Phase 1 output. Runnable validation scenarios proving the feature works end-to-end. No implementation code here — see `tasks.md` after `/speckit.tasks`.

## Prerequisites

- Go toolchain matching `go.mod` (1.27.5).
- Linux development environment (the primary measured platform; the windows/amd64 figure comes from the cross-build, which needs no Windows host).
- Clean working tree on branch `010-dependency-policy`.

## Setup

```bash
git checkout 010-dependency-policy
```

## Scenario 1 — Policy document completeness (FR-001..FR-004, FR-006, FR-008, FR-011, FR-012)

1. Open `.agents/dependency-policy.md`.
2. **Expected**: it contains, as sections: the acceptance criteria from FR-002 (maintained; GPL-3.0-compatible license; no cgo; minimal transitive deps; replaces more code than it adds; no documented-contract changes); the accepted set with the three current libraries and reasons; the rejected set with all six FR-004 candidates, named failing criteria, and revisit conditions; the measurement instructions pointing at `make size`; the recorded baseline (byte counts, date, Go version, flags); the 200 KB budget with manual-enforcement and justification rules; the attribution path (`go tool nm -size`). All in English.

## Scenario 2 — Reproducible measurement (SC-002, FR-005)

1. Run `make size` twice on the unchanged tree.
2. **Expected**: both runs print the same per-platform byte counts for linux/amd64 and windows/amd64 (see [measurement contract](./contracts/measurement-contract.md)).
3. Compare the linux/amd64 count against the baseline recorded in the policy. **Expected**: equal (this feature adds no code, so the baseline is the current reality).

## Scenario 3 — Discoverability (FR-009, SC-005)

1. Open `AGENTS.md`.
2. **Expected**: it links to `.agents/dependency-policy.md` and states that new dependencies are permitted only per that policy — one hop to the full document, no stale pointers. (If the REFACTORING.md reference was renamed, verify no stale `.agents/dependencies.md` mention remains.)

## Scenario 4 — Enforcement path walk-through (SC-003, SC-004)

1. Pick any rejected candidate (e.g., `spf13/cobra`) and apply the policy criteria to it.
2. **Expected**: the criteria produce the recorded reject decision and its named reasons; applying the budget rule (200 KB) to cobra's ≈1.3–2 MB estimate shows why a recorded justification would be mandatory — confirming the policy is mechanically applicable.

## Regression gates

```bash
make fmt && make vet && make test && make lint
```

**Expected**: all green (documentation-only change plus Makefile target; `fmt-check` unaffected, `make lint` clean).
