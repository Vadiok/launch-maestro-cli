# Quickstart: Validating the Documentation Refresh (REF-14)

*Phase 1 output. Runnable validation scenarios proving the feature end-to-end. No implementation code; run from the repository root on branch `015-agent-docs-hygiene` after implementation.*

## Prerequisites

- Go toolchain matching `go.mod` (1.27.5), `make`, `golangci-lint` v2.15.0 (see `.agents/development-setup.md`).
- A clean checkout of the implementation branch.

## Scenario 1 — Root contains only live artifacts (FR-001, SC-002)

```bash
test ! -e analysis-report.md && test ! -e remediation-suggestions.md && echo OK
ls .agents/to-do/
```

**Expected**: `OK` printed; `.agents/to-do/` lists exactly `BUGS.md`, `FEATURES.md`, `REFACTORING.md` (a `.gitkeep` is acceptable infrastructure). Retrieval check: `git log --oneline -- analysis-report.md` shows the file's history.

## Scenario 2 — Generated mirrors documented (FR-003)

```bash
grep -rl "generated mirrors" AGENTS.md .agents/*.md
grep -rn "qwen.manifest.json" AGENTS.md .agents/*.md
```

**Expected**: At least AGENTS.md (or a linked `.agents/*` guide) states that `.opencode/commands/` and `.qwen/commands/` are generated mirrors, not hand-edited, with the manifests named as the record of truth.

## Scenario 3 — Orientation artifacts exist and are linked (FR-005, FR-006, SC-003, SC-004)

```bash
test -f .agents/module-map.md && test -f .agents/platform-matrix.md
grep -n "module-map" AGENTS.md
grep -n "platform-matrix" README.md
# module map covers every package:
grep -c "^| \`" .agents/module-map.md   # one row per package; expect 7 rows
grep -rn "platform-matrix\|per-OS table" README.md | head
```

**Expected**: Both files exist; AGENTS.md links `module-map.md`; README links `platform-matrix.md`. The module map lists every package from `go list ./...` (compare row count to `go list ./... | wc -l`). No second platform matrix exists: `grep -rln "capability matrix" --include="*.md" .` finds it only in the new file and links to it.

## Scenario 4 — Claim audit recorded and contradictions fixed (FR-004, SC-001)

```bash
test -f specs/015-agent-docs-hygiene/audit.md
grep -n "race" .agents/development-setup.md .agents/testing-standards.md   # race-detector claims must now match Makefile
grep -n "GoReleaser" .agents/development-setup.md                          # must be gone/corrected
```

**Expected**: `audit.md` exists with per-claim verdicts citing file:line evidence. Spot-check the four corrected claim groups (see [research.md](./research.md) R1): `make test` no longer described as race-enabled; project-structure tree includes `internal/testutil/`, `REFACTORING.md`, `terminate.go`; no GoReleaser mention; coverage floors described as targets, not enforced gates.

## Scenario 5 — No code changes; quality gates green (FR-008, FR-009, SC-005)

```bash
git diff --name-only main...HEAD | grep -v '\.md$' ; echo "exit=$?"   # expect no non-Markdown files (exit=1 from grep)
make fmt-check && make lint
go build ./...
```

**Expected**: The diff list contains only `*.md` files (plus the deleted `analysis-report.md`). `make fmt-check` and `make lint` exit 0. `go build ./...` succeeds (sanity: docs did not break anything).

## Scenario 6 — No broken links from the deletion

```bash
grep -rn "analysis-report.md\|remediation-suggestions.md" --include="*.md" . \
  | grep -v "^./specs/015-agent-docs-hygiene/" | grep -v "REFACTORING.md.*git history"
```

**Expected**: No live references remain outside `specs/015-agent-docs-hygiene/` (intentional documentation of the deletion) and the past-tense note in `.agents/to-do/REFACTORING.md`.
