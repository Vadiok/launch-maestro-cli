# REFACTORING.md — Code quality, atomicity and maintainability (merged)

Reviewed: current `main` (tree `128ced6`), 2026-12-29. Merged from two review drafts;
per-task source tags `(R1 … / R2 …)` map to REFACTORING-1.md / REFACTORING-2.md.
Goal: make the codebase atomic (one responsibility per file/unit), predictable for
human contributors and AI agents, and remove the structural duplication that caused
the stop-path bugs. No user-visible behavior changes unless a task explicitly says so.

## How to work with this file

- Global definition of done: `make test`, `make lint`, `make fmt-check`,
  `go test -race ./...` green; Windows/macOS cross-builds compile; all existing tests
  pass unchanged (except where a task explicitly restructures tests); docs updated.
- Run after BUGS.md is fully merged, before FEATURES.md (global sequence
  BUGS → REFACTORING → FEATURES), so splits do not rebase against behavior fixes.
- Keep each touched file focused; aim for ≤ ~400 lines per file where practical.
- Do not lower the `go` directive in `go.mod`.

Guiding principles (AGENTS.md / `.specify/memory/constitution.md`): modular packages,
English-only comments/errors, dependency injection, explicit state, context
propagation, structured logging, table-driven tests.

Note: the typed `usageError` fix (string-prefix sniffing, global `ExitOnError`) is a
defect and lives in BUGS.md (BUG-19); REF-09 below only consolidates what remains.

---

## REF-01 · Unify process-tree termination into one component
(R1 REF-09 + R2 REF-02)

Area: `internal/launcher/launcher.go` (`terminateProcessGroup`,
`waitForRemainingGroup`, `escalateProcessGroup`), `internal/launcher/pidstore.go`
(`terminateTracked`, `waitForStop`), `internal/launcher/sysproc_*.go`.

About. Launch-time and stop-time termination implement the same protocol (verify
identity → SIGTERM → grace → verified group SIGKILL → await teardown) twice; the
divergence was the structural root cause of the stop-path bugs fixed in BUGS.md.

Problem. Two implementations drift apart; every fix must be applied twice; platform
backends are called inconsistently; residual delivery-vs-exit conflation and a
redundant double SIGKILL may remain in the watchdog helper after the bug fixes.

Recommended implementation.
- New `internal/launcher/terminate.go` with a single entry point, e.g.
  `terminateTree(ctx, entry, grace, opts)`, used by `waitForCommand`,
  `runHealthCheck` and `PIDStore.Stop`.
- Platform backends stay in `sysproc_*` and expose only policy-free primitives
  (`signalGroup`, `forceKillGroup`, `groupAlive`, `processGone`); the shared layer
  owns grace, group liveness, escalation and identity re-verification.
- Remove any remaining 50 ms delivery-vs-exit conflation and the redundant double
  SIGKILL; keep the pinned-handle fast path. Document grace/escalation semantics in
  one doc comment.

Checklist
- [ ] One termination implementation; launcher and pidstore call it.
- [ ] All BUG-01…BUG-05 / BUG-24 regression tests pass against the unified code.
- [ ] Termination matrix tests (leader alive/gone, child ignores TERM, PID reuse) pass
      on Unix; Windows tests run via the CI matrix feature.
- [ ] Grace/escalation semantics documented in one place; README residual-window table
      accurate.
- [ ] `-race` green; cross-builds compile; no behavior change beyond the bug fixes.

---

## REF-02 · Split `internal/launcher/launcher.go` by concern
(R1 REF-04)

Area: `internal/launcher/launcher.go` (~30 KB).

About. Launch orchestration, command execution/wait, health checks, env building and
stop-grouping share one file.

Problem. Mixed concerns; large blast radius for small changes; hard to test in
isolation; agents must load the whole file to touch one concern.

Recommended implementation.
- Extract `healthcheck.go` (waitForHealthCheck/runHealthCheck/probe helpers),
  `env.go` (buildEnv/envKeyPolicy), `stopgroups.go` (stopGroups/dependencyLevels);
  `terminate.go` already exists from REF-01. Leave `launcher.go` for orchestration +
  public surface.
- Name the magic timings explicitly (`probePollInterval`, `groupTeardownTimeout`, …).

Checklist
- [ ] Behavior identical; all launcher tests pass unchanged.
- [ ] Each file has a single clear responsibility and a file doc comment.
- [ ] `make lint`, `make fmt-check` clean; `-race` green; cross-builds compile.

---

## REF-03 · Split `pidstore.go` by responsibility and document the lock model
(R1 REF-05 + R2 REF-03)

Area: `internal/launcher/pidstore.go` (~32 KB).

About. Persistence, identity verification, stop orchestration and locking live in
one file with subtle mutex interactions (`fileMu`, `mu`, lock files).

Problem. The riskiest file in the project; mixing persistence with signal safety
makes reviews and agent edits error-prone; lock-ordering rules are implicit.

Recommended implementation.
- Split into `pidstore.go` (store CRUD + public surface), `store.go`
  (Load/parse/write/update/applyBase), `identity.go` (confirmIdentity,
  signalGroupAfterVerify, identityState), `stop.go` (Stop/StopAll/waitForStop/report),
  `lock.go` (Lock/Unlock + filelock wiring). Keep platform `processHandle` files as-is.
- Write down the lock model and ordering in a package doc comment (after BUG-08/09:
  separate launch lock, short store lock, no skip logic).
- Keep the public API of `PIDStore` unchanged.

Checklist
- [ ] Files split as above; no file mixes persistence with stop orchestration.
- [ ] Lock model documented (which lock protects what, acquisition order).
- [ ] All pidstore tests pass unchanged; `-race` green.
- [ ] `make lint`, `make fmt-check` clean; cross-builds compile.

---

## REF-04 · Consistent liveness/identity query surface on the store
(R1 REF-10)

Area: `internal/launcher/pidstore.go` (`IsRunning`, `Running`, `All`, `Get`),
callers in `launcher.go` and `main.go`.

About. BUG-07 introduced tri-state liveness semantics; boolean helpers may still
hide the four identity states and callers may reinvent liveness logic.

Problem. `status`, launch refusal and stop can each interpret "running" differently
without a single source of truth.

Recommended implementation.
- Expose `State(name) → identityState` (and a batch variant) as the single source of
  truth; reimplement `IsRunning`/`Running` as thin wrappers with documented semantics.
- Update `status`, launch refusal and stop grouping to use it; remove ad-hoc
  `identityStateOf` calls from callers.

Checklist
- [ ] One query surface; callers no longer call `identityStateOf` ad hoc.
- [ ] `status`/refusal/stop semantics documented and tested.
- [ ] All pidstore/launcher/CLI tests pass; `-race` green.

---

## REF-05 · Per-run state in the Launcher; callbacks via options
(R2 REF-06)

Area: `internal/launcher/launcher.go`, `api/api.go`.

About. `pids`, `failed`, `skipped` are Launcher fields; BUG-11 patches the reset, but
the shape itself invites the next reuse bug. `OnStart`/`OnStop` setters can race with
a running launch.

Problem. Mutable long-lived state for per-run data; callbacks settable after start.

Recommended implementation.
- Introduce a `runState` created inside `LaunchAll` (under `launchMu`); the Launcher
  keeps only configuration, store, options and the last finished run's snapshot for
  `GetPIDs` (consistent with BUG-13's partial-stop semantics).
- Move callbacks into `Option`s (`WithStartCallback`, `WithStopCallback`); keep the
  setters as deprecated wrappers if API compatibility requires.

Checklist
- [ ] No per-run map survives across `LaunchAll` calls (BUG-11 tests green).
- [ ] Callbacks configured only via options (or setters documented as pre-run only).
- [ ] `-race` green; api tests unchanged.

---

## REF-06 · Config: pure validation and deduplicated loaders
(R1 REF-01 + R1 REF-02 + part of R2 REF-05)

Area: `internal/config/config.go` (`validate`, `Validate`, `AddCommand`, `Load`,
`LoadRaw`, `validateDependencies`, `hasCommand`, `TopologicalOrder`).

About. `validate()` resets and repopulates `c.Warnings` as a side effect (forcing
`AddCommand`'s snapshot/restore hack); `Load` and `LoadRaw` are near-identical;
`validateDependencies` calls `hasCommand` (O(n) scan) per dependency → O(n²) although
a names map already exists in `validate`.

Problem. A "validator" that mutates observable state is surprising; duplicated
loaders drift; quadratic validation is wasteful on large configs.

Recommended implementation.
- Make `validate()` pure: return `([]string, error)` without touching `c.Warnings`;
  callers (`Load`, `LoadRaw`, `AddCommand`) assign warnings explicitly on success only;
  drop the `Warnings` snapshot/restore in `AddCommand` (keep the `Commands` rollback).
- Extract a shared `loadAndValidate(path)`; `Load` adds env expansion + defaults,
  `LoadRaw` does not.
- Pass the existing names map into dependency validation; remove the linear
  `hasCommand` scan from the hot path; iterate `TopologicalOrder` loops by index
  (no whole-struct copies).
- Decide once whether to drop the `TimeoutSeconds = DelaySeconds` alias or make the
  types distinct; document the decision (API compatibility noted).

Checklist
- [ ] `validate()` no longer writes `c.Warnings`; failed `AddCommand` leaves
      `Commands` and `Warnings` unchanged.
- [ ] One shared load path; `Load`/`LoadRaw` behavior identical to before.
- [ ] Dependency validation uses the names map; no behavior change.
- [ ] All config tests pass unchanged; `make lint` clean.

---

## REF-07 · Split `internal/config` into focused files
(R1 REF-03 + part of R2 REF-05)

Area: `internal/config/` (currently one ~29 KB `config.go`).

About. Types, YAML loading, document-separator scanning, duration pre-validation,
validation, editing, env wiring and topological sort share one file.

Problem. Hard to navigate; large blast radius for small changes; agents must load
the whole file to touch one concern.

Recommended implementation.
- Split into `types.go` (Config/Command/HealthCheck/StringOrList/durations),
  `load.go` (shared loader), `parse.go` (unmarshalConfig, duration violations),
  `document.go` (separator scanning), `validate.go`, `edit.go` (Add/Remove/Save),
  `topo.go`. Keep the package API and build tags unchanged.
- Package doc describes the pipeline (parse → validate → expand → defaults).

Checklist
- [ ] No exported behavior change; all tests pass unchanged.
- [ ] Each file has a single clear responsibility and a doc comment; strict parsing
      and multi-document rejection unchanged.
- [ ] `make lint`, `make fmt-check` clean; cross-builds compile.

---

## REF-08 · Replace `buildCommand`'s 11 positional parameters with a struct
(R1 REF-07)

Area: `cmd/launch-maestro-cli/main.go` (`buildCommand`, `parseAddFlags`, `addFlags`).

About. `buildCommand(name, cmdStr, argsStr, delayStr, timeoutStr, detach, shell,
shellPath, envStr, cwd, dependsOnStr)` — easy to misorder, hard to extend.

Problem. Positional boolean/string soup; adding a field touches every call site.

Recommended implementation.
- Pass the existing `addFlags` struct (or a dedicated `commandSpec`) into
  `buildCommand`; group duration parsing and env parsing as small helpers on the struct.

Checklist
- [ ] `buildCommand` takes ≤ 2 parameters; behavior identical.
- [ ] `TestBuildCommand_*` / `TestAddCmd_*` pass unchanged.
- [ ] `make lint` clean (unparam/dogsled satisfied).

---

## REF-09 · Error-taxonomy consolidation and exit-code contract
(R1 REF-08 + residual of R2 REF-04; typed usageError itself landed in BUG-19)

Area: `cmd/launch-maestro-cli/main.go` (classification path),
`internal/launcher` / `internal/config` sentinels.

About. BUG-19 removed string sniffing and introduced the typed `usageError`; the
remaining classification is still spread across helpers and the sentinel definitions
are scattered.

Problem. Agents cannot tell from one place which errors map to exit 2; sentinel
catalogue is undocumented.

Recommended implementation.
- Consolidate into a single `classify(err) → exitCode` function; document the
  usage/operational/interruption contract in one place.
- Catalogue exported sentinels (`ErrPIDStoreLoad`, `ErrCommandNotTracked`,
  `ErrSecondsOutOfRange`, …) in a doc comment; keep internal ones unexported.

Checklist
- [ ] One classification function; no string sniffing anywhere.
- [ ] Exit-code table in README matches the implementation.
- [ ] All CLI tests pass; `make lint` clean.

---

## REF-10 · Split the CLI into per-subcommand files
(R1 REF-06 + R2 REF-01)

Area: `cmd/launch-maestro-cli/` (single ~950-line `main.go`).

About. Ten subcommands, flag wiring, table rendering and helpers share one file;
`absPath + ".pids.json"` is built in four places.

Problem. High cognitive load and merge-conflict surface; every CLI change touches
the same file; agents must parse the whole file for one subcommand.

Recommended implementation.
- One file per subcommand (`init.go`, `add.go`, `remove.go`, `stop.go`, `stop_all.go`,
  `list.go`, `status.go`, `validate.go`, `version.go`), plus `run.go` (main launch),
  `flags.go` (shared `-config` handling), `table.go` (rendering), `main.go` (wiring
  only: global flags, signal context, dispatch, exit codes).
- Introduce one `pidStorePath(configPath)` helper used everywhere.
- Guard `columnWidths` against ragged rows. Keep the `subcommands` dispatch map and
  exit-code contract unchanged.

Checklist
- [ ] `main.go` contains only wiring; each subcommand lives in its own file.
- [ ] One `pidStorePath` helper; no duplicated path construction.
- [ ] All existing CLI tests pass unchanged; exit codes/streams identical; README
      unchanged.
- [ ] `make lint`, `make fmt-check` clean.
- [ ] Scheduled after the CLI bug fixes (BUG-18/19/20) and REF-08/REF-09 are merged.

---

## REF-11 · Public `api` package hygiene
(R2 REF-07)

Area: `api/api.go`.

About. Doc comments point external consumers to `internal/config` ("use config.Load
to inspect warnings"), which they cannot import; `NewRunner` panics on a nil config;
stop results are discarded (the surface completion itself is a FEATURES.md item).

Problem. Misleading docs for the stated GUI use case; avoidable panics.

Recommended implementation.
- Fix doc comments to reference only `api` symbols; describe the load/edit/save flow
  and the single-run vs reusable contract (per BUG-11/REF-05).
- Nil-guard `NewRunner`/`copyConfig` with a clear error or documented panic.
- Prepare (without adding new surface yet) the result-type aliases the api-surface
  feature will expose.

Checklist
- [ ] No `internal/...` references in consumer-facing docs.
- [ ] Nil-config test; existing api tests green.
- [ ] README / `.agents/api-package.md` consistent.

---

## REF-12 · Durable atomic writes
(R2 REF-08)

Area: `internal/config/config.go` (`Save`), `internal/launcher/pidstore.go` (`write`).

About. Both writers do temp-file + rename but never fsync the file or the directory.

Problem. After a power loss the rename can be lost or the file can be empty — for
the PID store this means orphaned processes, the exact failure mode the tool guards
against.

Recommended implementation.
- fsync the temp file before close, rename, then fsync the directory (best-effort on
  Windows, documented); keep 0600 permissions and atomicity; add a short comment
  describing the crash guarantee.

Checklist
- [ ] fsync calls present in both writers; error handling wraps with path.
- [ ] Existing atomic-write/permission tests green; `-race` green.
- [ ] Crash guarantee documented in code and README (one sentence).

---

## REF-13 · Deterministic process-test infrastructure
(R1 REF-11 + R2 REF-09)

Area: `internal/launcher/*_test.go`, `cmd/launch-maestro-cli/main_test.go`,
`.agents/testing-standards.md`.

About. Helpers (`startSleepProcess`, `waitProcessGone`, `processCommandRunning`,
`runShellCommand`, `cleanupSleep100`) are duplicated across files; some tests use
global `pkill -f 'sleep 100'` patterns. Signal tests can race with process startup:
a SIGTERM sent before the shell installs its trap makes the test pass vacuously.
BUGS-phase regression tests implement ready-file waits inline; group-liveness and
lock seams are partial.

Problem. Duplication drifts; global pattern kills are flaky and non-hermetic on
shared CI runners; vacuous signal tests give false confidence.

Recommended implementation.
- Extract shared helpers into `internal/launcher/testutil_test.go` (or a small
  `internal/testutil` package): `startTrappedProcess(t, script)` waits for a
  ready-file touched after `trap` setup; use it in all signal tests; unique per-test
  markers instead of global `pkill -f`; prefer PID-scoped assertions.
- Consolidate seams for group liveness and lock acquisition (options, like the
  existing `WithStartTimeRecheck`) so escalation/lock paths are testable without real
  races; add a termination-matrix table test.
- Document the patterns and the platform-skip convention (`runtime.GOOS` guards) in
  `.agents/testing-standards.md`.

Checklist
- [ ] No duplicated helper bodies; no global `pkill -f` on shared patterns; no fixed
      sleeps for synchronization.
- [ ] All signal-trap tests use the ready-file helper; BUG-01…BUG-05 / BUG-08
      regressions run deterministically (10× repeat green).
- [ ] Tests hermetic; `-race` green on Linux.
- [ ] `.agents/testing-standards.md` updated to reference the shared helpers and seams.

---

## REF-14 · Agent-facing documentation and repository hygiene
(R1 REF-12 + R2 REF-10)

Area: repo root (`analysis-report.md`, `remediation-suggestions.md`),
`.opencode/commands/`, `.qwen/commands/`, `AGENTS.md`, `.agents/*`, `.agents/to-do/*`.

About. Historical review artifacts and superseded to-do lists sit next to live code;
`.opencode/commands/` and `.qwen/commands/` hold byte-identical speckit command files;
AGENTS.md must reflect the post-fix architecture (lock model, unified termination,
per-run state, stream contract, platform capability matrix).

Problem. AI agents read stale documents and reproduce fixed bugs or removed patterns;
duplicated command dirs drift; root-level process artifacts mislead about what is
authoritative.

Recommended implementation.
- Replace `.agents/to-do/BUGS.md` and `FEATURES.md` with the three current merged
  files; archive the old ones under `specs/` (or delete — they are in git history).
  The to-do dir holds exactly the three current files.
- Move `analysis-report.md` / `remediation-suggestions.md` into `specs/` or remove
  them; keep the root for user-facing docs only.
- Document that `.opencode/` and `.qwen/` command dirs are generated mirrors (or
  generate one from the other) so they are not hand-edited independently.
- Audit AGENTS.md and `.agents/*.md` against the code after REF-01/03/05: lock model,
  termination protocol, per-run state, durations, env, shell, defaults. Add a short
  module map (package → responsibility → key files) and a single-source platform
  capability matrix linked from README.

Checklist
- [ ] No stale technical claims in AGENTS.md / `.agents` (verified against code).
- [ ] Root contains no historical review artifacts; to-do dir holds exactly the three
      current files; speckit mirrors documented/generated.
- [ ] Module map present; platform capability matrix exists in one place and matches
      README; cross-links consistent.
- [ ] `make lint` clean (no code change expected).

---

## Execution order and parallelization

### Hard ordering constraints

| Task | Must follow | Reason |
| --- | --- | --- |
| All REF tasks | BUGS.md merged | Refactors must not carry open behavior fixes; avoid rebasing splits against fixes. |
| REF-02, REF-03 | REF-01 | Stop orchestration moves into the unified termination component first. |
| REF-04 | REF-03 (and BUG-07 semantics) | Query surface sits on the split store and tri-state semantics. |
| REF-05 | REF-02 (merge order), BUG-11/BUG-13 | Both restructure `launcher.go`; builds on the state fixes. |
| REF-07 | REF-06 | Pure-validate + dedup logic lands before moving code into files. |
| REF-10 | REF-08, REF-09, BUG-18/19/20 | Struct params + taxonomy land before the `main.go` split. |
| REF-12 | REF-03, REF-07 (merge order) | Touches the split persistence code. |
| REF-13 | REF-01/02/03/05 (merge order) | Tests target the new structure; may start early. |
| REF-14 | last | Final docs audit after all code lands. |

### Recommended tracks (one branch per track)

| Track / branch | Tasks in order | Files owned |
| --- | --- | --- |
| T1 `refactor/termination-core` | REF-01 | `launcher.go` termination, `pidstore.go` stop calls, `sysproc_*`, new `terminate.go` |
| T2 `refactor/launcher-split` | REF-02 | `internal/launcher/launcher*.go` → healthcheck/env/stopgroups |
| T3 `refactor/pidstore-split` | REF-03 → REF-04 | `pidstore*.go` → store/identity/stop/lock |
| T4 `refactor/run-state` | REF-05 | `launcher.go` state, callbacks, `api` options |
| T5 `refactor/config` | REF-06 → REF-07 | `internal/config/*` |
| T6 `refactor/cli` | REF-08 → REF-09 → REF-10 | `cmd/launch-maestro-cli/*` |
| T7 `refactor/api-hygiene` | REF-11 | `api/*` |
| T8 `refactor/durability` | REF-12 | config `Save`, pidstore `write` |
| T9 `refactor/test-infra` | REF-13 | `*_test.go`, testutil, testing docs |
| T10 `chore/agent-docs` | REF-14 | `AGENTS.md`, `.agents/*`, root artifacts, speckit mirrors |

### Safe to run in parallel (different worktree branches)

- Day one after BUGS, fully parallel: T1, T5, T6, T7, T10 (draft) — disjoint files.
  T9 may also start early (helper extraction).
- T2 and T3 start after REF-01 merges; they own different files and run in parallel,
  coordinating the shared `terminate.go` / `identity.go` boundary.
- T4 develops in parallel with T2 but merges after REF-02 (both `launcher.go`).
- T8 merges after T3 and T5 (touches their files; small, easy rebases).
- T9 merges after T1–T4. T10 gets a final re-check pass after everything.

### Merge hotspots

- `internal/launcher/`: REF-01 → REF-02 / REF-03 → REF-04 / REF-05 → REF-12.
- `cmd/launch-maestro-cli/`: REF-08 → REF-09 → REF-10.
- `internal/config/`: REF-06 → REF-07 → REF-12.
- README / `.agents`: many tasks — trivial conflicts; REF-14 last.

### Cross-file dependencies

- FEATURES.md starts after this file is merged (global sequence).
- The api-surface feature builds on REF-11 and REF-04 (and BUG-16/17 fixes).
- The anchors / comment-preserving-edit features build on REF-07's split config package.
- The logging / add-ergonomics / JSON-output / dry-run features build on REF-10's
  per-subcommand CLI files.
- The stop-override / grace-config / pidstore-policy features build on REF-01/03/05.
- When FEATURES.md is merged, reconcile its REF-xx references using the per-task
  source tags above.
