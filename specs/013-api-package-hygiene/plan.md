# Implementation Plan: Public `api` Package Hygiene (REF-11)

**Branch**: `013-api-package-hygiene` | **Date**: 2027-01-02 | **Spec**: [spec.md](./spec.md)

## Summary

Clean up the public `api` package (REF-11): rewrite every exported doc comment so it
references only `api`-importable symbols and accurately describes the load/edit/save
flow and the run contract; make `NewRunner` return `(nil, error)` on a nil
configuration instead of panicking; keep all current signatures unchanged and add no
compat wrappers (reshaping is deferred to FEA-03). No CLI behavior change.

## Technical Context

**Language/Version**: Go 1.27.5 (as declared in `go.mod`)

**Primary Dependencies**: stdlib only for this change; existing approved set is
`gopkg.in/yaml.v3`, `github.com/mattn/go-shellwords`, `golang.org/x/sys` — no new
dependencies permitted

**Storage**: N/A (configuration files handled by existing `internal/config` code)

**Testing**: Go standard library `testing` only (no testify/gomock); table-driven
tests named `Test<Function>_<Scenario>`; must pass under `go test -race ./...`;
`t.TempDir()` for filesystem isolation

**Target Platform**: Linux, macOS, Windows (amd64/arm64), `CGO_ENABLED=0`
cross-builds must compile

**Project Type**: Go CLI + public library package (`api/`)

**Performance Goals**: N/A (documentation + nil-guard refactor; no performance-sensitive
path changes)

**Constraints**: `make fmt && make vet && make test && make lint` green; gofumpt +
goimports formatting; golangci-lint v2 clean; coverage floors unchanged (config ≥90%,
launcher ≥80%, logger ≥70%, overall ≥80%); English-only comments and error strings

**Scale/Scope**: one source file (`api/api.go`), its tests, `README.md`,
`.agents/api-package.md`; all `NewRunner` call sites updated in the same change

## Constitution Check

| Principle | Status | Notes |
|-----------|--------|-------|
| I. Modular Architecture | PASS | `api/` remains the only public surface; no package-boundary moves |
| II. English-Only Artifacts | PASS | new docs/errors written in English |
| III. Test-First & Coverage Gates | PASS | dedicated nil-guard test (`TestNewRunner_NilConfig`) added in same package; race-clean |
| IV. Automated Quality Gates | PASS | all make targets green; formatting per `.golangci.yml` |
| V. DI & Explicit State | PASS | nil config handled by returning an error (never panic), wrapped with `%w` |
| VI. Cross-Platform Portability | PASS | no platform-specific code touched; cross-builds verified |
| VII. Structured Observability | PASS | no logging changes; no secrets in new error text |
| VIII. API Stability & SemVer | WAIVED | breaking signature change (`NewRunner` returns error) is explicitly permitted by the spec's assumption: no external consumers exist yet (refactor phase, REF-11 contract) |

No unjustified violations. Complexity Tracking table not needed.

## Project Structure

### Documentation (this feature)

```text
specs/013-api-package-hygiene/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/
│   └── api.md           # Phase 1 output: public Go API contract
└── tasks.md             # Phase 2 output (/speckit.tasks)
```

### Source Code (repository root)

```text
api/
├── api.go               # doc-comment rewrite, nil guard, NewRunner signature
├── api_test.go          # existing tests + TestNewRunner_NilConfig
├── sysproc_unix_test.go
└── sysproc_windows_test.go

internal/                # unchanged (call-site updates only if they use api.NewRunner)
cmd/launch-maestro-cli/  # unchanged (CLI does not import api)

README.md                # api surface section stays consistent
.agents/api-package.md   # agent guidance stays consistent
```

**Structure Decision**: single-project layout; only `api/` and docs are touched. No
new packages or directories.

## Complexity Tracking

No constitution violations requiring justification.
