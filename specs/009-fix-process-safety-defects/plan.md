# Implementation Plan: Fix Process Safety and State Defects

**Branch**: `009-fix-process-safety-defects` | **Date**: 2026-12-29 | **Spec**: [spec.md](./spec.md)

**Note**: This template is filled in by the `/speckit.plan` command; its definition describes the execution workflow.

## Summary

Fix all 25 defects (BUG-01..BUG-25) enumerated in `.agents/to-do/BUGS.md` so that process termination, liveness reporting, launch serialization, launcher/API state, and CLI/config behavior match the documented contracts. The technical approach follows the fix tracks in BUGS.md (A stop/termination, B restart/liveness, C launch lock, D platform identity, E launcher state, F API runner, G CLI UX, H config editing, I Windows stop):

- **Stop path (BUG-01..BUG-05):** separate signal delivery from exit waiting; make `waitForStop` the single owner of the grace timer and verified group escalation; wait for the whole process group to be gone, not just the leader; remove the raw-PID fallback after `ESRCH`; treat PID reuse as gone/stopped without signaling; carry the launch-time `(PID, StartTime)` snapshot through `Put`/`Delete`/conditional removal.
- **Liveness/restart (BUG-06, BUG-07):** expose a tri-state liveness query (`tracked-running`, `unverifiable-live`, `gone`, `reused`); `status` renders unverifiable distinctly and prunes only gone/reused; launch refuses tracked and unverifiable-live with a hint; `-restart` refuses when left-untouched entries may still be alive and preserves entries.
- **Locking/guard (BUG-08, BUG-09, BUG-17):** use a dedicated launch lock file separate from the short store-update lock; acquire it context-aware with non-blocking polling; remove the instance-local `launchLockHeld` self-deadlock; degrade with a loud warning when advisory locking is unavailable; move the running-check + launch lock into the launcher so CLI and programmatic callers share one typed-refusal guard.
- **Launcher/API state (BUG-10..BUG-16):** launch-time timeout/interrupt falls back to unverified termination with a one-time warning when platform identity is unavailable (stop-path safety unchanged); reset per-run state; never wrap a nil cause; classify deadline-during-delay as not started; clear transient store load failures on successful reload; keep left-untouched names in in-memory tracking after partial `stop-all`; normalize custom env keys single-pass per platform; apply defaults and expand env exactly once at runner acceptance.
- **CLI/config (BUG-18..BUG-23):** `list` uses `LoadRaw` so placeholders are preserved; typed `usageError` replaces message-prefix sniffing and global flag parsing routes through the unified exit-2 path; trim whitespace for `--depends_on`/`--env` and reject malformed env keys; cycle-safe cascade removal that refreshes warnings on success; decoder-based multi-document YAML detection that ignores `---` inside multi-line quoted scalars while tolerating a trailing separator.
- **Windows (BUG-24, BUG-25):** graceful stop tries `GenerateConsoleCtrlEvent` where a console is attached and then `taskkill /T` without `/F`; forced escalation uses `taskkill /T /F` only after grace (no leader-only `TerminateProcess` during grace); liveness detects a real exit code 259 via exit time/`WaitForSingleObject`.

Documentation (README.md, `.agents/process-management.md`, `.agents/api-package.md`, `.agents/to-do/BUGS.md` checkboxes) is updated in the same change set.

## Technical Context

**Language/Version**: Go 1.27.5 (declared in `go.mod`; toolchain, CI, and `.golangci.yml` `run.go` MUST match; do not lower the `go` directive).

**Primary Dependencies**: Exactly three runtime modules (`go.mod`): `gopkg.in/yaml.v3` v3.0.1 (YAML parsing), `github.com/mattn/go-shellwords` v1.0.17 (argument splitting), `golang.org/x/sys` v0.51.0 (OS-specific syscalls). Tests use the standard library only; no new runtime or test dependencies are added.

**Storage**: Local files: YAML configuration files (atomic temp-file + rename, `0600`); PID store JSON `<config>.pids.json` recording `(PID, StartTime)` snapshots only, never secrets; short update lock `<config>.pids.json.lock`; dedicated launch lock `<config>.pids.json.launch.lock`. No database.

**Testing**: `make test` (`go test -v -coverprofile=coverage.out ./...`), `go test -race ./...`, `make vet`, `make lint` (golangci-lint v2.15.0, v2 schema), `make fmt-check` (`golangci-lint fmt --diff`). Coverage floors: `config` >= 90%, `launcher` >= 80%, `logger` >= 70%, overall >= 80%. Cross-compile gates: `GOOS=windows go build ./...`, `GOOS=darwin go build ./...`, `make cross-build` (linux/darwin/windows x amd64/arm64, CGO_ENABLED=0). Platform behavior is tested through injected seams on Linux and through the Windows CI matrix when FEA-01 lands.

**Target Platform**: linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, windows/amd64, windows/arm64 (CGO_ENABLED=0). Platform-specific process-group, signaling, identity, file-locking, and shell code lives in build-tagged files (`sysproc_*.go`, `procid_*.go`, `filelock_*.go`, `shell_*.go`).

**Project Type**: CLI tool (`cmd/launch-maestro-cli`) plus a public library surface (`api/`, the only public package; re-exports config types as aliases, exposes `Runner` with injected logger/writer/PID store/start-stop callbacks). Internal packages: `internal/config`, `internal/launcher`, `internal/logger`.

**Performance Goals**: Operator-scale CLI; no throughput target. Promptness goals: `status`, `stop`, `stop-all`, and store updates complete promptly while a long launch/delay holds the launch lock (<= 2s in the regression scenario, SC-006); canceled pending lock acquisition aborts within <= 1s (SC-007); stop wait is bounded by the configured grace period before escalation; no busy-wait in lock polling (short poll interval honoring context cancellation).

**Constraints**: English-only comments/docs/errors/logs; coverage floors above; fixed lint set per constitution IV (errcheck, err113, errorlint, staticcheck+exclusions, gosec exempt on tests, etc.); exit codes 0/1/2 with usage errors identified by type (no message-prefix matching); no package-level mutable globals/singletons; dependency injection via options/injected seams; errors wrapped `%w` in English, no panics; public `api/` signatures preserved (additive exports only); secrets never in logs, stdout/stderr, PID store, or `list` output; config writes atomic `0600`; docs updated in the same change; Conventional Commits `<type>(<scope>): <description>` PR titles.

**Scale/Scope**: Single-machine operator tool; scope is the 25 bugs in `.agents/to-do/BUGS.md` (6 user stories, 33 functional requirements, 18 success criteria in `spec.md`). Hard ordering from BUGS.md: BUG-02/03 after BUG-01; BUG-04 after BUG-01/03; BUG-05 after BUG-01/04; BUG-07 after track A merge + BUG-06; BUG-09 after BUG-08; BUG-08/09 after tracks A/B merge; BUG-10 after track A merge; BUG-11..15 after track A + BUG-10 merges; BUG-17 after BUG-08/09/11; BUG-24/25 code on day one, verified once the Windows CI matrix exists (FEA-01). FEATURES.md and REFACTORING.md items are out of scope except structural changes strictly required by a bug fix (for example the batch `--force-unverified` override is not in scope).

**Phase 0 design decisions recorded in `research.md`**: stop signal/wait split and no raw-PID fallback; group-aware identity-aware stop/escalation and launch snapshot; tri-state liveness policy; separate context-aware launch lock with degraded mode and shared launcher guard; launch-time unverified termination fallback; per-run launcher state, interruption/deadline errors, store reload clearing, stop-all tracking retention, env key normalization; programmatic defaults + single env expansion with `NewRunner` signature preserved; typed CLI usage errors; whitespace/env key parsing; cycle-safe removal + warning refresh; decoder-based YAML multi-doc detection; raw `list`; Windows graceful/forced tree termination and exit-code-259 liveness.

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

Gates derived from `.specify/memory/constitution.md` (v1.2.0):

1. **Modular architecture** — stop/termination/identity/locking/guard fixes stay in `internal/launcher` (`pidstore.go`, `launcher.go`, `sysproc_*`, `procid_*`, `filelock_*`); config defaults/expansion/removal/YAML fixes in `internal/config`; CLI error classification, flag parsing, list/status rendering in `cmd/launch-maestro-cli`; public `api/` only wraps and re-exports. No package reaches into another for foreign work. PASS (verify in review).
2. **English-only artifacts** — all new comments/docs/logs/errors English. PASS (enforced by `make lint` misspell US; godot).
3. **Test-first and coverage gates** — every changed behavior ships colocated table-driven tests named `Test<Function>_<Scenario>` / `Test<Type>_<Method>_<Scenario>`; race-clean; `t.TempDir()` isolation; coverage floors hold. BUGS.md checklists name the missing regression tests (ignore-SIGTERM group, leader-exit-with-survivor, PID reuse during grace/after, concurrent store replacement, unverifiable status/refusal, long-delay lock contention, canceled lock wait, degraded locking, runner reuse, deadline during delay, transient store reload, env case variants, typed usage errors, whitespace flags, cyclic removal, quoted `---`). PASS provided these land with their fixes.
4. **Automated quality gates** — `make fmt && make vet && make test && make lint` and `make fmt-check` MUST pass before merge; `.golangci.yml` v2 schema, `run.go: "1.27"`, tests linted; gofumpt/goimports with local prefix; no linter reduction without amending the constitution. PASS.
5. **Dependency injection and explicit state** — context propagated to subcommands, lock acquisition, waits, and launch guard; lock degradation and platform seams are injected via options/store fields, not package-level mutable globals; mutex/WaitGroup/channel patterns kept; errors wrapped `%w` in English, no panics. PASS (BUG-09 seam explicitly avoids globals).
6. **Cross-platform portability** — platform code stays in build-tagged files; Windows console/tree-kill and liveness changes are isolated in `sysproc_windows.go`; Linux/macOS/other-Unix behavior preserved; `make cross-build` green. PASS.
7. **Structured observability** — all logging via `internal/logger` + slog, JSON stderr default, structured attrs; degraded locking and unverified launch-time termination emit loud warnings; env values never logged; no fmt.Println/log.Printf debug in production paths. PASS.
8. **Public API stability** — no breaking signature changes to exported `api/` surface; `NewRunner` keeps `(cfg *Config, opts ...RunnerOption) *Runner`, with preparation errors surfaced from `Run`; new typed refusal error exports are additive (minor version); defaults `detach: true`, `shell: false` preserved; unknown YAML fields rejected; no-effect settings warn. PASS (no MAJOR bump required).
9. **Security** — `list` no longer resolves env placeholders/secrets; secrets not printed/logged/PID-filed; atomic `0600` config writes; dependency set unchanged; govulncheck clean. PASS.
10. **Docs-in-same-change** — README (stop grace/escalation and group teardown, removed raw-PID fallback, restart refusal, unverifiable status/pruning, degraded locking, list as written, exit status classification, Windows stop semantics, platform identity guarantees), `.agents/process-management.md`, `.agents/api-package.md`, and BUGS.md checkboxes updated in the same change set. PASS.
11. **Release/PR flow** — Conventional Commits, contributing checklist, CI green before review. PASS.

No unjustified violations identified; Complexity Tracking table not needed (no constitution violations required by this feature).

## Project Structure

### Documentation (this feature)

```text
specs/009-fix-process-safety-defects/
├── plan.md              # This file (/speckit.plan command output)
├── research.md          # Phase 0 output (/speckit.plan command)
├── data-model.md        # Phase 1 output (/speckit.plan command)
├── quickstart.md        # Phase 1 output (/speckit.plan command)
├── contracts/           # Phase 1 output (/speckit.plan command)
│   ├── cli.md
│   └── api.md
└── tasks.md             # Phase 2 output (/speckit.tasks command - NOT created by /speckit.plan)
```

### Source Code (repository root)

No new source directories: the fix reuses the existing layout. Concrete files touched per track:

```text
cmd/launch-maestro-cli/
├── main.go                    # typed usageError + global FlagSet ContinueOnError (G); parseStringList/parseEnv trim (G);
│                              # list LoadRaw (G); status liveness states + prune (B); run delegates guard/restart (C/F);
│                              # stop/stop-all reporting unchanged except new state semantics
└── main_test.go               # exit status, whitespace, list, status, restart refusal tests

internal/config/
├── config.go                  # Config.envResolved + PrepareForRun (F); RemoveCommand cycle-safe + warning refresh (H);
│                              # unmarshalConfig decoder-based multi-doc detection (H); Load/LoadRaw mark resolved
├── env.go                     # reused by PrepareForRun (no new expansion syntax)
└── config_test.go             # cycle removal, warnings refresh, YAML fixtures, defaults/expansion-once tests

internal/launcher/
├── pidstore.go                # stop path redesign (A); launch snapshot Put/Delete (A); liveness State/States (B);
│                              # separate launch lock + ctx acquisition + degraded warning (C); stopAll per-name results (E)
├── launcher.go                # shared guard + LaunchOptions{Restart} (C/F); per-run reset + interruption/deadline (E);
│                              # launch snapshot plumbing (A); unverified launch termination fallback (D);
│                              # buildEnv normalized single-pass (E); StopAll tracking retention (E)
├── sysproc_unix.go            # split signal delivery from exit, remove raw-PID fallback (A)
├── sysproc_windows.go         # console ctrl event + graceful taskkill /T; forced /T /F; exit-code-259 liveness (I)
├── sysproc_linux.go           # unchanged unless liveness helper needs adjustment
├── sysproc_darwin.go          # unchanged
├── sysproc_otherunix.go       # unchanged
├── procid_linux.go            # pidfd/start-time identity (existing)
├── procid_darwin.go           # start-time identity (existing)
├── procid_other.go            # start-time unavailable fallback (existing)
├── procid_windows.go          # creation time identity (existing)
├── filelock_unix.go           # ctx-aware non-blocking flock polling (C)
├── filelock_windows.go        # ctx-aware non-blocking LockFileEx polling (C)
├── filelock_other.go          # returns errFileLockUnavailable → degraded policy (C)
├── pidstore_test.go           # stop grace/escalation, reuse, snapshot, liveness, lock contention/degradation, stopAll
├── launcher_test.go           # guard/refusal/restart, per-run reset, deadline, env, stop-all tracking
├── sysproc_windows_test.go    # Windows-only seam tests for stop sequence and exit code 259 (compiles under GOOS=windows)
└── processgroup_linux_test.go # integration-style group termination tests

api/
├── api.go                     # NewRunner prepare defaults + expand-once; Run surfaces prepare error; additive error exports
└── api_test.go                # programmatic defaults/expansion/guard/typed refusal/reusable runner tests

README.md                      # behavior/contract documentation updates (FR-031)
.agents/process-management.md  # PIDStore, liveness, lock model, stop semantics updates
.agents/api-package.md         # runner defaults, env expansion, typed refusal, reusable runner
.agents/to-do/BUGS.md          # tick checkboxes only as each bug is verified complete
```

**Structure Decision**: Keep the single-project layout exactly as-is; bug fixes are in-place in the owning packages per BUGS.md track ownership (tracks A–I map to the files above). No new packages, no Option labels.

## Post-Phase-1 Constitution Re-check

Re-evaluated after Phase 1 design (`research.md`, `data-model.md`, `contracts/cli.md`, `contracts/api.md`, `quickstart.md`). Gates 1–11 unchanged: PASS. Design decisions audited against the constitution:

- (a) **Public API stability (VIII):** `api.NewRunner` keeps its existing signature; config preparation happens on the runner's private copy and any expansion error is returned from `Run`; new refusal exports (`ErrCommandsAlreadyRunning`, `RunningCommandsError`) are additive. No MAJOR bump required.
- (b) **Dependency injection (V):** file-lock degradation and platform behavior are tested through injected store/launcher fields/options and unexported Windows helper seams; no package-level mutable globals are introduced.
- (c) **Cross-platform portability (VI):** all Windows-specific stop/liveness code stays in `sysproc_windows.go`; Unix stop fixes stay in `sysproc_unix.go`; shared stop logic in `pidstore.go` uses existing platform primitives.
- (d) **Test-first and observability (III/VII):** each BUG has a named regression test (or Windows-only test/compile gate for BUG-24/25) and degraded/unverified warnings use structured slog attrs without env values.
- (e) **Docs-in-same-change:** README and `.agents/*.md` updates are enumerated in FR-031 and included in the source tree above.

No new violations; Complexity Tracking remains not filled.

## Complexity Tracking

Not filled: Constitution Check has no violations that must be justified.
