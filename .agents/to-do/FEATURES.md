# FEATURES.md — Enhancements, hardening and tooling improvements (merged)

Reviewed: current `main` (tree `128ced6`), 2026-12-29. Merged from two review drafts;
per-task source tags `(F1 … / F2 …)` map to the input drafts (FEATURES-1.md /
FEATURES-2.md). All BUG-xx / REF-xx references below use the **merged** BUGS.md
(25 tasks) and REFACTORING.md (14 tasks) numbering, not the draft numbers.

Disposition of the previous `.agents/to-do/FEATURES.md`:
- Kept (still valid on `main`): CI matrix, release gate, api surface, logging flags,
  YAML anchors, comment-preserving edits, add ergonomics, status batching,
  PID fail-fast, Docker variant.
- Removed: lowering the `go` directive — out of scope by owner decision. Do not re-propose.
- Moved: CLI structure refactor → REFACTORING.md (REF-10).
- Added: batch `--force-unverified`, Windows Job Objects, `--dry-run`, command output
  capture (non-detached + detached), early-exit readiness failure, env expansion in
  health-check probes, configurable grace periods, JSON output.

**Out of scope for this project (do not propose):** process supervision / restart
policies (this is a launcher, not a supervisor); lowering the Go version.

## How to work with this file

- One task = one branch = one PR unless noted otherwise.
- A task is done only when every checkbox is ticked.
- Global definition of done: `make test`, `make lint`, `go test -race ./...` green;
  Windows/macOS cross-builds compile; README / `.agents` docs updated for
  user-visible changes.
- Execution phase: run **after BUGS.md and REFACTORING.md are fully merged**
  (global sequence BUGS → REFACTORING → FEATURES).
- Do **not** lower the `go` directive in `go.mod`.
- Numbering follows execution themes (CI/release → api → CLI UX → config →
  stop/store policy → launcher run/health/output → Windows → Docker); priority is
  carried by the label and the execution plan.

Priority: **High** — unblocks verification or release safety; **Medium** — clear
user/consumer value or orphan prevention; **Low** — polish and hygiene.

---

## FEA-01 · High · Run tests on Windows and macOS in CI
(F1 FEA-01 + F2 FEA-01)

Area: `.github/workflows/ci.yml`.

About. Tests run only on `ubuntu-latest`, while the riskiest code is
platform-specific: `taskkill` trees, `cmd.exe`/`CommandLineToArgvW` quoting, darwin
sysctl start time, the Windows graceful-stop path (BUG-24) and the exit-code-259
liveness pitfall (BUG-25).

Problem. Windows/macOS-tagged tests never execute in CI; cross-build only compiles.
BUG-24 / BUG-25 and FEA-18 cannot be fully verified without this.

Recommended implementation. Extend the test job to a matrix (`ubuntu-latest`,
`macos-latest`, `windows-latest`); enable `-race` where supported; keep module/build
caching on all three OSes; keep total CI time reasonable.

Acceptance checklist
- [ ] Test matrix covers Linux, macOS, Windows; platform-tagged tests actually run.
- [ ] Windows-tagged tests (`shell_windows_test.go`, `shellcmd_windows_test.go`, …)
      run and pass.
- [ ] `-race` enabled where supported; documented where not.
- [ ] Caching works on all three OSes; CI time stays reasonable.
- [ ] A deliberately failing platform-specific test is caught by the matrix (one-off check).

---

## FEA-02 · High · Release workflow: test gate, UPX decision, provenance
(F1 FEA-02 + F2 FEA-02)

Area: `.github/workflows/release.yml`, `Makefile` (release targets).

About. The release workflow runs no tests/lint on the tag (only local `make release`
does); UPX `--best` on Linux binaries frequently triggers antivirus false positives;
checksums exist but there is no build provenance.

Problem. A tag pushed directly can release broken binaries; users cannot verify
artifact origin.

Recommended implementation. Add a gate job that reuses the CI test workflow (shared
reusable workflow) before build; remove UPX or make it opt-in via an explicit
workflow input (decision recorded); add `actions/attest-build-provenance` (or
equivalent) for released artifacts; keep checksum generation.

Acceptance checklist
- [ ] Tests + lint gate the release on tag push.
- [ ] UPX removed or opt-in; decision recorded in workflow/README.
- [ ] Build provenance attestation added; checksums preserved.
- [ ] Dry-run verified: gate fails on a broken test, artifacts attest on success.
- [ ] Release notes updated.

---

## FEA-03 · Medium · Complete the public `api` surface for the GUI use case
(F1 FEA-03 + F2 FEA-03)

Area: `api/api.go`, `api/api_test.go` (builds on REF-04 and REF-11).

About. External consumers (the stated Wails GUI goal) cannot query process status:
the CLI reaches into `launcher.NewPIDStore` directly (internal). `api.Validate`
discards warnings and its doc points consumers to `internal/config`, which they
cannot import. `Runner.Stop`/`StopAll` discard `StopResult`, so callers cannot
distinguish "stopped" from "left untouched".

Problem. The GUI use case cannot be met without reaching into `internal/`, which is
impossible for external modules.

Recommended implementation. Add `Runner.Status()` / `Runner.Running()` built on
REF-04's query surface, with api-level types (no internal exposure); return api-level
stop result/report types (stopped / gone / left-untouched counts); expose warnings
(`ValidateWithWarnings` or a documented breaking change to `Validate`); keep doc
comments referencing only `api` symbols (REF-11); add a compile-only example from
outside the module. Depends on BUG-16/BUG-17 (defaults + launch guard) being merged.

Acceptance checklist
- [ ] `Status()`/`Running()` and typed stop results available without internal imports.
- [ ] Warnings obtainable via the public API; docs reference only `api`.
- [ ] Tests cover the new methods; external compile-only example exists.
- [ ] README / `.agents/api-package.md` updated.

---

## FEA-04 · Medium · Configurable logging and a single warning stream
(F1 FEA-04 + F2 FEA-04)

Area: `cmd/launch-maestro-cli/` (post REF-10), `internal/logger`, subcommand output.

About. `logger` supports level/format/options but the CLI exposes none of it.
Warnings go to stdout in `add`/`validate` but to stderr (slog) in `run`/`stop`.

Problem. Inconsistent streams break scripting; debug logging (needed to inspect full
command lines after the log-redaction fix from the previous review) is unreachable
from the CLI.

Recommended implementation. Wire global `-log-level` and `-log-format` flags into
`logger.New` (defaults unchanged); reject unknown values with a usage error (exit 2,
per the REF-09 taxonomy) instead of silently falling back to JSON; route **all**
warnings to stderr in every subcommand, stdout carries only result output.

Acceptance checklist
- [ ] Flags wired; defaults unchanged; invalid values rejected with exit 2.
- [ ] Every subcommand: warnings on stderr, results on stdout (tests capture both
      streams and assert placement).
- [ ] README documents the flags and the stream contract.
- [ ] The log-redaction fix from the previous review stays intact: no secret values
      at Info level (existing redaction tests green).

---

## FEA-05 · Medium · `add` ergonomics: repeatable `--env`, command-name charset validation
(F1 FEA-07 + F2 FEA-07)

Area: `cmd/launch-maestro-cli/add.go` (post REF-10), `internal/config` validation.

About. `--env "OPTS=a,b"` is impossible (comma is the separator with no escaping).
Nothing forbids commas/whitespace/control characters in command names, which
`depends_on` (comma-split) can then never reference.

Problem. Legitimate env values and dependency references cannot be expressed via `add`.

Recommended implementation. Make `--env KEY=VAL` repeatable (`flag.Var`), values may
contain commas; keep the legacy comma-split form with a deprecation warning
(decision documented). `add` rejects names containing commas/whitespace/control
characters; `validate` **warns** on legacy names (non-breaking for existing configs
— merged decision, F2 approach). Coordinate with BUG-20 (whitespace trimming).

Acceptance checklist
- [ ] Repeated flags and comma-containing values work; legacy form warned.
- [ ] Invalid names rejected by `add`, warned by `validate` (tests).
- [ ] Backward compatibility decided and documented.
- [ ] README `add` flag table updated.

---

## FEA-06 · Medium · Machine-readable output for `status` and `list`
(F1 FEA-09 + F2 FEA-15)

Area: `cmd/launch-maestro-cli/status.go`, `list.go`, `api`.

About. `status`/`list` print human tables only; the GUI and scripts must scrape them.

Problem. No machine-readable output; the table format is not a stable contract.

Recommended implementation. Add `-o json` on `status` and `list` (merged decision:
`-o json` for extensibility; F1 proposed `--json` — finalize one form in the PR and
document it). Stable, documented schema: status → name/pid/state; list → command
settings **as written** (`LoadRaw`, per BUG-18 — never expanded secrets). Reuse the
FEA-03 api types where possible; results on stdout, warnings on stderr (FEA-04);
default table output byte-identical.

Acceptance checklist
- [ ] JSON schema documented and covered by golden tests.
- [ ] Default output byte-identical; exit codes unchanged.
- [ ] Stream placement asserted (results stdout, warnings stderr).
- [ ] `list` JSON shows placeholders, not resolved env values.
- [ ] README documents the flag and schema.

---

## FEA-07 · Low · `--dry-run` / launch plan preview
(F1 FEA-15)

Area: `cmd/launch-maestro-cli/run.go`, `internal/config` (`TopologicalOrder`).

About. There is no way to see what a launch would do (order, delays, detach, health
checks) without starting processes.

Problem. Operators cannot preview or review a launch plan before running it.

Recommended implementation. Add a `--dry-run` flag to the main command that prints
the resolved launch plan (topological order, per-command delay/timeout/detach/health)
without starting anything; reuse `Order`. Render command lines as written (never
expanded values — same secret-safety rule as BUG-18). No PID store writes.

Acceptance checklist
- [ ] `--dry-run` prints the plan and starts no process.
- [ ] Order matches `TopologicalOrder`; no PID store mutation.
- [ ] No expanded secret values in the plan output.
- [ ] Tests assert no processes started and no store writes.
- [ ] README documents the flag.

---

## FEA-08 · Medium · Support YAML anchors/aliases in `StringOrList`
(F1 FEA-05 + F2 FEA-06)

Area: `internal/config` (`StringOrList.UnmarshalYAML` — used by `args`, `depends_on`,
`health_check.command`), post REF-07.

About. `AliasNode` is explicitly rejected, so natural YAML reuse (`args: *common_args`)
fails although anchors are a core YAML feature.

Problem. Anchored reuse is impossible for `args`, `depends_on`, `health_check.command`.

Recommended implementation. Decode the alias target (scalar and sequence anchors);
invalid targets produce the existing clear type error; recursive aliases fail safely
with a clear error (no hang/panic). Lands **before** FEA-09 so the node-based writer
is built with aliases in mind.

Acceptance checklist
- [ ] Anchored args / depends_on / health-check command work (tests).
- [ ] Invalid targets give the existing type error; recursive aliases fail safely.
- [ ] README documents anchor support.

---

## FEA-09 · Medium · Comment-preserving config edits
(F1 FEA-06 + F2 FEA-05)

Area: `internal/config` (`Save`, `AddCommand`, `RemoveCommand`), `init` path, post REF-07.

About. `Save` re-marshals the whole config, so `add`/`remove`/`init` destroy comments,
key order and anchors in user-edited files.

Problem. Hand-maintained configs are silently rewritten by editing commands.

Recommended implementation. Perform surgical edits via `yaml.Node`, preserving
comments, order and anchors of untouched parts (byte-identical); new files keep a
clean deterministic format; preserve atomic write (temp + rename), `0600`
permissions and the fsync durability guarantees from REF-12; keep strict parsing
(`KnownFields`) and multi-document rejection unchanged.

Acceptance checklist
- [ ] Round-trip tests with a commented, anchored fixture: untouched parts byte-identical.
- [ ] New files (init/add to empty) keep a clean deterministic format.
- [ ] Atomicity, `0600` and fsync behavior preserved.
- [ ] Strict parsing and multi-document rejection unchanged.
- [ ] Lands after FEA-08 (writer handles aliases from day one).

---

## FEA-10 · Low · Env expansion in `health_check.command`
(F2 FEA-16)

Area: `internal/config` (`resolveEnvVars`).

About. `$VAR`/`${VAR}` expand in `cmd`, `args`, `cwd` and `env` values — but not in
probe commands, so `pg_isready -p $PORT` cannot be written.

Problem. Probes cannot reuse the command's environment configuration.

Recommended implementation. Expand `health_check.command` with the same expander
(same missing/unsupported-form warnings, same `${VAR:?}` failure), warnings
attributed to the command; document the extended scope in README.

Acceptance checklist
- [ ] Tests: probe references resolve against the env map and process env.
- [ ] `${VAR:?}` in a probe fails the config; warnings attributed to the command.
- [ ] README expansion scope updated.

---

## FEA-11 · Medium · `--force-unverified` for `stop-all` and `-restart`
(F1 FEA-08)

Area: `cmd/launch-maestro-cli/stop_all.go`, `run.go`, `internal/launcher`
(`StopAll`/`StopOptions`).

About. Only `stop` accepts `--force-unverified`. After BUG-06/BUG-07, `-restart` and
`stop-all` refuse to touch unverifiable-but-alive entries, but the operator has no
batch escape hatch — they must stop each stuck command by name.

Problem. The new safe refusals have no batch override; recovery is tedious.

Recommended implementation. Add `--force-unverified` to `stop-all` and propagate
`StopOptions.AllowUnverified` through `StopAll`; allow `-restart` to accept it (or a
documented equivalent) so a restart can proceed after the loud per-process warning.
Keep the default safe (no override). Land early in this phase — the BUG-06/BUG-07
refusal messages point operators here.

Acceptance checklist
- [ ] `stop-all --force-unverified` signals unverifiable entries after a loud warning.
- [ ] `-restart` can proceed with the override; default behavior unchanged.
- [ ] Tests cover override and default paths; exit codes documented.
- [ ] README `stop-all` / `-restart` sections updated.

---

## FEA-12 · Medium · Fail-fast policy when a detached PID cannot be persisted
(F1 FEA-12 + F2 FEA-11; priority raised from F1 Low — orphan prevention is the core mission)

Area: `internal/launcher` store (`Put`), `recordProcess`; post BUG-05, REF-01/03/05.

About. If persistence fails, `Put` only warns: the detached process runs untracked —
exactly the orphan scenario the tool exists to prevent.

Problem. Silent loss of trackability after a store write failure.

Recommended implementation. Recommended policy (F2): fail the launch of that command
and terminate the just-started process via the unified verified group kill (REF-01),
naming the command and the store path; dependents are skipped per the existing
fail-fast rules. Alternative (loud warning + non-zero exit) acceptable only if
explicitly chosen and documented. Builds on the launch-time snapshot path (BUG-05).

Acceptance checklist
- [ ] Policy decided and documented in README "PID file" section; implementation matches.
- [ ] Failure names the command and the store path.
- [ ] Test with an unwritable store location covers the chosen policy.
- [ ] No untracked detached process survives the failure path.

---

## FEA-13 · Low · Batch the `status` pruning into one store update
(F1 FEA-11 + F2 FEA-08)

Area: `internal/launcher` store (post REF-03), `cmd/launch-maestro-cli/status.go`.

About. `status` calls `Delete` per stopped entry: N full lock+read+write+rename cycles
for N dead processes.

Problem. Needless I/O and lock churn; slow on large configs.

Recommended implementation. Add a `PruneStopped(names)` store method applying all
removals in one locked update; no write when nothing is pruned; respect BUG-07
semantics (never prune unverifiable-alive entries); output and exit codes unchanged.

Acceptance checklist
- [ ] Single write cycle for multiple dead entries (counting seam test).
- [ ] No write when nothing is pruned; output/exit codes unchanged.
- [ ] Unverifiable-alive entries are not pruned (BUG-07).
- [ ] `-race` green.

---

## FEA-14 · Low · Configurable stop/termination grace periods
(F1 FEA-13 + F2 FEA-17)

Area: `internal/launcher` options, CLI flags, `api`.

About. Grace periods are hardcoded (10 s store stop, 5 s command termination, 2 s
probe). Slow-shutdown services cannot be tuned.

Problem. Operators must choose between premature SIGKILL and long waits with no control.

Recommended implementation. Global `-stop-grace` seconds flag (validated via
`ParseDurationSeconds`, same range errors as other durations) wired to
`WithStopGracePeriod` / `WithCommandTerminationGrace`; api option equivalents;
defaults unchanged. A per-command config field is a possible later extension —
defer and document the decision (merged decision: flag first, no schema change).

Acceptance checklist
- [ ] Flag validated (range errors like other durations); defaults unchanged.
- [ ] Tests: short grace escalates faster; long grace waits longer.
- [ ] api option equivalents exist.
- [ ] README documents the flag.

---

## FEA-15 · Medium · Output capture for non-detached commands and probes
(F2 FEA-13)

Area: `internal/launcher` (`newCommand`, `waitForCommand`), config schema; post
REF-02/REF-05/REF-07.

About. Child stdio is discarded (connected to /dev/null). A failed migration
(`detach: false`) reports only an exit code; its diagnostics are lost.

Problem. The primary foreground use case (migrations, builds) is undebuggable.

Recommended implementation. Per-command `output` setting: `discard` (default, current
behavior), `inherit` (CLI's stdio), or `file: <path>` (append, created `0600`);
applies to non-detached commands and health-check probes; strict parsing accepts the
new field and rejects unknown values; document that parallel `inherit` interleaves
output. This task owns the `output` schema that FEA-17 extends.

Acceptance checklist
- [ ] `inherit` and `file` modes work (tests assert captured content).
- [ ] Default behavior byte-identical to today; no fd leaks after completion.
- [ ] Unknown `output` values rejected; probe output covered.
- [ ] README documents the field and the interleaving caveat.

---

## FEA-16 · Medium · Fail fast when a command dies before becoming ready
(F2 FEA-14)

Area: `internal/launcher` (`waitForHealthCheck`); post REF-04/REF-05.

About. If a detached command crashes at startup, its dependents wait for the full
health-check timeout while probes can never succeed.

Problem. Slow, misleading failure: "health check timeout" instead of "the command exited".

Recommended implementation. Each probe iteration checks the tracked process
identity/liveness via the REF-04 query surface (PID-reuse-safe; an unverifiable entry
is **not** declared dead — BUG-07 semantics). If the process is gone, fail immediately
with `command "x" exited before becoming ready` (include exit status when available);
dependents skip per existing rules.

Acceptance checklist
- [ ] Test: command exits immediately with a health check configured → fast failure
      with the new message, dependents not started.
- [ ] Liveness check is PID-reuse-safe and does not misreport unverifiable entries.
- [ ] Normal readiness flow unchanged; `-race` green.

---

## FEA-17 · Low (exploratory) · Output capture for detached commands
(F1 FEA-16; reformulated to honor the no-supervision scope)

Area: `internal/launcher` (`newCommand`), config schema (extends FEA-15).

About. Detached commands get discarded stdio, so their output is invisible;
operators cannot diagnose a background service that fails after start.

Problem. No diagnostics for detached processes.

Recommended implementation. Design note first (scope, file layout, defaults). Extend
the FEA-15 `output` schema with `file` for detached commands (`inherit` is disallowed
for detached — it contradicts detach semantics); append mode, `0600`; default
`discard` unchanged. **File redirection only** — no supervisor, no `logs` daemon, no
rotation process (out of scope); document the file-growth caveat, a simple size cap
is optional. If the design concludes detached capture is not worth it, record the
decision and close the task.

Acceptance checklist
- [ ] Design note agreed (scope, layout, defaults, no supervision).
- [ ] Opt-in `file` capture works for detached commands; default unchanged.
- [ ] Tests cover redirection and the default path.
- [ ] README documents the feature and its limits.

---

## FEA-18 · Medium · Windows Job Objects for reliable process-tree containment
(F1 FEA-10)

Area: `internal/launcher/sysproc_windows.go`, `procid_windows.go`; post BUG-24, REF-01.

About. `taskkill /T` walks the parent→child tree at kill time; children that reparent
(their launcher exits) can escape it. `CREATE_NEW_PROCESS_GROUP` alone does not
contain descendants.

Problem. Process-tree containment on Windows is best-effort; reparented children survive.

Recommended implementation. Assign launched processes to a Job Object
(`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` for non-detached commands; detached commands
break away / are excluded so they outlive the tool); handle `CREATE_BREAKAWAY_FROM_JOB`
when the CLI itself runs inside a job (e.g. CI). Keep `taskkill` as a fallback. Job
Objects complement — not replace — the BUG-24 graceful ctrl-event path and the REF-01
unified termination policy. Document detached vs non-detached job semantics.

Acceptance checklist
- [ ] Non-detached command trees fully terminated even when a child reparents
      (Windows test via FEA-01).
- [ ] Detached commands still outlive the tool as documented.
- [ ] `GOOS=windows go build ./...` compiles; Unix behavior unchanged.
- [ ] README Windows notes updated.

---

## FEA-19 · Low · Docker: document distroless limits, offer a shell-capable variant
(F1 FEA-14 + F2 FEA-12)

Area: `Dockerfile`, `README.md`, `Makefile`.

About. The distroless image has no `/bin/sh` and no user binaries, so `shell: true`
and most configured commands cannot work inside it. README only hints at the detach
nuance.

Problem. Users hit a wall that is not documented.

Recommended implementation. Document the limitation explicitly (no shell, bring your
own binaries); offer an optional alpine/busybox variant (`Dockerfile.alpine` +
`make docker-build-alpine`) or record a decision to skip it; preserve the version
build-arg wiring in both variants.

Acceptance checklist
- [ ] README documents the distroless limitation.
- [ ] Shell-capable variant exists or the skip decision is recorded.
- [ ] Smoke test: `shell: true` works in the shell-capable variant.
- [ ] Version build-arg wiring preserved in both variants.

---

## Execution order and parallelization

### Hard ordering constraints

| Task | Must follow | Reason |
| --- | --- | --- |
| All FEA tasks | BUGS.md + REFACTORING.md merged | Global sequence. |
| FEA-02 | FEA-01 | Reuses the CI test workflow as the release gate; both touch `Makefile`. |
| FEA-03 | BUG-16, BUG-17, REF-04, REF-11 | api defaults/guard, query surface, api hygiene. |
| FEA-04 | REF-09, REF-10 | Flags land in the split CLI; exit-2 classification. |
| FEA-05 | BUG-20; FEA-04 (merge order) | Trimming first; shared add/flag code. |
| FEA-06 | FEA-03, FEA-04, BUG-18 | api types, stream contract, `LoadRaw` for list. |
| FEA-07 | BUG-18; FEA-04 (merge order) | No expanded secrets; CLI dispatch/flags. |
| FEA-08 | REF-07 | Split config package. |
| FEA-09 | FEA-08 | Node-based writer must handle aliases from day one; preserve REF-12 durability. |
| FEA-10 | FEA-08/FEA-09 (merge order) | Same config expansion/editing area. |
| FEA-11 | BUG-06, BUG-07, REF-01/REF-03 | Override for the new refusals; unified termination/store. |
| FEA-12 | BUG-05, REF-01/03/05; FEA-15/16 (merge order) | Put snapshot path; launcher run-code overlap. |
| FEA-13 | BUG-07, REF-03/REF-04 | Pruning respects the new liveness semantics. |
| FEA-14 | REF-01; FEA-12 (merge order) | Termination policy; shared options/flag area. |
| FEA-15 | REF-02/REF-05/REF-07 | Launcher structure; config types. |
| FEA-16 | REF-04/REF-05; FEA-15 (soft) | Identity helpers; run/health code. |
| FEA-17 | FEA-15 | Extends the `output` schema; design-first. |
| FEA-18 | BUG-24, REF-01; FEA-01 (verification) | Windows termination rework; CI matrix. |
| FEA-19 | FEA-02 (merge order) | `Makefile`/README overlap. |

### Recommended tracks (one branch per track)

| Track / branch | Tasks in order | Files owned |
| --- | --- | --- |
| 1 `ci/matrix-and-release` | FEA-01 → FEA-02 | `ci.yml`, `release.yml`, `Makefile` |
| 2 `feat/api-surface` | FEA-03 | `api/` |
| 3 `feat/logging` | FEA-04 | CLI flags, `internal/logger` |
| 4 `feat/config-editing` | FEA-08 → FEA-09 → FEA-10 | `internal/config` |
| 5 `feat/add-ergonomics` | FEA-05 | `add.go`, config validation |
| 6 `feat/stop-override` | FEA-11 | `stop_all.go`, `run.go`, launcher `StopAll` |
| 7 `feat/pidstore-policy` | FEA-12 → FEA-13 | store `Put`/prune, `recordProcess`, `status.go` |
| 8 `feat/grace-config` | FEA-14 | launcher options, flags, api options |
| 9 `feat/run-output-readiness` | FEA-15 → FEA-16 → FEA-17 | launcher run/health code, config schema |
| 10 `feat/json-output` | FEA-06 | `status.go`, `list.go`, output helpers |
| 11 `feat/dry-run` | FEA-07 | `run.go`, config `Order` |
| 12 `feat/windows-jobs` | FEA-18 | `sysproc_windows.go`, `procid_windows.go` |
| 13 `docs/docker-variant` | FEA-19 | `Dockerfile*`, README, `Makefile` |

### Safe to run in parallel (different worktree branches)

- Day one, fully parallel: track 1 (CI), track 2 (api), track 4 (config), track 9
  (launcher run/output), track 12 (Windows) — disjoint files. Track 13 (Docker) is
  independent except the `Makefile`/README overlap with track 1.
- Tracks 3, 5, 6, 10, 11, 8 all touch `cmd/` but different subcommand files after
  REF-10; develop in parallel, merge sequentially:
  FEA-04 → FEA-05 → FEA-11 → FEA-06 → FEA-07 → FEA-14 (dispatch map / shared flags).
- Track 7 develops in parallel but merges after track 9's launcher parts
  (FEA-15/FEA-16); the shared launcher area is small — coordinate or accept a trivial rebase.
- Track 9 internal order is fixed (FEA-15 → FEA-16 → FEA-17); the FEA-17 design note
  can start early, implementation lands last.
- Track 12 is independent code-wise; its Windows tests only run after FEA-01.

### Merge hotspots

- `cmd/launch-maestro-cli/`: FEA-04 → FEA-05 → FEA-11 → FEA-06 → FEA-07 → FEA-14.
- `internal/config/`: FEA-08 → FEA-09 → FEA-10 → FEA-05 (validation part) →
  FEA-15 (`output` schema).
- `internal/launcher/`: FEA-15 → FEA-16 → FEA-17 (run/health) → FEA-12 → FEA-14
  (store/options); FEA-11's `StopAll` options coordinate with FEA-14.
- `Makefile` / workflows: FEA-01 → FEA-02 → FEA-19.
- README / `.agents`: touched by many tasks — small, easy conflicts; after the
  config-behavior features (FEA-08/09/10) re-check the module map and platform
  capability matrix established by REF-14.

### Cross-file dependencies

- FEA-01 is what makes the Windows bug fixes (BUG-24/BUG-25) and FEA-18 fully
  verifiable — prioritize it. (BUG-10's FreeBSD path is covered by injected tests on
  Linux plus cross-build; the CI matrix does not add FreeBSD runners.)
- FEA-11 is the operator escape hatch referenced by the BUG-06/BUG-07 refusals —
  land it early in this phase.
- FEA-03 builds on BUG-16/BUG-17 and REF-04/REF-11.
- FEA-08/FEA-09 build on REF-07 and must preserve the REF-12 durability guarantees.
- FEA-12 builds on BUG-05 and REF-01/03/05.
- FEA-16 uses the identity semantics from BUG-04/BUG-07 via the REF-04 query surface.
- Out of scope for every task: process supervision/restart policies; lowering the Go
  version.