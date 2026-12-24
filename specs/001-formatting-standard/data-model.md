# Phase 1 Data Model: Project Formatting Standard

This feature has no runtime data. The "entities" below are the configuration and review artifacts
that the standard defines, with the validation rules taken from the spec's functional requirements.

## FormattingStandard

The single source of truth for how files are written. Instances live in `.golangci.yml`,
`.editorconfig` and `.gitattributes`.

| Field | Values | Source | Validation |
|-------|--------|--------|------------|
| `schemaVersion` | `"2"` | `.golangci.yml` `version` | Must remain the golangci-lint v2 schema (FR-002) |
| `goVersion` | `"1.27"` | `.golangci.yml` `run.go` | Must match the `go` directive in `go.mod` (FR-002) |
| `lintTests` | `true` | `.golangci.yml` `run.tests` | Must stay `true` (FR-002) |
| `formatters` | `[gofumpt, goimports, gci]` | `formatters.enable` | `gofumpt` and `goimports` mandatory; extras allowed (FR-001, assumption) |
| `gofumptExtras` | `group-params`, `clothe-returns` | `formatters.settings.gofumpt.extra` | Must stay valid for the pinned linter version |
| `localImportPrefix` | `github.com/vadiok/launch-maestro-cli` | `formatters.settings.goimports.local-prefixes` | Must equal the module path in `go.mod` (FR-001) |
| `importGroups` | `standard → default → prefix(module)` | `formatters.settings.gci.sections` + `custom-order: true` | Must be deterministic; `fmt --diff` must be empty when satisfied |
| `lineEnding` | `lf` | `.gitattributes` `eol=lf`; `.editorconfig` `end_of_line` | Applies to all text files (FR-007, FR-008) |
| `indent` | `*.go` + Makefiles: tab; YAML/JSON/MD: 2 spaces; shell: 2 spaces | `.editorconfig` | Declared per file type (FR-007) |
| `finalNewline` | `true` for all; Markdown exempt from trailing-whitespace trimming | `.editorconfig` | New and edited files must comply; untouched files are not rewritten (FR-010, clarify Q2 = C) |
| `excludedPaths` | `bin`, `vendor` | `formatters.exclusions.paths` | Excluded from both `fmt` and `fmt-check` (FR-009) |

**Invariants**

1. `make fmt` is idempotent: a second run changes nothing.
2. `make fmt-check` and `make fmt` read the same configuration, so they cannot disagree.
3. No formatter finding remains in `golangci-lint run` output (constitution IV).

## InScopePath

A path the format and check targets operate on.

| Field | Rule |
|-------|------|
| `pattern` | Tracked `*.go` files under `api/`, `cmd/`, `internal/` (including `*_test.go`) |
| `excluded` | `bin/`, `vendor/`, generated output, test temporary directories (FR-009) |
| `nonGo` | YAML/JSON/Markdown are governed by `.editorconfig` but only rewritten when this change edits them (FR-010) |

## ChangeSet

The reviewable unit.

| Field | Rule |
|-------|------|
| `toolingCommit` | Contains `.golangci.yml` verification, `Makefile`, `.github/workflows/ci.yml`, `README.md`, `AGENTS.md`, `.agents/linting-config.md`; no Go source edits (FR-011) |
| `reformatCommit` | Contains only Go formatting changes; created only if `golangci-lint fmt` produces a diff (R5); otherwise history commit `34b8bca` is cited |
| `ordering` | `toolingCommit` precedes `reformatCommit`; each must pass tests on its own (FR-012) |
| `forbidden` | Test assertions, expectations or fixtures must not be modified to accommodate formatting (FR-012) |

## VerificationEvidence

Recorded proof that the acceptance criteria hold. One row per criterion.

| Criterion | Probe | Passing observation |
|-----------|-------|---------------------|
| SC-001 (fail on unformatted) | Add a file with a formatting-only deviation, run `make fmt-check` and `golangci-lint run` | Both exit non-zero and name the file; after `make fmt`, both exit 0 |
| SC-002 (no diff on clean tree) | `make fmt` then `git status --porcelain` | No modified files |
| SC-003 (no behavior change) | `go test -race ./...` after both commits | All packages pass; `git diff --name-only -- '*_test.go'` empty |
| SC-004 (two-commit separation) | `git log --oneline`, `git show --stat` | Tooling commit touches only config/build/CI/docs; reformat commit (if any) touches only Go sources |
| SC-005 (line endings/indent) | Checkout on a non-LF platform or with an editor honouring `.editorconfig`; add a file | File is stored with LF and the file type's declared indentation |
| SC-006 (docs consistent) | Read the three docs against `.golangci.yml`, `Makefile`, `ci.yml` | No statement contradicts configuration, targets or CI behavior |

## State Transitions

```text
clean tree ──make fmt──> clean tree            (no-op, SC-002)
clean tree ──add unformatted file──> drifted
drifted ──make fmt-check / lint──> FAIL        (SC-001, attribution to formatter)
drifted ──make fmt──> clean tree ──fmt-check──> PASS
```

No other states exist: the standard has no partial-compliance mode, because `fmt-check` evaluates the
whole in-scope set on every run.
