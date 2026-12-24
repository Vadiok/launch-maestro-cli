# Skill: Auto-fix Lint Issues

## When to use
User asks to fix linting issues, or `golangci-lint run` reports issues that may be auto-fixable. Try auto-fix before manually editing code.

## Steps
1. Run auto-fix for everything enabled:
   ```bash
   golangci-lint run --fix
   ```
2. Or format only (no linters):
   ```bash
   golangci-lint fmt
   ```
3. Or fix a specific linter only:
   ```bash
   golangci-lint run --enable-only=<linter> --fix
   ```
   Example: `golangci-lint run --enable-only=misspell --fix`
4. Review the diff (`git diff`) — verify auto-fixes are correct.
5. Re-run `golangci-lint run ./...` (or `make lint`) and manually fix remaining issues.

## Notes
- `--fix` only fixes issues for which the linter/formatter provides a fix; the rest need manual work.
- `golangci-lint fmt` applies the formatters configured in the `formatters:` section of `.golangci.yml`: `gofumpt`, `goimports` with `github.com/vadiok/launch-maestro-cli` as the local prefix, and `gci` import grouping. This is what `make fmt` runs.
- `golangci-lint fmt --diff` prints the same changes without writing and exits non-zero when any file deviates. This is what `make fmt-check` and the CI `lint` job run.
- See `.agents/linting-config.md` for the full linter configuration.
