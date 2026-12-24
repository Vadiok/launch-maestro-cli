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
- `golangci-lint fmt` applies formatters defined in the `formatters:` section of `.golangci.yml`. This project currently has no `formatters:` section, so `fmt` is a no-op until formatters (e.g. `gofmt`, `goimports`) are added there.
- Review the diff after auto-fixing; do not blindly commit.