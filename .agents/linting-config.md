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