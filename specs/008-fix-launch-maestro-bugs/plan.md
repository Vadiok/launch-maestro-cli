# Implementation Plan: Fix Launch Maestro Bugs

**Branch**: `008-fix-launch-maestro-bugs` | **Date**: 2026-12-28 | **Spec**: [spec.md](./spec.md)

**Note**: This template is filled in by the `/speckit.plan` command; its definition describes the execution workflow.

## Summary

Fix all 14 bugs enumerated in `.agents/to-do/BUGS.md` so Launch Maestro correctly manages parallel command execution without orphaned processes, signal leaks, data exposure, or incorrect status reporting. The fixes follow the track ordering in BUGS.md (A `fix/pidstore-safety`, B `fix/launcher-runtime`, C `fix/cli-context-and-lock`, D `fix/cli-small-ux`, E `fix/config-add-rollback`, F `chore/tooling-docs`), reusing the re-verification helpers already introduced by track A, holding one inter-process lock across check-then-launch, escalating timeouts to whole-group SIGKILL via a custom watchdog, routing all subcommand errors through the unified path, moving full argv to Debug-only logging, and reporting stop-all status accurately. Documentation (README exit status, AGENTS.md audit, BUGS.md checkboxes) is updated in the same change set.

## Technical Context

**Language/Version**: Go 1.27.5 (declared in `go.mod`; toolchain, CI, and `.golangci.yml` `run.go` MUST match).

**Primary Dependencies**: Exactly three runtime modules (`go.mod`): `gopkg.in/yaml.v3` v3.0.1 (YAML parsing), `github.com/mattn/go-shellwords` v1.0.17 (argument splitting), `golang.org/x/sys` v0.51.0 (OS-specific syscalls). Tests use the standard library only; no testify/gomock. New dependencies MUST be justified and pinned.

**Storage**: Files on local disk: YAML configuration files (atomic write: temp file + rename, `0600`), PID store file(s) recording process identity (PID + start time) needed to avoid signaling a reused PID; PID file stores only identity/start time, never secrets. No database.

**Testing**: `make test` (`go test -v -coverprofile=coverage.out ./...`), `go test -race ./...`, `make vet`, `make lint` (golangci-lint v2.15.0, v2 schema), `make fmt-check` (`golangci-lint fmt --diff`). Coverage floors: `config` >= 90%, `launcher` >= 80%, `logger` >= 70%, overall >= 80%. Cross-compile gates: `GOOS=windows go build ./...`, `GOOS=darwin go build ./...`, `make cross-build` (linux/darwin/windows x amd64/arm64, CGO_ENABLED=0).

**Target Platform**: linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64, windows/arm64 (CGO_ENABLED=0). Platform-specific process-group/signaling/shell code lives in build-tagged files (`sysproc_*.go`, `procid_*.go`, `shell_*.go`).

**Project Type**: CLI tool (`cmd/launch-maestro-cli`) plus a public library surface (`api/`, the only public package; re-exports config types as aliases, exposes `Runner` with injected logger/writer/PID store/start-stop callbacks). Everything else under `internal/` in four packages: `config`, `launcher`, `logger`.

**Performance Goals**: Operator-scale CLI; no throughput target. Promptness goals: Ctrl+C during `stop-all` aborts the wait promptly (no 2x-grace-period-per-dependency-level stall); timeout escalation completes within the configured grace period; `list` table rendering trivial. Not latency-critical beyond these.

**Constraints**: English-only comments/docs/errors/logs; coverage floors above; lint set fixed per constitution IV (errcheck, err113, errorlint, staticcheck+exclusions, gosec exempt on tests, etc.); exit codes 0/1 operational, 2 usage error (README "Exit status" table currently missing code 2 — MUST be documented); secrets never in Info logs, stdout/stderr, or PID file; config writes atomic 0600; no package-level mutable globals; errors wrapped `%w` English; Conventional Commits `<type>(<scope>): <description>` PR titles.

**Scale/Scope**: Single-machine operator tool; scope is the 14 bugs in `.agents/to-do/BUGS.md` per the track/parallelization plan there (hard ordering: BUG-02 after BUG-01, BUG-05 merge after BUG-02; D after C merges; BUG-09 code now, Windows CI run deferred to FEA-01). FEA-* feature tasks are separate branches and out of scope.

**NEEDS CLARIFICATION** (resolved in Phase 0 `research.md`):
1. BUG-03 health-check probe termination policy: same whole-group escalation after grace, or explicit documented single-process assumption for probes.
2. BUG-09 Windows env-dedup verification: how to verify Windows-only code paths without a Windows runner on this branch (injection seam unit test + cross-compile gate, defer Windows CI run to FEA-01?).
3. BUG-08 granular stop-all status: how to plumb stopped/already-gone/left-untouched per command from `internal/launcher` to `cmd/launch-maestro-cli` without breaking the public `api/` package (constitution VIII MAJOR-bump rule).

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

Gates derived from `.specify/memory/constitution.md` (v1.2.0):

1. **Modular architecture** — fixes stay in their owning package: PID-store identity/stop fixes in `internal/launcher` (pidstore.go, sysproc_*); launch-path watchdog/logging in `internal/launcher/launcher.go`; subcommand ctx/error path and table/restart/stop-all reporting in `cmd/launch-maestro-cli/main.go`; AddCommand rollback in `internal/config`. No package reaches into another for foreign work; coupling only via exported APIs. PASS (plan respects boundaries; verify in review).
2. **English-only artifacts** — all new comments/docs/logs/errors English. PASS (enforced by `make lint` misspell US; godot).
3. **Test-first and coverage gates** — every changed behavior ships colocated table-driven tests named `Test<Function>_<Scenario>`; race-clean; `t.TempDir()` isolation; coverage floors hold. BUGS.md checklists name the missing tests (e.g. BUG-01 PID-reuse-during-grace regression test, BUG-02 interleaved Put/stop test, BUG-03 SIGTERM-ignoring child test, BUG-04 canceled-context stop-all test). PASS provided these land with their fixes.
4. **Automated quality gates** — `make fmt && make vet && make test && make lint` MUST pass before merge; `.golangci.yml` v2 schema, `run.go: "1.27"`, tests linted; gofumpt/goimports with local prefix; no linter reduction without amending constitution. PASS.
5. **Dependency injection and explicit state** — ctx propagated to every subcommand handler and honored in wait loops; no `context.Background()` in handlers; ContinueOnError FlagSets routing through the unified error path; mutex/WaitGroup/channel patterns kept; errors wrapped `%w`. PASS.
6. **Cross-platform portability** — Windows tree kill variant exists (BUG-01 note); build-tagged files keep linux/darwin/windows compiling; `make cross-build` green. PASS.
7. **Structured observability** — all logging via `internal/logger` + slog, JSON stderr default, structured attrs; full argv Debug-only; `env` values never logged; no fmt.Println/log.Printf debug in production paths. PASS (BUG-06 fix).
8. **Public API stability** — no breaking changes to exported `api/` surface without MAJOR bump; unknown YAML fields rejected; no-effect settings warn; defaults `detach: true`, `shell: false` preserved. PASS if BUG-08 plumbing avoids api breakage (clarification 3).
9. **Security** — secrets not committed/printed/PID-filed; atomic 0600 config writes; dep set unchanged; govulncheck clean. PASS.
10. **Docs-in-same-change** — README (exit status code 2, stop-all wording, -restart rejection, debug logging cross-ref), AGENTS.md audit (BUG-13), BUGS.md checkboxes ticked in the same change set. PASS (requirement 10 of spec).
11. **Release/PR flow** — Conventional Commits, contributing checklist, CI green before review. PASS.

No unjustified violations identified; Complexity Tracking table not needed (no constitution violations required by this feature).

## Project Structure

### Documentation (this feature)

```text
specs/008-fix-launch-maestro-bugs/
├── plan.md              # This file (/speckit.plan command output)
├── research.md          # Phase 0 output (/speckit.plan command)
├── data-model.md         # Phase 1 output (/speckit.plan command)
├── quickstart.md         # Phase 1 output (/speckit.plan command)
├── contracts/            # Phase 1 output (/speckit.plan command)
└── tasks.md              # Phase 2 output (/speckit.tasks command - NOT created by /speckit.plan)
```

### Source Code (repository root)

No new source directories: the fix reuses the existing layout. Concrete structure:

```text
cmd/launch-maestro-cli/        # main.go (subcommands, stop-all reporting, table, restart rejection)
internal/config/              # config.go AddCommand rollback (BUG-10)
internal/launcher/            # launcher.go (watchdog, logging levels, interruptionError, buildEnv), pidstore.go, sysproc_unix.go, sysproc_windows.go, filelock_*.go
internal/logger/              # unchanged
api/                          # public surface — unchanged unless clarification 3 requires an additive-only change
```

**Structure Decision**: Keep the single-project layout exactly as-is; bug fixes are in-place in the owning packages per BUGS.md track ownership (tracks A–F map to the files listed there). No new packages, no Option labels.

## Post-Phase-1 Constitution Re-check

Re-evaluated after Phase 1 design (research.md, data-model.md, contracts/cli.md, quickstart.md). Gates 1–11 unchanged: PASS. Design decisions audited against the constitution: (a) BUG-08 plumbing keeps `api/` exported surface byte-for-byte unchanged (`api.Runner.StopAll(ctx) error` still discards the first return, api.go:230) → constitution VIII satisfied, no MAJOR bump; (b) BUG-09 verification records the FEA-01 windows-latest dependency as an assumption (research.md Clarification 2) — no constitution principle violated, cross-build windows compile gate still enforced locally; (c) BUG-03 probe escalation reuses existing build-tagged platform files → constitution VI satisfied; (d) docs updated in same change set (README exit code 2, stop-all wording, -restart, probe tree sentence, AGENTS.md audit) → gate 10 satisfied. No new violations; Complexity Tracking remains not filled.

## Complexity Tracking

Not filled: Constitution Check has no violations that must be justified.
