# Quickstart Validation: Project Formatting Standard

Runnable scenarios that prove the feature end-to-end. Each scenario lists the exact command and the
expected observation. Do not skip scenarios 2 and 5 — they are the acceptance criteria that the
current repository fails or has never demonstrated.

## Prerequisites

```bash
go version                        # must satisfy go.mod (1.27.x)
golangci-lint --version           # v2.15.0 or newer within v2
```

If the pinned CI version is not installed locally, run any command below through it:

```bash
PINNED="go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0"
$PINNED fmt --diff
```

Start from a clean tree on the feature branch:

```bash
git status --porcelain            # expected: empty (the specs/ directory may be untracked before commit 1)
```

## Scenario 1 — Formatting a clean tree is a no-op (SC-002)

```bash
make fmt
git status --porcelain
```

**Expected**: no modified files. This is the idempotence probe; a non-empty result means the
formatter set is inconsistent or a formatter was added without reformatting the tree.

## Scenario 2 — The check catches an unformatted file (SC-001)

Introduce a formatting-only deviation — for example, delete the blank line that separates the
standard-library imports from `gopkg.in/yaml.v3` in `internal/config/config.go` — then:

```bash
make fmt-check; echo "fmt-check exit: $?"
golangci-lint run ./internal/config/; echo "lint exit: $?"
```

**Expected**: `fmt-check` prints a unified diff naming `internal/config/config.go` and exits 1; the
lint run exits 1 with `File is not properly formatted (gci)` at the import line. Neither command
modifies the file.

## Scenario 3 — The fixer restores compliance

```bash
make fmt
make fmt-check; echo "fmt-check exit: $?"
git status --porcelain
```

**Expected**: `fmt-check` exits 0, and the only remaining change is the intentional probe being
reverted — `git status` shows no modification once the probe is discarded (`git checkout --
internal/config/config.go`).

## Scenario 4 — Local and CI reach the same verdict (SC-001, FR-006)

```bash
make fmt-check
golangci-lint run ./...
```

**Expected**: both exit 0 on the clean tree. With the probe from scenario 2 in place, both exit
non-zero. This is the same pair of commands the `lint` CI job runs, so a green local result predicts a
green CI result.

## Scenario 5 — No behavior change (SC-003)

```bash
go test -race ./...
git diff --name-only -- '*_test.go'
```

**Expected**: every package passes and the diff names no test file. Any test edit to accommodate
formatting is a defect of this change, not an expected outcome.

## Scenario 6 — Documentation matches reality (SC-006)

```bash
grep -n "formatters:" -A6 .golangci.yml
grep -n "fmt-check" Makefile README.md
grep -n -i "no formatters\|gofmt + goimports" .agents/linting-config.md AGENTS.md Makefile
```

**Expected**: the first two commands show the configured formatters and the documented targets; the
third returns no stale claims (today it reports `.agents/linting-config.md:53` and `Makefile:17`,
which this change must fix).

## Scenario 7 — CI wiring order

```bash
sed -n '/^  lint:/,/^  [a-z]/p' .github/workflows/ci.yml
```

**Expected**: the lint job runs the formatting check before the `golangci/golangci-lint-action` step,
so an unformatted file fails with a message that names formatting.

## Scenario 8 — Reviewable change set (SC-004)

```bash
git log --oneline -2
git show --stat --oneline HEAD
```

**Expected**: one commit containing configuration, build, CI and documentation changes only. A second
commit appears only if `golangci-lint fmt` produced a diff, and then it contains Go source changes
only. If the tree was already formatted, the PR description cites the existing reformat commit
`34b8bca`.

## Troubleshooting

- `unknown flag: --fast` — the old `fmt-check` recipe; the fix replaces it with `golangci-lint fmt
  --diff`.
- `fmt-check` passes but `golangci-lint run` fails on formatting — local and CI linter versions
  differ; re-run through the pinned version above.
- A Markdown or YAML file shows a whitespace-only diff — expected only for files this change edits
  (clarify Q2 = C); untouched files must not change.
