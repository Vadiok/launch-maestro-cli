# Research: CLI Structure Refactor (REF-08, REF-09, REF-010)

Date: 2027-01-02 | Status: complete

## R1. How to keep `main_test.go` (package `main`, 1997 lines) passing unmodified while moving logic to `internal/cli`

**Decision**: Move logic into `internal/cli` as exported functions/types; keep `cmd/launch-maestro-cli/main.go` as a thin adapter that delegates to `internal/cli` and re-exports (via thin wrapper functions or type aliases) every identifier `main_test.go` references. Add focused unit tests under `internal/cli` for the new pieces (classify, paths, table, struct helpers) to satisfy principle III ("a new package MUST include a test file") without touching the oracle tests.

**Rationale**: SC-001/FR-011 demand existing tests pass *unmodified* — the cheapest way is a package-level compatibility shim in `main` while the behavior actually lives in `internal/cli`. Internal signatures may change freely (no external consumers, spec assumption).

**Alternatives considered**: (a) Rewrite `main_test.go` into `internal/cli` — rejected: violates "no test file modified". (b) Move tests wholesale with `git mv` and package rename — rejected for the same reason; also risks accidental assertion drift.

## R2. Shape of the command-construction struct (REF-08 / FR-001, FR-002)

**Decision**: Use the existing `addFlags` struct promoted to a dedicated `commandSpec` value object inside `internal/cli` (file `add.go`), carrying name, command string, args, delay, timeout, detach, shell, env. `buildCommand(spec commandSpec)` takes exactly one parameter (≤2 per FR-001). Inlined parsing becomes struct methods: `spec.parseDuration(field)` and `spec.parseEnv()` wrapping the existing `config.ParseDurationSeconds` and `parseEnv` logic, each producing wrapped usage errors as today.

**Rationale**: Named fields make positional misordering structurally impossible (spec acceptance 2.1); grouping parsing on the struct (FR-002) removes duplicated inline parsing at the construction site. Reusing the existing flag-holding struct avoids a second struct drifting from the flags.

**Alternatives considered**: A separate `buildOptions` struct distinct from the flags struct — rejected: two structs to keep in sync; the spec allows "the existing flag-holding struct or a dedicated command-spec struct".

## R3. Single error classification function (REF-09 / FR-003–FR-006)

**Decision**: Add `internal/cli/classify.go` with one exported `Classify(err error) int` (or method on a small `exitCoder`) implementing the documented contract: usage errors (wrapped `usageError`, incl. flag parse errors and unknown subcommand) → 2; all other operational errors → 1; clean success → 0; interruption via context/signal follows the existing `main` path (currently exit 1/0 as today's code does — must be pinned by reading current behavior, not invented). A package doc comment in `classify.go` documents the usage/operational/interruption contract in one place and catalogues every exported sentinel from `internal/config` and `internal/launcher`; internal sentinels stay unexported. Classification uses only `errors.Is`/`errors.As` — zero message-text sniffing. Parse errors are wrapped as `usageError` at the single wrap site, so swapping the flag library later changes only that wrap site (FR-006).

**Rationale**: Current code already has `usageError`/`isUsageError` (landed in BUG-19) with exit 2 for usage and 1 for everything else (`main.go:151/154`, `os.Exit(0)` for `--version`); classify consolidates the remaining spread helpers into one pure function. Pure function, no globals — satisfies principle V.

**Alternatives considered**: Interface-based `ExitCode() int` on error types — rejected: spreads classification back across error definitions; one central function is the explicit requirement (SC-003).

## R4. File split and shared helpers (REF-10 / FR-007–FR-010)

**Decision**: One file per subcommand in `internal/cli` (`init.go`, `add.go`, `remove.go`, `stop.go`, `stop_all.go`, `list.go`, `status.go`, `validate.go`, `version.go`, `run.go`) plus shared `flags.go`, `paths.go` (single `pidStorePath(configPath)` helper replacing the four `absPath + ".pids.json"` sites at `main.go:227`, `:548`, `:595`, and the fourth), `table.go` (row rendering with ragged-row guard: pad short rows, never panic), `env.go`, `cli.go` (dispatch map + registry, byte-identical wiring). Each subcommand file registers its own flags next to its definition (FR-008).

**Rationale**: Meets SC-002 (no CLI file > ~400 lines), acceptance 1.1 (each file contains only its subcommand), and edge cases (shared helpers in dedicated files; ragged rows tolerated).

**Alternatives considered**: Keep shared helpers in `main.go` — rejected: `main.go` must be wiring-only (FR-007); helpers would still leave one crowded file.

## R5. Constitution amendment for the new package

**Decision**: Include a task to amend principle I of `.specify/memory/constitution.md` (package list gains `internal/cli`; `cmd/launch-maestro-cli` reduced to entry point + wiring) with a Sync Impact Report (MINOR version bump), following the Governance amendment procedure; update `AGENTS.md` package responsibilities and `.agents/*.md` in the same change (constitution: docs must not contradict).

**Rationale**: Principle I currently fixes the package list; the split is otherwise a constitution violation. Governance requires same-change-set updates.

**Alternatives considered**: Leave constitution untouched and waive in the PR — rejected: the constitution is the top governance document and a lasting contradiction is a defect.

## Open items resolved

None remaining — no NEEDS CLARIFICATION entries survive from Technical Context.
