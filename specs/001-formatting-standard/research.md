# Phase 0 Research: Project Formatting Standard

All unknowns from the plan's Technical Context are resolved below with measured evidence from this
repository. No `NEEDS CLARIFICATION` markers remain.

## R1. How the formatting check target is implemented

**Decision**: `fmt-check` runs `golangci-lint fmt --diff`.

**Rationale**: Measured on the current tree — exit 0 with no output; with a formatting-only
deviation (blank line removed between the standard-library and third-party import groups in
`internal/config/config.go`) it prints a unified diff and exits 1. It reads the same
`formatters:` block as `make fmt`, so the check and the fixer can never disagree, and it runs no
linters, which keeps it fast enough for a pre-commit habit (FR-004).

**Alternatives considered**:
- `golangci-lint run --fast=false` (the current recipe): rejected — `--fast` was removed in
  golangci-lint v2, so the target fails with `Error: unknown flag: --fast` on every invocation, even
  on a clean tree.
- `golangci-lint run`: rejected as the check — it also reports non-formatting findings (`forbidigo`,
  `unused` in the probe), so a failure cannot be attributed to formatting (FR-004, SC-001).
- `golangci-lint fmt && git diff --exit-code`: rejected — it mutates the working tree before failing,
  which is unsafe for a check target.
- Direct `gofumpt -l` / `goimports -l`: rejected — bypasses the authoritative configuration and can
  disagree with the pinned linter version.

## R2. How CI fails on unformatted code

**Decision**: Add an explicit `make fmt-check` step to the existing `lint` job, before the
`golangci/golangci-lint-action@v9` step.

**Rationale**: `golangci-lint run` does already report formatter findings and exit non-zero —
verified by introducing an import-grouping deviation, which produced
`internal/config/config.go:15:1: File is not properly formatted (gci)` and exit 1. The explicit step
is still preferred because it names formatting as the cause and fails in seconds, while the action
continues to enforce the remaining linters (FR-006, SC-001).

**Alternatives considered**:
- Rely on the lint action alone: rejected as the primary gate — the failure is buried among other
  findings, so reviewers cannot tell a formatting regression from a lint regression.
- A separate CI job: rejected — extra runner minutes for a check that finishes in seconds and shares
  the same toolchain setup.

**Status**: The corresponding clarification question (Q3) was not answered by the user before
planning; this decision follows the recommendation and is flagged for confirmation. Switching to
"rely on the lint action" would remove one CI step and change no other artifact.

## R3. Formatter set and import grouping

**Decision**: Keep `gofumpt` (with `group-params` and `clothe-returns` extras), `goimports` with
`local-prefixes: [github.com/vadiok/launch-maestro-cli]`, and `gci` with
`standard → default → prefix(github.com/vadiok/launch-maestro-cli)` and `custom-order: true`.

**Rationale**: The constitution mandates the first two; `gci` is retained because it is already
configured, the tree is clean under it, and it is the linter that actually reports cross-group
ordering violations (observed in the R2 probe). Removing it would create churn with no acceptance
benefit. The three formatters are demonstrably consistent: `fmt --diff` is empty, and repeated runs
produce no change (idempotence probe).

**Alternatives considered**:
- Drop `gci` to match the constitution's two named formatters exactly: rejected — it would remove the
  strongest grouping guarantee and force a config change with no functional gain.
- Replace `goimports` with `gci`: rejected — the constitution requires `goimports` with the local
  prefix.

## R4. Editor rules, line endings and normalization scope

**Decision**: Keep `.editorconfig` (LF, `insert_final_newline`, trim trailing whitespace, tabs for
`*.go` and Makefiles, two spaces for YAML/JSON/MD) and `.gitattributes` (`* text=auto eol=lf` plus
explicit rules for `*.go`, `*.mod`, `*.sum`, `Makefile`). Normalize only the non-Go files this change
edits; leave other tracked files untouched.

**Rationale**: No tracked file currently contains CRLF (scan of all tracked files found none), so
the attributes are declarative and cause no mass rewrite. Several tracked Markdown/YAML files lack a
final newline, which is why a blanket normalization would bloat the reformat commit; the user chose
to normalize only touched files (clarify Q2 = C), so the reformat commit stays Go-only and
reviewable (FR-010, SC-004).

**Alternatives considered**:
- Normalize every tracked text file: rejected — mixes documentation whitespace into the mechanical
  Go reformat.
- Declare no editor rules and rely on `gofumpt`: rejected — the constitution requires both files, and
  Go-only tooling does not cover YAML/JSON/Markdown.

## R5. Two-commit strategy given existing history

**Decision**: Ship one commit for tooling, CI and documentation; add a second, Go-only reformat
commit only if `golangci-lint fmt` actually changes files. If the tree is already clean, cite the
existing reformat commit `34b8bca "Auto formatter"` in the PR description rather than creating an
empty commit.

**Rationale**: `golangci-lint fmt --diff` currently returns exit 0 with no output, and
`git status` shows only the untracked `specs/` directory, so the bulk reformat has already landed in
history. An empty commit would not add review value and would contradict "no behavior change" being
verifiable (FR-011, SC-003, SC-004). The separation requirement is still honored: tooling and
documentation are reviewable independently from the reformat that history already contains.

**Alternatives considered**:
- Always create a second commit: rejected — an empty commit is noise; if a diff appears, the plan
  creates the commit as specified.
- Squash tooling and reformat together: rejected — violates FR-011 and destroys reviewability.

## R6. Toolchain version alignment

**Decision**: Keep CI pinned at golangci-lint `v2.15.0` and validate the acceptance probes with that
exact version via `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0`.

**Rationale**: Measured — the pinned `v2.15.0` supports `fmt --diff` and returns exit 0 on the
current tree, matching the locally installed `v2.16.0`. Raising the pin is unnecessary and would
require amending the constitution's CI clause.

**Alternatives considered**:
- Bump the pin to `v2.16.0` to match the workstation: rejected — the constitution fixes `v2.15.0`, and
  no behavioral difference was observed.

## R7. Documentation correction targets

**Decision**: Rewrite the three documentation surfaces in place rather than adding new files.

**Rationale**: Three concrete contradictions exist today and must be corrected in the same change
(FR-015, SC-006):
- `.agents/linting-config.md:53` states the project has no `formatters:` section and that `fmt` is a
  no-op — false since `34b8bca`.
- `AGENTS.md:41` prescribes `gofmt` + `goimports`, which understates the enforced standard.
- `README.md:502-503` lists `make fmt` without `make fmt-check` and does not name the authoritative
  configuration; `Makefile:17` labels `fmt` as "gofmt + goimports".

**Alternatives considered**:
- Create a new `docs/formatting.md` and link it: rejected — the constitution names README, AGENTS.md
  and `.agents/*.md` as the maintained surfaces, and a fourth file adds a place to drift.
