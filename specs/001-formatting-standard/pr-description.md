# PR description: Project Formatting Standard

Ready to submit with `gh pr create --body-file specs/001-formatting-standard/pr-description.md`
(replace the title below with the intended PR title).

## Title

`build(fmt): enforce the project formatting standard`

## Body

The repository already declared the formatter set in `.golangci.yml` (`gofumpt`, `goimports` with
`github.com/vadiok/launch-maestro-cli` as the local prefix, `gci` grouping) and the tree was already
compliant, but nothing could prove it: `make fmt-check` invoked
`golangci-lint run --fast=false`, and `--fast` was removed in the golangci-lint v2 schema, so the
target failed on every run.

### What changed

- **`Makefile`** — `fmt-check` now runs `golangci-lint fmt --diff`: formatting-only, never writes
  files, exits non-zero on any deviation. `fmt` and `fmt-check` are folded into the single `.PHONY`
  line, the stale "gofmt + goimports" help label is replaced, and both targets fail with an
  actionable install instruction when `golangci-lint` is not on `PATH`.
- **`.github/workflows/ci.yml`** — the `lint` job runs a "Check formatting (gofumpt, goimports, gci)"
  step before `golangci/golangci-lint-action@v9`. The step installs the pinned `v2.15.0` first,
  because the action installs its binary only inside its own step, so local and CI verdicts match.
- **Documentation** — `README.md`, `AGENTS.md`, `.agents/linting-config.md`,
  `.agents/development-setup.md` and `.agents/skills/autofix-lint.md` now describe the enforced
  standard, both targets and the CI gate. The stale claim that no `formatters:` section exists and
  that `fmt` is a no-op is removed, as is the reference to a nonexistent `make install-tools` target.

### Change set

| Commit | Contents |
|--------|----------|
| `eb96aa1` | Tooling and documentation: `Makefile`, `.github/workflows/ci.yml`, `README.md`, `AGENTS.md`, `.agents/linting-config.md`, `.agents/development-setup.md`, `.agents/skills/autofix-lint.md` |
| `34b8bca` "Auto formatter" | The bulk reformat, already in history. `golangci-lint fmt` produces no diff on the current tree, so no empty reformat commit was created and this existing commit is cited instead. |

The spec artifacts (task list and this description) are committed separately and contain no code,
configuration or build changes.

### Evidence

Recorded on 2026-12-24 from the repository root, `golangci-lint` 2.15.0 (the CI pin), Go 1.27.5.

| Criterion | Command | Observation |
|-----------|---------|-------------|
| SC-002 | `make fmt` then `git status --porcelain` | exit 0, zero modified files |
| SC-001 (fail) | probe: blank line removed after `"time"` in `internal/config/config.go`, then `make fmt-check` | `make` exit 2 (recipe exit 1); diff names `internal/config/config.go` |
| SC-001 (fail) | same probe, `golangci-lint run ./internal/config/` | exit 1, `internal/config/config.go:15:1: File is not properly formatted (gci)` |
| SC-001 (restore) | `make fmt` then `make fmt-check` | exit 0, `0 issues`; tree clean |
| SC-001 / FR-006 | pinned `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 fmt --diff` | exit 0 on the clean tree |
| SC-003 | `make fmt && make vet && make test && make lint` | 0 / 0 / 0 / 0; 393 passing cases; `0 issues` |
| SC-003 | `go test -race ./...` | exit 0, all five packages `ok`; no `*_test.go` modified |
| SC-004 | `git show --stat --oneline eb96aa1` | touches only `Makefile`, `.github/workflows/ci.yml`, `README.md`, `AGENTS.md`, `.agents/linting-config.md`, `.agents/development-setup.md`, `.agents/skills/autofix-lint.md`; zero test files |
| SC-005 | CRLF probe file committed, then `git ls-files --eol` | `i/lf  w/crlf  attr/text=auto eol=lf`; probe removed from history afterwards |
| SC-006 | `grep -rn -i "no formatters\|gofmt + goimports\|--fast"` across docs and `Makefile` | no matches |

### Test plan

- [x] `make fmt && make fmt-check && make vet && make test && make lint`
- [x] `go test -race ./...`
- [x] quickstart scenarios 1-8 in `specs/001-formatting-standard/quickstart.md`
- [ ] CI `lint` job green on the pushed branch

### Notes for reviewers

- No Go source, test or dependency changes: `.golangci.yml`, `.editorconfig` and `.gitattributes`
  were verified against the spec's data model and left untouched.
- Only the three non-Go files this change edited were normalized for final newline and trailing
  whitespace; untouched non-Go files are byte-identical.
