# Linting Configuration

The project uses `golangci-lint` with a custom config (`.golangci.yml`).

## Enabled Linters (Key Ones)
- `staticcheck` - Comprehensive static analysis
- `govet` - Standard Go vet checks + shadowing
- `errcheck` - Unchecked errors (disabled in tests)
- `gosec` - Security issues (disabled in tests)
- `revive` - Style rules (exported names)
- `gocyclo` - Cyclomatic complexity (max 15)
- `dupl` - Code duplication (threshold 100)
- `gomodguard_v2` - Go module dependencies rules (replaced deprecated `gomodguard`)
- `misspell` - Spelling (US locale)
- `nakedret` - Naked returns (max 30 lines)
- `prealloc` - Slice/map preallocation hints

## Disabled Linters (Intentional)
- `exhaustruct` - Struct literal exhaustiveness
- `gochecknoglobals` - Global variables allowed
- `gochecknoinits` - init() functions allowed
- `wrapcheck` - Error wrapping enforcement
- `lll` - Line length limit
- `funlen` - Function length limit
- `goconst` - String constant extraction
- `mnd` - Magic number detection

## Formatters

Formatting is configured in the `formatters:` section of `.golangci.yml` and is the
authoritative standard for this repository:

- `gofumpt` - Strict superset of `gofmt` (extra `group-params`, `clothe-returns`)
- `goimports` - Import organizer with `local-prefixes: github.com/vadiok/launch-maestro-cli`
- `gci` - Import grouping in `standard`, third-party, then project order (`custom-order: true`)

Exclusions: `bin` and `vendor` paths, plus generated files (`generated: lax`).

The `lint` job in CI runs `make fmt-check` before the linter, so an unformatted file fails
the build with a message that names formatting; `golangci-lint run` reports the same
deviation as a `File is not properly formatted (<formatter>)` issue.

## Run Linter
```bash
make lint
# or
golangci-lint run ./...
```

## Auto-fix Commands
Some linting issues can be fixed automatically without manual code analysis.
Prefer these before hand-fixing reported issues:

```bash
# Fix + format: runs enabled linters and applies formatters defined in config
golangci-lint run --fix

# Format only (no linters)
golangci-lint fmt

# Fix only specific linters
golangci-lint run --enable-only=<linter> --fix
```

Notes:
- `--fix` applies only fixes and formatters supported by the enabled linters/formatters; remaining issues still need manual fixes.
- `--enable-only=<linter>` restricts the run to a single linter (useful to auto-fix e.g. `misspell` or `godot` without noise from others).
- `golangci-lint fmt` applies the formatters defined in the `formatters:` section of `.golangci.yml` (`gofumpt`, `goimports`, `gci`); this is what `make fmt` runs.
- `golangci-lint fmt --diff` prints the diff without writing and exits non-zero when any file deviates; this is what `make fmt-check` runs, and it is the CI formatting gate.
- Review the diff after auto-fixing; do not blindly commit.
