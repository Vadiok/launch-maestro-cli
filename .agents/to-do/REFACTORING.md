# REFACTORING.md — Code quality, atomicity and maintainability (merged)

Reviewed: current `main` (tree `128ced6`), 2026-12-29. Merged from two review drafts;
per-task source tags `(R1 … / R2 …)` map to REFACTORING-1.md / REFACTORING-2.md.
Library tasks (REF-15…REF-18) come from the dependency review.
Goal: make the codebase atomic (one responsibility per file/unit), predictable for
human contributors and AI agents, and remove the structural duplication that caused
the stop-path bugs.

## How to work with this file

- Global definition of done: `make test`, `make lint`, `make fmt-check`,
  `go test -race ./...` green; Windows/macOS cross-builds compile; docs updated.
- Run after BUGS.md is fully merged, before FEATURES.md (global sequence
  BUGS → REFACTORING → FEATURES).
- **CLI behavior must stay identical in this phase.** The user-visible flag contract
  changes only in FEATURES.md (FEA-20).
- **No backward compatibility required.** The project has no external consumers yet:
  Go API signatures (`api`, `internal/...`) may change freely. Update every call site,
  test and doc in the same PR; do not add deprecated wrappers or compat aliases.
- Keep each touched file focused; aim for ≤ ~400 lines per file where practical.
- Do not lower the `go` directive in `go.mod`.
- New dependencies only per REF-18's policy (maintained, GPL-3.0-compatible,
  no cgo, measured size delta).

Guiding principles (AGENTS.md / `.specify/memory/constitution.md`): modular packages,
English-only comments/errors, dependency injection, explicit state, context
propagation, structured logging, table-driven tests.

Note: the typed `usageError` fix (string-prefix sniffing, global `ExitOnError`) is a
defect and lives in BUGS.md (BUG-19); REF-09 only consolidates what remains.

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
redundant double SIGKILL may remain after the bug fixes.

Recommended implementation.
- New `internal/launcher/terminate.go` with one entry point, e.g.
  `terminateTree(ctx, entry, grace, opts)`, used by `waitForCommand`, `runHealthCheck`
  and `PIDStore.Stop`.
- Platform backends expose only policy-free primitives (`signalGroup`,
  `forceKillGroup`, `groupAlive`, `processGone`); the shared layer owns grace, group
  liveness, escalation and identity re-verification.
- Remove leftover 50 ms delivery-vs-exit conflation and the redundant double SIGKILL;
  keep the pinned-handle fast path. Document the protocol in one doc comment.

Checklist
- [ ] One termination implementation; launcher and pidstore call it.
- [ ] All BUG-01…BUG-05 / BUG-24 regression tests pass against the unified code.
- [ ] Termination matrix tests pass on Unix; Windows tests run via FEA-01.
- [ ] Grace/escalation semantics documented in one place; README residual-window
      table accurate.
- [ ] `-race` green; cross-builds compile.

---

## REF-02 · Split `internal/launcher/launcher.go` by concern
(R1 REF-04)

Area: `internal/launcher/launcher.go` (~30 KB).

About. Launch orchestration, command execution/wait, health checks, env building and
stop-grouping share one file.

Problem. Mixed concerns; large blast radius for small changes; agents must load the
whole file to touch one concern.

Recommended implementation.
- Extract `healthcheck.go`, `env.go` (buildEnv/envKeyPolicy), `stopgroups.go`
  (stopGroups/dependencyLevels); `terminate.go` already exists from REF-01. Leave
  `launcher.go` for orchestration + public surface.
- Name magic timings explicitly (`probePollInterval`, `groupTeardownTimeout`, …).

Checklist
- [ ] Behavior identical; all launcher tests pass unchanged.
- [ ] Each file has one responsibility and a file doc comment.
- [ ] `make lint`, `make fmt-check` clean; `-race` green; cross-builds compile.

---

## REF-03 · Split `pidstore.go` by responsibility and document the lock model
(R1 REF-05 + R2 REF-03)

Area: `internal/launcher/pidstore.go` (~32 KB).

About. Persistence, identity verification, stop orchestration and locking live in one
file with subtle mutex interactions.

Problem. The riskiest file in the project; mixing persistence with signal safety makes
reviews and agent edits error-prone; lock-ordering rules are implicit.

Recommended implementation.
- Split into `pidstore.go` (CRUD + public surface), `store.go`
  (Load/parse/write/update/applyBase), `identity.go`, `stop.go`, `lock.go`
  (Lock/Unlock over the `gofrs/flock` wrapper from REF-16). Keep platform
  `processHandle` files as-is.
- Write down the lock model and ordering in a package doc comment (separate launch
  lock, short store lock, no skip logic — per BUG-08/09).
- `PIDStore` signatures may change freely (no external consumers); update call sites.

Checklist
- [ ] Files split as above; no file mixes persistence with stop orchestration.
- [ ] Lock model documented (which lock protects what, acquisition order).
- [ ] All pidstore tests pass; `-race` green.
- [ ] `make lint`, `make fmt-check` clean; cross-builds compile.

---

## REF-04 · Consistent liveness/identity query surface on the store
(R1 REF-10)

Area: `internal/launcher/pidstore.go` (`IsRunning`, `Running`, `All`, `Get`), callers
in `launcher.go` and `main.go`.

About. BUG-07 introduced tri-state liveness semantics; boolean helpers may still hide
the four identity states.

Problem. `status`, launch refusal and stop can each interpret "running" differently
without a single source of truth.

Recommended implementation.
- Expose `State(name) → identityState` (plus a batch variant) as the single source of
  truth; reimplement or remove the boolean helpers as the code requires.
- Update `status`, launch refusal and stop grouping; remove ad-hoc `identityStateOf`
  calls from callers.

Checklist
- [ ] One query surface; no ad-hoc identity checks in callers.
- [ ] `status`/refusal/stop semantics documented and tested.
- [ ] All pidstore/launcher/CLI tests pass; `-race` green.

---

## REF-05 · Per-run state in the Launcher; callbacks via options
(R2 REF-06)

Area: `internal/launcher/launcher.go`, `api/api.go`.

About. `pids`, `failed`, `skipped` are Launcher fields; BUG-11 patches the reset, but
the shape invites the next reuse bug. `OnStart`/`OnStop` setters can race with a run.

Problem. Mutable long-lived state for per-run data; callbacks settable after start.

Recommended implementation.
- Introduce a `runState` created inside `LaunchAll` (under `launchMu`); the Launcher
  keeps only configuration, store, options and the last finished run's snapshot for
  `GetPIDs` (consistent with BUG-13).
- Move callbacks into `Option`s (`WithStartCallback`, `WithStopCallback`) and **remove**
  the setters outright — no deprecated wrappers (no external consumers).

Checklist
- [ ] No per-run map survives across `LaunchAll` calls (BUG-11 tests green).
- [ ] Callbacks configurable only via options; setters removed, call sites updated.
- [ ] `-race` green; api tests updated and green.

---

## REF-06 · Config: pure validation and deduplicated loaders
(R1 REF-01 + R1 REF-02 + part of R2 REF-05)

Area: `internal/config/config.go` (`validate`, `Validate`, `AddCommand`, `Load`,
`LoadRaw`, `validateDependencies`, `hasCommand`, `TopologicalOrder`).

About. `validate()` resets and repopulates `c.Warnings` as a side effect (forcing
`AddCommand`'s snapshot/restore hack); `Load` and `LoadRaw` are near-identical;
dependency validation scans names linearly → O(n²).

Problem. A "validator" that mutates observable state is surprising; duplicated loaders
drift; quadratic validation is wasteful.

Recommended implementation.
- Make `validate()` pure: return `([]string, error)`; callers assign warnings on
  success only; drop the `Warnings` snapshot/restore in `AddCommand`.
- Extract a shared `loadAndValidate(path)`; `Load` adds env expansion + defaults.
- Pass the names map into dependency validation; iterate `TopologicalOrder` by index.
- Decide the `TimeoutSeconds = DelaySeconds` alias once: keep or make the types
  distinct. Breaking the alias is allowed — document the decision.

Checklist
- [ ] `validate()` no longer writes `c.Warnings`; failed `AddCommand` changes nothing.
- [ ] One shared load path; `Load`/`LoadRaw` behavior identical.
- [ ] Dependency validation uses the names map.
- [ ] Duration-type decision recorded; all config tests pass; `make lint` clean.

---

## REF-07 · Split `internal/config` into focused files
(R1 REF-03 + part of R2 REF-05)

Area: `internal/config/` (one ~29 KB `config.go`), after REF-15.

About. Types, loading, document-separator scanning, duration pre-validation,
validation, editing, env wiring and topological sort share one file.

Problem. Hard to navigate; large blast radius; agents must load the whole file.

Recommended implementation.
- Split into `types.go`, `load.go`, `parse.go`, `document.go`, `validate.go`,
  `edit.go`, `topo.go`. Package doc describes the pipeline
  (parse → validate → expand → defaults).
- Use the maintained YAML import path from REF-15 throughout.

Checklist
- [ ] No CLI behavior change; all tests pass unchanged.
- [ ] One responsibility per file with a doc comment; strict parsing and
      multi-document rejection unchanged.
- [ ] `make lint`, `make fmt-check` clean; cross-builds compile.

---

## REF-08 · Replace `buildCommand`'s 11 positional parameters with a struct
(R1 REF-07)

Area: `cmd/launch-maestro-cli/main.go` (`buildCommand`, `parseAddFlags`, `addFlags`).

About. An 11-argument positional constructor — easy to misorder, hard to extend.

Problem. Positional boolean/string soup; every new field touches all call sites.

Recommended implementation. Pass the `addFlags` struct (or a dedicated `commandSpec`);
group duration/env parsing as small helpers on it.

Checklist
- [ ] `buildCommand` takes ≤ 2 parameters; behavior identical.
- [ ] `TestBuildCommand_*` / `TestAddCmd_*` pass.
- [ ] `make lint` clean (unparam/dogsled satisfied).

---

## REF-09 · Error-taxonomy consolidation and exit-code contract
(R1 REF-08 + residual of R2 REF-04; typed usageError landed in BUG-19)

Area: `cmd/launch-maestro-cli/main.go`, `internal/launcher` / `internal/config` sentinels.

About. BUG-19 removed string sniffing; classification is still spread across helpers
and the sentinel definitions are scattered.

Problem. Agents cannot tell from one place which errors map to exit 2.

Recommended implementation.
- One `classify(err) → exitCode` function; document the usage/operational/interruption
  contract in one place.
- Catalogue exported sentinels in a doc comment; keep internal ones unexported.
- Keep the classification independent of the flag library so FEA-20 (pflag) only
  changes where parse errors are wrapped, not how they are classified.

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

Problem. High cognitive load and merge-conflict surface; agents must parse the whole
file for one subcommand.

Recommended implementation.
- One file per subcommand (`init.go`, `add.go`, `remove.go`, `stop.go`, `stop_all.go`,
  `list.go`, `status.go`, `validate.go`, `version.go`), plus `run.go`, `flags.go`,
  `table.go`, and `main.go` for wiring only.
- One `pidStorePath(configPath)` helper everywhere; guard `columnWidths` against
  ragged rows. Keep the dispatch map and exit codes unchanged.
- Isolate flag registration in `flags.go` so FEA-20's migration touches one file per
  subcommand plus the shared helper.

Checklist
- [ ] `main.go` contains only wiring; one file per subcommand.
- [ ] One `pidStorePath` helper; no duplicated path construction.
- [ ] All CLI tests pass unchanged; exit codes/streams identical; README unchanged.
- [ ] `make lint`, `make fmt-check` clean.

---

## REF-11 · Public `api` package hygiene
(R2 REF-07)

Area: `api/api.go`.

About. Doc comments point consumers to `internal/config`, which they cannot import;
`NewRunner` panics on a nil config; stop results are discarded (surface completion is
FEA-03).

Problem. Misleading docs for the stated GUI use case; avoidable panics.

Recommended implementation.
- Fix doc comments to reference only `api` symbols; describe the load/edit/save flow
  and the run contract (per BUG-11/REF-05).
- Nil-guard `NewRunner`/`copyConfig` with a clear error or documented panic.
- Reshape signatures freely now (no consumers): make the shapes FEA-03 needs instead
  of adding parallel compat entry points.

Checklist
- [ ] No `internal/...` references in consumer-facing docs.
- [ ] Nil-config test; api tests updated and green.
- [ ] README / `.agents/api-package.md` consistent.

---

## REF-12 · Durable atomic writes (and the `renameio` decision)
(R2 REF-08 + dependency review)

Area: `internal/config` (`Save`), `internal/launcher` store (`write`).

About. Both writers do temp-file + rename but never fsync the file or the directory.
`google/renameio/v2` implements the correct sequence and is a candidate to replace
the hand-rolled code.

Problem. After a power loss the rename can be lost or the file can be empty — for the
PID store this means orphaned processes, the exact failure mode the tool guards against.

Recommended implementation.
- **Recommended: implement fsync manually** (~30 lines in two places): fsync the temp
  file before close → rename → fsync the directory (best-effort on Windows). Keep
  `0600` and atomicity; document the crash guarantee in one comment.
- Rationale for not adopting `renameio`: it **exports no functions on Windows** (the
  authors consider correct atomic writes impossible there), and v2 applies umask to
  the mode (exact `0600` would need `IgnoreUmask()`). Windows is first-class here, so
  adoption would mean a build-tag split for ~30 lines.
- If the team nevertheless prefers the library: Unix-only build tags wrapping
  `renameio.WriteFile(..., renameio.IgnoreUmask())`, Windows keeps the manual path.
  Record the decision either way.

Checklist
- [ ] Decision recorded (manual fsync vs library) with the Windows rationale.
- [ ] fsync of file and directory present in both writers; errors wrapped with path.
- [ ] Existing atomic-write/permission tests green; `-race` green.
- [ ] Crash guarantee documented in code and README (one sentence).
- [ ] If the library was adopted: size delta measured per REF-18.

---

## REF-13 · Deterministic process-test infrastructure
(R1 REF-11 + R2 REF-09)

Area: `internal/launcher/*_test.go`, `cmd/launch-maestro-cli/main_test.go`,
`.agents/testing-standards.md`.

About. Helpers are duplicated across files; some tests use global `pkill -f 'sleep 100'`
patterns. Signal tests can race with startup: SIGTERM before the trap is installed
makes a test pass vacuously. Group-liveness and lock seams are partial.

Problem. Duplication drifts; global pattern kills are flaky and non-hermetic on shared
CI runners; vacuous signal tests give false confidence.

Recommended implementation.
- Shared helpers (`internal/launcher/testutil_test.go` or `internal/testutil`):
  `startTrappedProcess(t, script)` waits for a ready-file touched after `trap` setup;
  unique per-test markers instead of global `pkill -f`; PID-scoped assertions.
- Consolidate seams for group liveness and lock acquisition (options, like
  `WithStartTimeRecheck`); add a termination-matrix table test.
- Document the patterns and the platform-skip convention in `.agents/testing-standards.md`.

Checklist
- [ ] No duplicated helper bodies; no global `pkill -f`; no fixed sleeps for sync.
- [ ] All signal-trap tests use the ready-file helper; BUG-01…05 / BUG-08 regressions
      deterministic (10× repeat green).
- [ ] `-race` green on Linux; testing standards doc updated.

---

## REF-14 · Agent-facing documentation and repository hygiene
(R1 REF-12 + R2 REF-10)

Area: repo root (the historical `analysis-report.md` and
`remediation-suggestions.md` were deleted; see git history),
`.opencode/commands/`, `.qwen/commands/`, `AGENTS.md`, `.agents/*`, `.agents/to-do/*`.

About. Historical review artifacts sit next to live code; the two speckit command dirs
are byte-identical mirrors; AGENTS.md must reflect the post-fix architecture and the
new dependency policy.

Problem. AI agents read stale documents and reproduce fixed bugs or removed patterns.

Recommended implementation.
- Replace `.agents/to-do/*` with the three current merged files; archive or delete the
  old ones (git history keeps them).
- Move root review artifacts into `specs/` or remove them.
- Document that `.opencode/` and `.qwen/` command dirs are generated mirrors.
- Audit AGENTS.md / `.agents/*` against the code: lock model, termination protocol,
  per-run state, durations, env, shell, defaults, **dependency policy (REF-18)**.
  Add a module map (package → responsibility → key files) and a single-source platform
  capability matrix linked from README.

Checklist
- [ ] No stale technical claims in AGENTS.md / `.agents` (verified against code).
- [ ] Root has no historical review artifacts; to-do dir holds exactly the three files.
- [ ] Module map, platform matrix and dependency policy present and cross-linked.
- [ ] `make lint` clean.

---

## REF-15 · Migrate to the maintained YAML fork
(dependency review)

Area: `go.mod`, every file importing `gopkg.in/yaml.v3` (`internal/config`, tests).

About. `gopkg.in/yaml.v3 v3.0.1` is the current parser. The upstream go-yaml repository
was archived in April 2025 and is unmaintained. The YAML organization maintains the
official drop-in fork `go.yaml.in/yaml/v3` (API declared stable, same code base,
MIT/Apache-2.0).

Problem. Depending on an archived parser means no security or correctness fixes; it is
also the foundation for the upcoming node-based features (FEA-08 anchors, FEA-09
comment-preserving edits), which must not be built on a dead upstream.

Recommended implementation.
- Replace the import path everywhere; `go mod tidy`; keep the same API usage
  (`Decoder.KnownFields`, `yaml.Node`, `UnmarshalYAML`).
- No behavior change intended: strict parsing, multi-document rejection, duration
  pre-validation and `StringOrList` semantics stay identical.
- Run the full config suite as the migration gate; if any decoding difference appears,
  record it explicitly rather than silently adapting tests.

Checklist
- [ ] `go list -m all` no longer lists `gopkg.in/yaml.v3`; the fork is a direct dep.
- [ ] All config/CLI tests pass unchanged (no test rewritten to accommodate a diff).
- [ ] `make lint`, `-race` green; cross-builds compile.
- [ ] Binary size delta measured per REF-18 (expected ≈ 0).
- [ ] Dependency policy entry updated (REF-18); README/NOTICE/license notes if needed.

---

## REF-16 · Replace hand-rolled file locking with `gofrs/flock`
(dependency review)

Area: `internal/launcher/filelock_unix.go`, `filelock_windows.go`,
`filelock_other.go`, store locking (`Lock`/`Unlock`/`update`).

About. Three platform files implement `flock`/`LockFileEx` by hand, including the
unsupported-platform stub. `gofrs/flock` (BSD-3, actively maintained, only depends on
`golang.org/x/sys`, which is already a direct dependency) provides the same primitive
plus a non-blocking `TryLock`.

Problem. Hand-written platform locking is code we must maintain and test on three
OSes; the ctx-aware acquisition (BUG-08) and the graceful degradation (BUG-09) are
easier and safer on top of a maintained `TryLock` primitive.

Recommended implementation.
- Delete `filelock_*.go`; wrap `flock.New(path)` in the store's lock layer
  (`lock.go` after REF-03): `TryLock` + retry loop honoring `ctx.Done()` for the launch
  lock; short store lock unchanged in policy.
- Preserve the BUG-08/BUG-09 **policies** exactly: separate launch/store lock files,
  interruptible acquisition, warn-and-continue when locking is unavailable (the
  library returns a runtime error on unsupported platforms — map it to the same
  degraded path).
- Keep the acquisition seam so the failure path stays testable on Linux.
- Verify the library's in-process semantics for two instances on the same path and
  document them (do not assume; the old `launchLockHeld` skip must not come back).

Checklist
- [ ] `filelock_*.go` removed; one wrapper over `gofrs/flock`.
- [ ] BUG-08 tests green: concurrent `stop-all`/`status` complete during a long launch;
      canceled context aborts acquisition promptly.
- [ ] BUG-09 test green: injected/real lock failure → warning + launch proceeds.
- [ ] Two-instances-same-path behavior verified and documented; no self-deadlock.
- [ ] `-race` green; Linux/macOS/Windows builds and tests pass (Windows via FEA-01).
- [ ] Size delta measured per REF-18 (expected tens–hundreds of KB).

---

## REF-17 · Use `golang.org/x/sync/errgroup` for parallel orchestration
(dependency review)

Area: `internal/launcher` (`stopGroups`, `dependencyLevels`, launch fan-out).

About. Parallel stop of one dependency level and parallel command launch are wired
with hand-rolled WaitGroups, channels and error collection. `errgroup` is maintained
by the Go team, tiny, and expresses exactly this pattern.

Problem. Boilerplate goroutine lifecycle code is easy to get wrong (leaks, missed
cancellation) and obscures the actual orchestration logic.

Recommended implementation.
- Use `errgroup.WithContext` for goroutine lifecycle and cancellation in stop levels
  and launch fan-out; `SetLimit` if a concurrency cap is ever needed.
- **Preserve the existing error contract**: the tool reports aggregated, deterministic
  messages (named skipped/failed commands), not "first error wins". Keep the existing
  aggregation structures for reporting and use errgroup for lifecycle; sort names
  where order matters.
- Do not introduce cancellation semantics that stop siblings earlier than today.

Checklist
- [ ] errgroup used for lifecycle; no hand-rolled WaitGroup/channel plumbing left in
      these paths.
- [ ] All interruption/aggregation tests pass with byte-identical messages.
- [ ] No goroutine leaks (`-race`, goleak-style assertion or repeated runs).
- [ ] Size delta measured per REF-18 (expected tens of KB).

---

## REF-18 · Dependency policy, size budget and measurement
(dependency review)

Area: `.agents/dependency-policy.md` (new), `AGENTS.md`, `Makefile`, optional CI report.

About. The project deliberately has three direct dependencies. Library adoption must
stay a conscious decision, not accretion, and binary size must be measured rather than
guessed.

Problem. Without written criteria and a baseline, every new task can add a dependency
"because it is convenient", and size regressions go unnoticed until release.

Recommended implementation.
- Write `.agents/dependency-policy.md`: acceptance criteria (actively maintained; license
  compatible with GPL-3.0; pure Go/no cgo; minimal transitive deps; replaces more code
  than it adds; does not change documented contracts), the current accepted set, and
  the **rejected** set with reasons:
  `spf13/cobra` (≈ +1.3–2 MB, replaces working dispatch; revisit only if shell
  completions become a goal — `pflag` alone is evaluated in FEA-20),
  `mvdan.cc/sh/v3` (full shell parser for ~40 lines of quoting; Windows `cmd.exe`
  escaping still ours), `shirou/gopsutil/v4` (≈ +2–3 MB, extra deps, provides neither
  pidfd pinning nor verify-before-signal), `drone/envsubst` (unmaintained since 2021;
  changes the documented `${VAR:=}`/`${VAR:+}`/`$$` contract),
  `olekukonko/tablewriter` (std `text/tabwriter` suffices),
  `google/renameio/v2` (no Windows exports — see REF-12).
- Add a size baseline + measurement path: `make size` building with
  `-ldflags="-s -w"` for linux/amd64 (and windows/amd64), reporting bytes; document
  `go tool nm -size` / go-size-analyzer for per-package attribution. Record the
  baseline in the doc; require a measured delta in every dependency-touching PR.
- Set an explicit budget for this phase: the accepted set (REF-15/16/17) should add
  ≈ 0.1–0.2 MB total; anything beyond that needs a recorded justification.
- Optional: `govulncheck` in CI (coordinate with FEA-02's release gate).

Checklist
- [ ] `.agents/dependency-policy.md` exists with criteria, accepted set, rejected set +
      reasons; linked from AGENTS.md.
- [ ] `make size` works and the baseline is recorded (uncompressed, `-s -w`).
- [ ] Every library task (REF-15/16/17, REF-12 if adopted, FEA-20) reports a measured
      delta against the baseline.
- [ ] Total delta of the accepted set within the recorded budget, or justified.
- [ ] Licenses verified compatible with GPL-3.0; no cgo introduced.
- [ ] `make lint` clean.

---

## Execution order and parallelization

### Hard ordering constraints

| Task | Must follow | Reason |
| --- | --- | --- |
| All REF tasks | BUGS.md merged | Refactors must not carry open behavior fixes. |
| REF-18 | — (first) | Policy + size baseline must exist before any dependency change. |
| REF-15 | REF-18 | Migration measured against the baseline. |
| REF-06, REF-07 | REF-15 | Config work builds on the maintained YAML import path. |
| REF-16 | REF-18; BUG-08/09 merged | Swaps the primitive under the fixed locking policy. |
| REF-03 | REF-01, REF-16 | Stop orchestration moves to the unified component; `lock.go` wraps flock. |
| REF-02, REF-17 | REF-01 | Termination unified first; errgroup lands with the launcher restructure. |
| REF-04 | REF-03 (and BUG-07 semantics) | Query surface sits on the split store. |
| REF-05 | REF-02 (merge order), BUG-11/13 | Both restructure `launcher.go`. |
| REF-10 | REF-08, REF-09, BUG-18/19/20 | Struct params + taxonomy before the split. |
| REF-12 | REF-03, REF-07 (merge order) | Touches the split persistence code. |
| REF-13 | REF-01/02/03/05 (merge order) | Tests target the new structure; may start early. |
| REF-14 | last | Final docs audit, including the dependency policy. |

### Recommended tracks (one branch per track)

| Track / branch | Tasks in order | Files owned |
| --- | --- | --- |
| T0 `chore/dependency-policy` | REF-18 | `.agents/dependency-policy.md`, AGENTS.md, Makefile |
| T1 `refactor/termination-core` | REF-01 | launcher termination, pidstore stop calls, `sysproc_*`, `terminate.go` |
| T2 `refactor/launcher-split` | REF-17 → REF-02 | launcher orchestration → healthcheck/env/stopgroups |
| T3 `refactor/pidstore` | REF-16 → REF-03 → REF-04 | `filelock_*` removal, pidstore split, query surface |
| T4 `refactor/run-state` | REF-05 | launcher state, callbacks, api options |
| T5 `refactor/config` | REF-15 → REF-06 → REF-07 | `go.mod`, `internal/config/*` |
| T6 `refactor/cli` | REF-08 → REF-09 → REF-10 | `cmd/launch-maestro-cli/*` |
| T7 `refactor/api-hygiene` | REF-11 | `api/*` |
| T8 `refactor/durability` | REF-12 | config `Save`, store `write` |
| T9 `refactor/test-infra` | REF-13 | `*_test.go`, testutil, testing docs |
| T10 `chore/agent-docs` | REF-14 | AGENTS.md, `.agents/*`, root artifacts, speckit mirrors |

### Safe to run in parallel (different worktree branches)

- Day one after BUGS: T0, T1, T5 (REF-15), T6, T7, T9 (helper extraction), T10 (draft)
  — disjoint files. REF-16 (in T3) may also start day one: it touches only lock files.
- T2 starts after REF-01 merges; T3's split (REF-03) after REF-01 + REF-16.
- T4 develops in parallel with T2 but merges after REF-02 (both `launcher.go`).
- T8 merges after T3 and T5. T9 merges after T1–T4. T10 gets a final re-check pass.
- REF-15 and REF-16 both touch `go.mod`/`go.sum`: trivial conflicts, merge sequentially.

### Merge hotspots

- `go.mod` / `go.sum`: REF-15 → REF-16 → REF-17.
- `internal/launcher/`: REF-01 → REF-16/REF-02/REF-03 → REF-04/REF-05 → REF-17 → REF-12.
- `cmd/launch-maestro-cli/`: REF-08 → REF-09 → REF-10.
- `internal/config/`: REF-15 → REF-06 → REF-07 → REF-12.
- README / `.agents`: many tasks — trivial conflicts; REF-14 last.

### Cross-file dependencies

- FEATURES.md starts after this file is merged (global sequence).
- FEA-20 (GNU-style flags + pflag) builds on REF-10's `flags.go` isolation and REF-09's
  classification, and must report its size delta against REF-18's baseline.
- FEA-08/FEA-09 (anchors, comment-preserving edits) build on REF-15 + REF-07 and must
  preserve REF-12's durability guarantees.
- FEA-03 (api surface) builds on REF-11 and REF-04 (and BUG-16/17).
- FEA-11/FEA-12/FEA-13/FEA-14 build on REF-01/03/05 and the flock-based locking.
