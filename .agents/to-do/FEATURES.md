# FEATURES.md — Enhancements, hardening and tooling improvements (merged)

Reviewed: current `main` (tree `128ced6`), 2026-12-29. Merged from two review drafts;
per-task source tags `(F1 … / F2 …)` map to FEATURES-1.md / FEATURES-2.md. All
BUG-xx / REF-xx references use the **merged** numbering: BUGS.md (25 tasks),
REFACTORING.md (18 tasks).

Disposition of the previous `.agents/to-do/FEATURES.md`:
- Kept: CI matrix, release gate, api surface, logging flags, YAML anchors,
  comment-preserving edits, add ergonomics, status batching, PID fail-fast, Docker variant.
- Removed: lowering the `go` directive — out of scope by owner decision. Do not re-propose.
- Moved: CLI structure refactor → REFACTORING.md (REF-10).
- Added: FEA-20 (GNU-style CLI flags), batch `--force-unverified`, Windows Job Objects,
  `--dry-run`, output capture (non-detached + detached), early-exit readiness failure,
  env expansion in probes, configurable grace periods, JSON output.

**Start here:** FEA-20 is executed **first** in this phase despite its number. It
changes the CLI flag contract; every other CLI feature must add its flags to the new
contract, not the old one.

**Out of scope (do not propose):** process supervision / restart policies (this is a
launcher, not a supervisor); lowering the Go version.

## How to work with this file

- A task is done only when every checkbox is ticked.
- Global definition of done: `make test`, `make lint`, `go test -race ./...` green;
  Windows/macOS cross-builds compile; README / `.agents` docs updated.
- Run after BUGS.md and REFACTORING.md are fully merged.
- **No backward compatibility required.** The application has no users yet: CLI flags,
  Go API signatures and output formats may be redesigned freely. Prefer one clean
  contract over deprecation shims; do not add legacy aliases unless a task says so.
- New dependencies only per REF-18's policy, with a measured binary-size delta.
- Do not lower the `go` directive in `go.mod`.

Priority: **High** — unblocks verification, release safety, or other tasks;
**Medium** — clear user/consumer value or orphan prevention; **Low** — polish.

---

## FEA-01 · High · Run tests on Windows and macOS in CI
(F1 FEA-01 + F2 FEA-01)

Area: `.github/workflows/ci.yml`.

About. Tests run only on `ubuntu-latest`, while the riskiest code is platform-specific:
`taskkill` trees, `cmd.exe`/`CommandLineToArgvW` quoting, darwin sysctl start time, the
Windows graceful-stop path (BUG-24) and the exit-code-259 pitfall (BUG-25).

Problem. Windows/macOS-tagged tests never execute in CI; cross-build only compiles.
BUG-24 / BUG-25, FEA-18 and the Windows side of REF-16 cannot be fully verified.

Recommended implementation. Matrix (`ubuntu-latest`, `macos-latest`, `windows-latest`);
`-race` where supported; module/build caching on all three; keep CI time reasonable.

Checklist
- [ ] Matrix covers Linux, macOS, Windows; platform-tagged tests actually run.
- [ ] Windows-tagged tests run and pass.
- [ ] `-race` enabled where supported; documented where not.
- [ ] Caching works on all three OSes; CI time reasonable.
- [ ] A deliberately failing platform-specific test is caught (one-off check).

---

## FEA-02 · High · Release workflow: test gate, UPX decision, provenance
(F1 FEA-02 + F2 FEA-02)

Area: `.github/workflows/release.yml`, `Makefile`.

About. The release workflow runs no tests/lint on the tag; UPX `--best` on Linux
binaries triggers antivirus false positives; checksums exist but there is no provenance.

Problem. A tag pushed directly can release broken binaries; users cannot verify origin.

Recommended implementation. Reusable test workflow shared with CI as a gate job; UPX
removed or opt-in via explicit input (decision recorded);
`actions/attest-build-provenance`; keep checksums. Optionally add `govulncheck` and a
binary-size report using REF-18's `make size` baseline.

Checklist
- [ ] Tests + lint gate the release on tag push.
- [ ] UPX decision implemented and documented.
- [ ] Provenance attestation added; checksums preserved.
- [ ] Size report (if added) uses the REF-18 baseline; UPX interaction noted.
- [ ] Dry-run verified: gate fails on a broken test, artifacts attest on success.

---

## FEA-03 · Medium · Complete the public `api` surface for the GUI use case
(F1 FEA-03 + F2 FEA-03)

Area: `api/api.go`, `api/api_test.go` (builds on REF-04, REF-11).

About. External consumers cannot query process status; `Validate` discards warnings
and its doc points to `internal/config`; `Stop`/`StopAll` discard results.

Problem. The stated Wails GUI goal cannot be met without reaching into `internal/`.

Recommended implementation. Add `Runner.Status()` / `Runner.Running()` with api-level
types; return typed stop results/reports (stopped / gone / left-untouched). Since
compatibility is not required, **change `Validate` to return warnings directly** rather
than adding a parallel `ValidateWithWarnings`. Add a compile-only example from outside
the module. Depends on BUG-16/BUG-17.

Checklist
- [ ] Status/Running and typed stop results available without internal imports.
- [ ] `Validate` returns warnings; docs reference only `api`.
- [ ] Tests cover the new methods; external compile-only example exists.
- [ ] README / `.agents/api-package.md` updated.

---

## FEA-04 · Medium · Configurable logging and a single warning stream
(F1 FEA-04 + F2 FEA-04)

Area: `cmd/launch-maestro-cli/` (post REF-10, post FEA-20), `internal/logger`.

About. The logger supports level/format but the CLI exposes none of it; warnings go to
stdout in `add`/`validate` but to stderr in `run`/`stop`.

Problem. Inconsistent streams break scripting; debug logging is unreachable from the CLI.

Recommended implementation. Global `--log-level` and `--log-format` (canonical long
forms per FEA-20) wired into `logger.New`, defaults unchanged; unknown values rejected
as usage errors (exit 2, per REF-09); all warnings to stderr, stdout carries results only.

Checklist
- [ ] Flags wired in the FEA-20 contract; defaults unchanged; invalid values exit 2.
- [ ] Every subcommand: warnings stderr, results stdout (tests capture both).
- [ ] README documents the flags and the stream contract.
- [ ] Log redaction stays intact: no secret values at Info level.

---

## FEA-05 · Medium · `add` ergonomics: repeatable `--env`, name charset validation
(F1 FEA-07 + F2 FEA-07)

Area: `cmd/launch-maestro-cli/add.go`, `internal/config` validation.

About. `--env "OPTS=a,b"` is impossible (comma is the separator, no escaping); nothing
forbids commas/whitespace/control characters in command names, which `depends_on`
(comma-split) can then never reference.

Problem. Legitimate env values and dependency references cannot be expressed via `add`.

Recommended implementation. Repeatable `--env KEY=VAL` (pflag `StringArray` after
FEA-20), values may contain commas. Since compatibility is not required, **drop the
legacy comma-split form outright** and document the single syntax. `add` rejects names
with commas/whitespace/control chars; `validate` warns on legacy names in existing
files (non-breaking for configs already on disk). Coordinate with BUG-20 (trimming).

Checklist
- [ ] Repeated `--env` flags work; comma-containing values preserved.
- [ ] Legacy comma-split form removed and documented (no silent dual syntax).
- [ ] Invalid names rejected by `add`, warned by `validate` (tests).
- [ ] README `add` flag table updated to the FEA-20 flag names.

---

## FEA-06 · Medium · Machine-readable output for `status` and `list`
(F1 FEA-09 + F2 FEA-15)

Area: `cmd/launch-maestro-cli/status.go`, `list.go`, `api`.

About. `status`/`list` print human tables only; the GUI and scripts must scrape them.

Problem. No machine-readable output; the table format is not a stable contract.

Recommended implementation. `--output json` with shorthand `-o` (FEA-20 contract;
extensible to other formats later). Stable documented schema: status → name/pid/state;
list → command settings **as written** (`LoadRaw`, per BUG-18 — never expanded secrets).
Reuse FEA-03 api types; results stdout, warnings stderr (FEA-04); default table unchanged.

Checklist
- [ ] `--output/-o json` documented and covered by golden tests.
- [ ] Default output byte-identical; exit codes unchanged.
- [ ] Stream placement asserted.
- [ ] `list` JSON shows placeholders, not resolved env values.
- [ ] README documents the flag and schema.

---

## FEA-07 · Low · `--dry-run` / launch plan preview
(F1 FEA-15)

Area: `cmd/launch-maestro-cli/run.go`, `internal/config` (`TopologicalOrder`).

About. There is no way to see what a launch would do without starting processes.

Problem. Operators cannot preview or review a launch plan.

Recommended implementation. `--dry-run` prints the resolved plan (topological order,
per-command delay/timeout/detach/health) and starts nothing; reuse `Order`; render
command lines as written (no expanded secrets, per BUG-18); no PID store writes.

Checklist
- [ ] Prints the plan; no process started; no store mutation.
- [ ] Order matches `TopologicalOrder`; no expanded secret values.
- [ ] Tests assert both; README documents the flag.

---

## FEA-08 · Medium · Support YAML anchors/aliases in `StringOrList`
(F1 FEA-05 + F2 FEA-06)

Area: `internal/config` (`StringOrList.UnmarshalYAML`), post REF-07/REF-15.

About. `AliasNode` is explicitly rejected, so `args: *common_args` fails although
anchors are a core YAML feature.

Problem. Anchored reuse is impossible for `args`, `depends_on`, `health_check.command`.

Recommended implementation. Decode alias targets (scalar and sequence); invalid targets
keep the existing clear type error; recursive aliases fail safely with a clear error
(no hang/panic). Lands before FEA-09 so the node-based writer handles aliases from day one.

Checklist
- [ ] Anchored args / depends_on / health-check command work (tests).
- [ ] Invalid targets give the existing type error; recursive aliases fail safely.
- [ ] README documents anchor support.

---

## FEA-09 · Medium · Comment-preserving config edits
(F1 FEA-06 + F2 FEA-05)

Area: `internal/config` (`Save`, `AddCommand`, `RemoveCommand`), `init` path.

About. `Save` re-marshals the whole config, so `add`/`remove`/`init` destroy comments,
key order and anchors.

Problem. Hand-maintained configs are silently rewritten by editing commands.

Recommended implementation. Surgical edits via `yaml.Node` (maintained fork, REF-15),
preserving comments/order/anchors of untouched parts byte-identically; new files keep a
clean deterministic format; preserve atomic write, `0600` and REF-12's fsync guarantees;
strict parsing and multi-document rejection unchanged.

Checklist
- [ ] Round-trip tests with a commented, anchored fixture: untouched parts byte-identical.
- [ ] New-file format deterministic; atomicity/permissions/fsync preserved.
- [ ] Strict parsing and multi-document rejection unchanged.
- [ ] Lands after FEA-08.

---

## FEA-10 · Low · Env expansion in `health_check.command`
(F2 FEA-16)

Area: `internal/config` (`resolveEnvVars`).

About. `$VAR`/`${VAR}` expand in `cmd`, `args`, `cwd`, `env` values — but not in probes.

Problem. Probes cannot reuse the command's environment configuration.

Recommended implementation. Expand `health_check.command` with the same expander (same
missing/unsupported-form warnings, same `${VAR:?}` failure), warnings attributed to the
command; document the extended scope.

Checklist
- [ ] Probe references resolve against the env map and process env (tests).
- [ ] `${VAR:?}` in a probe fails the config; warnings attributed correctly.
- [ ] README expansion scope updated.

---

## FEA-11 · Medium · `--force-unverified` for `stop-all` and `-restart`
(F1 FEA-08)

Area: `cmd/launch-maestro-cli/stop_all.go`, `run.go`, launcher `StopAll`/`StopOptions`.

About. Only `stop` accepts `--force-unverified`. After BUG-06/BUG-07, `--restart` and
`stop-all` refuse to touch unverifiable-but-alive entries with no batch escape hatch.

Problem. The new safe refusals force tedious per-name recovery.

Recommended implementation. Add `--force-unverified` to `stop-all`, propagate
`StopOptions.AllowUnverified`; allow `--restart` to accept it so a restart can proceed
after the loud per-process warning. Default stays safe. Land early in this phase — the
BUG-06/BUG-07 refusal messages point here.

Checklist
- [ ] `stop-all --force-unverified` signals unverifiable entries after a loud warning.
- [ ] `--restart` proceeds with the override; default behavior unchanged.
- [ ] Tests cover both paths; exit codes documented.
- [ ] README `stop-all` / `--restart` sections updated.

---

## FEA-12 · Medium · Fail-fast policy when a detached PID cannot be persisted
(F1 FEA-12 + F2 FEA-11; priority raised — orphan prevention is the core mission)

Area: launcher store (`Put`), `recordProcess`; post BUG-05, REF-01/03/05.

About. If persistence fails, `Put` only warns: the detached process runs untracked.

Problem. Silent loss of trackability after a store write failure.

Recommended implementation. Fail the launch of that command and terminate the
just-started process via the unified verified group kill (REF-01), naming the command
and store path; dependents skip per existing fail-fast rules. Builds on the launch-time
snapshot path (BUG-05).

Checklist
- [ ] Policy documented in README "PID file"; implementation matches.
- [ ] Failure names the command and the store path.
- [ ] Test with an unwritable store location.
- [ ] No untracked detached process survives the failure path.

---

## FEA-13 · Low · Batch the `status` pruning into one store update
(F1 FEA-11 + F2 FEA-08)

Area: launcher store (post REF-03/REF-16), `status.go`.

About. `status` deletes per entry: N lock+read+write+rename cycles for N dead processes.

Problem. Needless I/O and lock churn; slow on large configs.

Recommended implementation. `PruneStopped(names)` applying all removals in one locked
update; no write when nothing is pruned; respect BUG-07 semantics (never prune
unverifiable-alive entries); output and exit codes unchanged.

Checklist
- [ ] Single write cycle for multiple dead entries (counting seam test).
- [ ] No write when nothing pruned; output/exit codes unchanged.
- [ ] Unverifiable-alive entries not pruned; `-race` green.

---

## FEA-14 · Low · Configurable stop/termination grace periods
(F1 FEA-13 + F2 FEA-17)

Area: launcher options, CLI flags, `api`.

About. Grace periods are hardcoded (10 s store stop, 5 s command termination, 2 s probe).

Problem. Operators cannot tune slow-shutdown services.

Recommended implementation. Global `--stop-grace` seconds flag (validated via
`ParseDurationSeconds`, same range errors) wired to `WithStopGracePeriod` /
`WithCommandTerminationGrace`; api option equivalents; defaults unchanged. A per-command
config field is deferred — record the decision.

Checklist
- [ ] Flag validated; defaults unchanged.
- [ ] Tests: short grace escalates faster; long grace waits longer.
- [ ] api option equivalents exist; README documents the flag.

---

## FEA-15 · Medium · Output capture for non-detached commands and probes
(F2 FEA-13)

Area: launcher (`newCommand`, `waitForCommand`), config schema; post REF-02/05/07.

About. Child stdio is discarded. A failed migration (`detach: false`) reports only an
exit code; its diagnostics are lost.

Problem. The primary foreground use case (migrations, builds) is undebuggable.

Recommended implementation. Per-command `output`: `discard` (default), `inherit`
(CLI stdio), or `file: <path>` (append, `0600`); applies to non-detached commands and
probes; strict parsing accepts the field and rejects unknown values; document that
parallel `inherit` interleaves. This task owns the schema FEA-17 extends.

Checklist
- [ ] `inherit` and `file` modes work (tests assert captured content).
- [ ] Default behavior byte-identical; no fd leaks after completion.
- [ ] Unknown values rejected; probe output covered; README updated.

---

## FEA-16 · Medium · Fail fast when a command dies before becoming ready
(F2 FEA-14)

Area: launcher (`waitForHealthCheck`); post REF-04/REF-05.

About. If a detached command crashes at startup, dependents wait the full health-check
timeout while probes can never succeed.

Problem. Slow, misleading failure: "health check timeout" instead of "the command exited".

Recommended implementation. Each probe iteration checks tracked identity/liveness via
REF-04 (PID-reuse-safe; an unverifiable entry is **not** declared dead — BUG-07). If
gone, fail immediately with `command "x" exited before becoming ready` (exit status when
available); dependents skip per existing rules.

Checklist
- [ ] Test: command exits immediately with a health check → fast failure, dependents
      not started.
- [ ] Liveness check PID-reuse-safe; unverifiable entries not misreported.
- [ ] Normal readiness flow unchanged; `-race` green.

---

## FEA-17 · Low (exploratory) · Output capture for detached commands
(F1 FEA-16; reformulated to honor the no-supervision scope)

Area: launcher (`newCommand`), config schema (extends FEA-15).

About. Detached commands get discarded stdio, so a background service that fails after
start leaves no diagnostics.

Problem. No diagnostics for detached processes.

Recommended implementation. Design note first. Extend FEA-15's `output` with `file` for
detached commands (`inherit` disallowed — contradicts detach); append, `0600`; default
`discard`. **File redirection only** — no supervisor, no `logs` daemon, no rotation
process; document the file-growth caveat (a simple size cap is optional). If the design
concludes it is not worth it, record the decision and close the task.

Checklist
- [ ] Design note agreed (scope, layout, defaults, no supervision).
- [ ] Opt-in `file` capture works; default unchanged.
- [ ] Tests cover redirection and the default path; README documents limits.

---

## FEA-18 · Medium · Windows Job Objects for reliable process-tree containment
(F1 FEA-10)

Area: `internal/launcher/sysproc_windows.go`, `procid_windows.go`; post BUG-24, REF-01.

About. `taskkill /T` walks the parent→child tree at kill time; children that reparent
can escape it. `CREATE_NEW_PROCESS_GROUP` alone does not contain descendants.

Problem. Tree containment on Windows is best-effort; reparented children survive.

Recommended implementation. Assign launched processes to a Job Object
(`JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE` for non-detached; detached break away so they
outlive the tool); handle `CREATE_BREAKAWAY_FROM_JOB` when the CLI itself runs inside a
job (CI). Keep `taskkill` as fallback. Complements — does not replace — BUG-24's
graceful ctrl-event path and REF-01's policy.

Checklist
- [ ] Non-detached trees fully terminated even when a child reparents (Windows test via FEA-01).
- [ ] Detached commands still outlive the tool.
- [ ] `GOOS=windows go build ./...` compiles; Unix unchanged; README updated.

---

## FEA-19 · Low · Docker: document distroless limits, offer a shell-capable variant
(F1 FEA-14 + F2 FEA-12)

Area: `Dockerfile`, `README.md`, `Makefile`.

About. The distroless image has no `/bin/sh` and no user binaries, so `shell: true` and
most configured commands cannot work inside it.

Problem. Users hit an undocumented wall.

Recommended implementation. Document the limitation explicitly; optional alpine/busybox
variant (`Dockerfile.alpine` + `make docker-build-alpine`) or a recorded skip decision;
preserve version build-arg wiring in both.

Checklist
- [ ] README documents the distroless limitation.
- [ ] Shell-capable variant exists or the skip decision is recorded.
- [ ] Smoke test: `shell: true` works in the variant; version wiring preserved.

---

## FEA-20 · High · GNU-style CLI contract: canonical `--long` flags, shorthands, `pflag`
(new; enabled by the owner's decision that the API may be redesigned freely)

Area: `cmd/launch-maestro-cli/` (all subcommands, `flags.go`, `main.go` after REF-10),
`go.mod`, README, `.agents/*`, `specs/008-*/contracts/cli.md`.

About. The documented contract is single-dash and mixed: `-config`, `-restart`,
`-name`, `-cmd`, `-cwd` alongside `--args`, `--delay`, `--detach`, `--cascade`,
`--force-unverified`, and snake_case longs (`--depends_on`, `--shell_path`). Note that
Go's stdlib `flag` already accepts both `-config` and `--config`; the problem is the
**documented, canonical form**, the absence of shorthands and GNU conventions, and the
inconsistent naming — not whether `--` parses at all.

Problem. The CLI looks non-idiomatic next to mainstream Go tooling; help output is
stdlib-generic; there are no shorthands, no per-subcommand help conventions, and mixed
snake/kebab longs. Every later feature (FEA-04/05/06/07/11/14) adds more flags to this
contract. The application has no users yet, so changing it now is free; later it is not.

Recommended implementation.
- **Adopt `spf13/pflag`** (GNU/POSIX syntax, drop-in replacement for `flag.FlagSet`,
  used by cobra/kubernetes; estimated ≈ +0.3–0.7 MB, must be measured per REF-18).
  Keep the existing subcommand dispatch map, the global-flag inheritance rules and the
  exit-code contract (0/1/2) — pflag changes parsing, not architecture.
  **Do not adopt cobra** in this task: it replaces working dispatch and help machinery
  for ≈ +1.3–2 MB; revisit only if generated shell completions become a goal.
- Canonical long names in kebab-case: `--config`, `--restart`, `--name`, `--cmd`,
  `--args`, `--cwd`, `--delay`, `--timeout`, `--detach`, `--shell`, `--shell-path`,
  `--depends-on`, `--env`, `--cascade`, `--force-unverified`, plus the new flags from
  other tasks (`--log-level`, `--log-format`, `--output`, `--dry-run`, `--stop-grace`).
  **YAML config keys stay snake_case** (`depends_on`, `shell_path`) — document the
  deliberate distinction between CLI flags and config fields.
- Shorthands for frequent flags only, decided once and documented: `-c/--config`,
  `-n/--name`, `-o/--output`, `-h/--help`. Avoid overloading `-v` (version vs verbose);
  prefer `--version` with the existing `version` subcommand.
- Behavior details to fix explicitly: `--flag=value` and `--flag value` for non-bool
  flags; booleans use `--detach=false` (pflag `NoOptDefVal`), document it; `--`
  terminator; `-h/--help` exits 0 with per-subcommand usage; unknown flag / bad value
  exits 2 through the unified path.
- Keep REF-09's classification intact: run every FlagSet with `ContinueOnError` and wrap
  parse errors in the typed `usageError` from BUG-19; control pflag's own usage printing
  (`SetOutput`, `Usage`) so errors go to stderr and stdout stays results-only.
- Breaking change accepted: under pflag a single-dash long like `-config` parses as a
  shorthand cluster and no longer works. Since there are no users, **do not add a
  compatibility shim**; instead update README, examples, `.agents/*`, spec contracts,
  Makefile/scripts and every test to the new form, and add a short "CLI flags" note
  describing the canonical syntax.
- Optional decision within this task: add an explicit `run` subcommand as an alias for
  the bare invocation (bare invocation keeps working). Record the decision either way.

Checklist
- [ ] Every flag has a canonical kebab-case `--long` name; shorthands documented; no
      single-dash long form remains in docs, tests, scripts or examples.
- [ ] `--flag=value` and `--flag value` (non-bool) both work; `--detach=false` documented;
      `--` terminator handled.
- [ ] `-h/--help` exits 0 with useful per-subcommand usage; unknown flag/bad value exits 2
      via the unified typed path; operational errors still exit 1.
- [ ] Global-flag inheritance and the bare-invocation launch behave as before; exit-code
      table in README unchanged and accurate.
- [ ] Streams: results stdout, errors/usage stderr (golden tests).
- [ ] `pflag` added per REF-18 policy; measured size delta recorded against the baseline;
      cobra explicitly deferred with the reason.
- [ ] README, `.agents/*`, `specs/008-*/contracts/cli.md`, Makefile and all tests updated;
      `make test`, `make lint`, `-race` green; cross-builds compile.

---

## Execution order and parallelization

### Hard ordering constraints

| Task | Must follow | Reason |
| --- | --- | --- |
| All FEA tasks | BUGS.md + REFACTORING.md merged | Global sequence. |
| FEA-20 | REF-09, REF-10, REF-18 | Needs `flags.go` isolation, typed classification, size baseline. **First task of this phase.** |
| FEA-01 | — | Independent; start day one (unblocks Windows verification). |
| FEA-02 | FEA-01 | Reuses the CI test workflow as the release gate; both touch `Makefile`. |
| FEA-03 | BUG-16, BUG-17, REF-04, REF-11 | api defaults/guard, query surface, api hygiene. |
| FEA-04 | FEA-20 | Flags land in the new contract. |
| FEA-05 | BUG-20, FEA-20; FEA-04 (merge order) | Trimming, pflag arrays, shared add/flag code. |
| FEA-06 | FEA-03, FEA-04, FEA-20, BUG-18 | api types, streams, `-o` shorthand, `LoadRaw`. |
| FEA-07 | FEA-20, BUG-18 | Flag contract; no expanded secrets. |
| FEA-08 | REF-07, REF-15 | Split config on the maintained YAML fork. |
| FEA-09 | FEA-08 | Writer must handle aliases from day one; preserve REF-12 durability. |
| FEA-10 | FEA-08/FEA-09 (merge order) | Same config expansion/editing area. |
| FEA-11 | BUG-06, BUG-07, REF-01/03, FEA-20 | Override for the new refusals; new flag contract. |
| FEA-12 | BUG-05, REF-01/03/05; FEA-15/16 (merge order) | Snapshot path; launcher run-code overlap. |
| FEA-13 | BUG-07, REF-03/04/16 | Pruning respects liveness semantics and the new locking. |
| FEA-14 | REF-01, FEA-20; FEA-12 (merge order) | Termination policy, flag contract, shared options. |
| FEA-15 | REF-02/05/07 | Launcher structure; config types. |
| FEA-16 | REF-04/05; FEA-15 (soft) | Identity helpers; run/health code. |
| FEA-17 | FEA-15 | Extends the `output` schema; design-first. |
| FEA-18 | BUG-24, REF-01; FEA-01 (verification) | Windows termination rework; CI matrix. |
| FEA-19 | FEA-02 (merge order) | `Makefile`/README overlap. |

### Recommended tracks (one branch per track)

| Track / branch | Tasks in order | Files owned |
| --- | --- | --- |
| 0 `feat/cli-flag-contract` | FEA-20 | all `cmd/` flag registration, `go.mod`, docs |
| 1 `ci/matrix-and-release` | FEA-01 → FEA-02 | `ci.yml`, `release.yml`, `Makefile` |
| 2 `feat/api-surface` | FEA-03 | `api/` |
| 3 `feat/logging` | FEA-04 | CLI flags, `internal/logger` |
| 4 `feat/config-editing` | FEA-08 → FEA-09 → FEA-10 | `internal/config` |
| 5 `feat/add-ergonomics` | FEA-05 | `add.go`, config validation |
| 6 `feat/stop-override` | FEA-11 | `stop_all.go`, `run.go`, launcher `StopAll` |
| 7 `feat/pidstore-policy` | FEA-12 → FEA-13 | store `Put`/prune, `recordProcess`, `status.go` |
| 8 `feat/grace-config` | FEA-14 | launcher options, flags, api options |
| 9 `feat/run-output-readiness` | FEA-15 → FEA-16 → FEA-17 | launcher run/health, config schema |
| 10 `feat/json-output` | FEA-06 | `status.go`, `list.go`, output helpers |
| 11 `feat/dry-run` | FEA-07 | `run.go`, config `Order` |
| 12 `feat/windows-jobs` | FEA-18 | `sysproc_windows.go`, `procid_windows.go` |
| 13 `docs/docker-variant` | FEA-19 | `Dockerfile*`, README, `Makefile` |

### Safe to run in parallel (different worktree branches)

- Day one, fully parallel: track 0 (FEA-20), track 1 (CI), track 2 (api), track 4
  (config), track 9 (launcher output), track 12 (Windows) — disjoint files. Track 13
  (Docker) is independent except `Makefile`/README overlap with track 1.
- **CLI-touching tracks merge after FEA-20**, sequentially:
  FEA-20 → FEA-04 → FEA-05 → FEA-11 → FEA-06 → FEA-07 → FEA-14. They may be developed in
  parallel against the FEA-20 branch, but rebasing before FEA-20 merges means redoing
  flag registration — prefer waiting for FEA-20 or branching off it.
- Track 7 develops in parallel but merges after track 9's launcher parts (FEA-15/16).
- Track 9 internal order is fixed (FEA-15 → FEA-16 → FEA-17); FEA-17's design note can
  start early.
- Track 12 is independent code-wise; its Windows tests only run after FEA-01.

### Merge hotspots

- `cmd/launch-maestro-cli/`: FEA-20 (touches every file) → FEA-04 → FEA-05 → FEA-11 →
  FEA-06 → FEA-07 → FEA-14.
- `go.mod` / `go.sum`: FEA-20 (pflag) after the REFACTORING dependency tasks.
- `internal/config/`: FEA-08 → FEA-09 → FEA-10 → FEA-05 (validation) → FEA-15 (`output`).
- `internal/launcher/`: FEA-15 → FEA-16 → FEA-17 → FEA-12 → FEA-14; FEA-11's `StopAll`
  options coordinate with FEA-14.
- `Makefile` / workflows: FEA-01 → FEA-02 → FEA-19.
- README / `.agents` / specs: FEA-20 rewrites the flag documentation; later tasks amend
  it — expect small conflicts. Re-check REF-14's module map and platform matrix after
  FEA-08/09/10 and FEA-18.

### Cross-file dependencies

- FEA-20 first: it defines the flag contract every other CLI feature builds on, and it
  is the only task that intentionally breaks the user-visible CLI contract.
- FEA-01 makes BUG-24/BUG-25 and FEA-18 fully verifiable — prioritize it alongside FEA-20.
- FEA-11 is the operator escape hatch referenced by BUG-06/BUG-07 refusals — land early.
- FEA-03 builds on BUG-16/17 and REF-04/11; breaking `Validate` is allowed (no consumers).
- FEA-08/09 build on REF-15/07 and must preserve REF-12 durability.
- FEA-12 builds on BUG-05 and REF-01/03/05; FEA-16 uses BUG-04/07 semantics via REF-04.
- Every dependency addition (only pflag in this phase) reports a measured size delta
  against REF-18's baseline.
- Out of scope for every task: supervision/restart policies; lowering the Go version.
