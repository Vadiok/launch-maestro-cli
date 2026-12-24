# FEATURES.md — Enhancements, hardening and tooling improvements

Reviewed: `main` @ `4cb0f62` (2026-12-24).
Scope: everything that is not a defect — new capabilities, API/UX improvements,
CI/release/Docker work and refactors. Defects live in `BUGS.md`.

## How to work with this file

- One task = one branch = one PR unless noted otherwise.
- A task is done only when every checkbox is ticked.
- Global definition of done: `make test`, `make lint`, `go test -race ./...` green;
  Windows/macOS cross-builds compile; README/docs updated for user-visible changes.

Priority: **High** — do first, unblocks verification of other work; **Medium** —
clear user/consumer value; **Low** — polish and hygiene.

---

## FEA-01 · High · Run tests on Windows and macOS in CI

**Area:** `.github/workflows/ci.yml`.

**Problem.** Tests run only on `ubuntu-latest`, while the riskiest code is
platform-specific: `taskkill` trees, `cmd.exe` / `CommandLineToArgvW` quoting,
darwin sysctl start time. Windows-tagged tests never execute anywhere in CI;
cross-build only compiles.

**Acceptance checklist**
- [ ] Test job uses a matrix: `ubuntu-latest`, `macos-latest`, `windows-latest`.
- [ ] Windows-tagged tests (`shell_windows_test.go`, `shellcmd_windows_test.go`, …) actually run and pass.
- [ ] `-race` enabled where supported; documented where it is not.
- [ ] Module/build caching works on all three OSes; total CI time stays reasonable.
- [ ] A deliberately failing platform-specific test is caught by the matrix (one-off verification).

---

## FEA-02 · High · Release workflow: test gate, UPX decision, provenance

**Area:** `.github/workflows/release.yml`, `Makefile` (release targets).

**Problem.** The release workflow runs no tests or lint on the tag — only the
local `make release` does, and a tag can be pushed directly. UPX `--best` on Linux
binaries frequently triggers antivirus false positives. Checksums exist (good),
but there is no build provenance.

**Acceptance checklist**
- [ ] Tests + lint run on tag push (reusable workflow shared with CI, or a gate job before build).
- [ ] UPX removed or made opt-in via an explicit workflow input; decision recorded in the workflow/README.
- [ ] `actions/attest-build-provenance` (or equivalent) added for the released artifacts.
- [ ] Checksum generation preserved; release notes/instructions updated.
- [ ] Dry-run verified (test tag or `act`): gate fails on a broken test, artifacts attest on success.

---

## FEA-03 · Medium · Complete the public `api` surface for the GUI use case

**Area:** `api/api.go`, `api/api_test.go`.

**Problem.** External consumers (the stated Wails GUI goal) cannot query process
status: the CLI reaches into `launcher.NewPIDStore` directly, which is internal.
`api.Validate` discards warnings and its doc points consumers to `internal/config`,
which they cannot import. `Runner.Stop` / `StopAll` discard `StopResult`, so callers
cannot distinguish "stopped" from "left untouched".

**Acceptance checklist**
- [ ] `Runner.Status()` (tracked entries with running/stopped state) and `Runner.Running()` added, without exposing internal packages.
- [ ] Stop/StopAll return an api-level result type (stopped / gone / left-untouched counts).
- [ ] Warnings are obtainable: `ValidateWithWarnings` or a changed `Validate` signature (breaking change documented).
- [ ] Doc comments no longer reference `internal/...` for external consumers.
- [ ] Tests cover the new methods; a compile-only example demonstrates usage from outside the module.
- [ ] README/api docs updated.

---

## FEA-04 · Medium · Configurable logging and a single warning stream

**Area:** `cmd/launch-maestro-cli/main.go`, `internal/logger`, subcommand warning output.

**Problem.** `logger` supports level/format/options but the CLI exposes none of
it. Warnings go to stdout in `add`/`validate` but to stderr (slog) in `run`/`stop`
— inconsistent for scripting.

**Acceptance checklist**
- [ ] Global `-log-level` and `-log-format` flags wired into `logger.New` (defaults unchanged).
- [ ] All warnings go to stderr in every subcommand; stdout carries only result output.
- [ ] Tests capture both streams and assert placement.
- [ ] README documents the flags and the stream contract.
- [ ] Merged after BUG-06 so the new debug level does not re-expose secrets.

---

## FEA-05 · Medium · Comment-preserving config edits

**Area:** `internal/config/config.go` (`Save`, `AddCommand`, `RemoveCommand`), `init` path.

**Problem.** `Save` re-marshals the whole config, so `add` / `remove` / `init`
destroy comments, key order and anchors in user-edited files.

**Acceptance checklist**
- [ ] `add`/`remove` perform surgical edits via `yaml.Node`, preserving comments, order and anchors of untouched parts.
- [ ] New files (init/add to empty) keep a clean deterministic format.
- [ ] Atomic write (temp + rename) and `0600` permissions preserved.
- [ ] Round-trip tests with a commented, anchored fixture file.
- [ ] Strict parsing (`KnownFields`) and multi-document rejection unchanged.

---

## FEA-06 · Medium · Support YAML anchors/aliases in `StringOrList`

**Area:** `internal/config/config.go` (`StringOrList.UnmarshalYAML` — used by
`args`, `depends_on`, `health_check.command`).

**Problem.** `AliasNode` is explicitly rejected, so natural YAML reuse
(`args: *common_args`) fails although anchors are a core YAML feature.

**Acceptance checklist**
- [ ] `AliasNode` decodes its target (scalar and sequence anchors both work).
- [ ] Invalid targets produce the existing clear type error; recursive aliases fail safely.
- [ ] Tests: anchored args, anchored depends_on, anchored health-check command.
- [ ] README documents anchor support.
- [ ] Lands before FEA-05 so the node-based writer is built with aliases in mind.

---

## FEA-07 · Medium · `add` ergonomics: repeatable `--env`, command-name charset validation

**Area:** `cmd/launch-maestro-cli/main.go` (`addCmd`, `parseEnv`),
`internal/config` validation.

**Problem.** `--env "OPTS=a,b"` is impossible: comma is the separator with no
escaping. Meanwhile nothing forbids commas in command names, which `depends_on`
(comma-split) can then never reference.

**Acceptance checklist**
- [ ] `--env KEY=VAL` is repeatable (`flag.Var`); values may contain commas.
- [ ] Backward compatibility decided and documented (legacy comma-split form kept or deprecated with a warning).
- [ ] Command names containing commas are rejected by `add` and `validate` with a clear error (or an explicit documented alternative).
- [ ] Tests: repeated flags, comma values, invalid names, legacy form.
- [ ] README `add` flag table updated.

---

## FEA-08 · Low · Batch the `status` pruning into one store update

**Area:** `internal/launcher/pidstore.go`, `cmd/launch-maestro-cli/main.go` (`statusCmd`).

**Problem.** `status` calls `Delete` per stopped entry; each call is a full
flock + read + write + rename cycle — N rewrite cycles for N dead processes.

**Acceptance checklist**
- [ ] All stopped entries are pruned in a single `update` pass (one lock, one write).
- [ ] Output and exit codes unchanged; no write when nothing is pruned.
- [ ] Test asserts a single write cycle for multiple dead entries (via a counting seam or file mtime/content checks).
- [ ] `-race` green; starts after BUG-02 to avoid pidstore conflicts.

---

## FEA-09 · Low · Lower the `go` directive to the real minimum

**Area:** `go.mod`, `.github/workflows/ci.yml`, `Dockerfile`, README.

**Problem.** `go 1.27.5` pins a patch version, forcing every library consumer
(the GUI) onto that toolchain or newer. Nothing in the code appears to need it
(range-over-int needs 1.22; slog 1.21; `exec.Cmd.Cancel`/`WaitDelay` 1.20).

**Acceptance checklist**
- [ ] Actual minimum identified by building and testing with an older toolchain (candidate: 1.22/1.23).
- [ ] `go` directive set to that minimum; no `toolchain` pin unless justified.
- [ ] CI tests on both the minimum and the latest Go (coordinate with FEA-01 matrix).
- [ ] Docker builder image and README requirements updated.
- [ ] An external module on the minimum toolchain can import `api` (compile check).

---

## FEA-10 · Low · CLI structure refactor

**Area:** `cmd/launch-maestro-cli/` (split `main.go` per subcommand),
`internal/config/config.go` (`hasCommand`).

**Problem.** `main.go` is ~660 lines mixing ten subcommands and table rendering;
`absPath + ".pids.json"` is duplicated in four places; `hasCommand` is an O(n²)
linear scan although a names map already exists during validation.

**Acceptance checklist**
- [ ] Subcommands split into per-command files; `main.go` holds only wiring.
- [ ] One `pidStorePath(configPath)` helper used everywhere.
- [ ] Dependency validation reuses the names map (no behavior change).
- [ ] All existing tests pass unchanged; `make lint` clean; no exported behavior differences.
- [ ] Scheduled last among all `main.go` work to avoid rebases (see ordering).

---

## FEA-11 · Low · Fail-fast policy when a detached PID cannot be persisted

**Area:** `internal/launcher/pidstore.go` (`Put`), `internal/launcher/launcher.go`
(`recordProcess`).

**Problem.** If persistence fails, `Put` only warns: the detached process is
running but untracked — exactly the orphan scenario the tool exists to prevent.

**Acceptance checklist**
- [ ] Policy decided and documented: fail the launch (and terminate the just-started process) or exit non-zero with a loud warning.
- [ ] Implementation matches the policy; the failure names the command and the store path.
- [ ] Test with an unwritable store location covers the chosen policy.
- [ ] README "PID file" section documents the behavior.
- [ ] Starts after BUG-01/BUG-02 (same code area).

---

## FEA-12 · Low · Docker: document distroless limits, offer a shell-capable variant

**Area:** `Dockerfile`, `README.md`, `Makefile`.

**Problem.** The distroless image has no `/bin/sh` and no user binaries, so
`shell: true` and most configured commands cannot work inside it. README only
mentions the detach nuance.

**Acceptance checklist**
- [ ] README documents the distroless limitation explicitly (no shell, bring your own binaries).
- [ ] Optional alpine/busybox variant (`Dockerfile.alpine` + `make docker-build-alpine`) or a documented decision to skip it.
- [ ] Smoke test: `shell: true` command works in the shell-capable variant.
- [ ] Version build-arg wiring preserved in both variants.

---

## Execution order and parallelization

### Hard ordering constraints

| Task | Must follow | Reason |
| --- | --- | --- |
| FEA-02 | FEA-01; BUG-12 (merge order) | Reuses the CI test workflow as the release gate; both touch `Makefile`. |
| FEA-04 | BUG-06 | Exposing a debug level before argv redaction would re-leak secrets. |
| FEA-05 | FEA-06 | The node-based writer must handle anchors from day one. |
| FEA-08 | BUG-02 | Same `pidstore.go` update/remove code. |
| FEA-11 | BUG-01, BUG-02 | Same pidstore/launcher code; builds on the fixed identity logic. |
| FEA-10 | BUG-04, BUG-05, BUG-08, BUG-11, BUG-14, FEA-04, FEA-07, FEA-03 (merge order) | Every `main.go` change lands first; the refactor goes last to avoid rebases. |
| FEA-03 | BUG-04, BUG-05, BUG-08 (merge order, soft) | Signature changes touch the same `main.go` call sites. |
| FEA-07 | BUG-04, BUG-05 (merge order, soft) | Both edit `main.go` flag/dispatch code. |
| FEA-09 | FEA-01 (coordinate) | The min-version job plugs into the new CI matrix. |

### Recommended tracks (one branch per track)

| Track / branch | Tasks in order | Files owned |
| --- | --- | --- |
| 1 `ci/matrix-and-release` | FEA-01 → FEA-02 | `ci.yml`, `release.yml`, `Makefile` |
| 2 `feat/api-surface` | FEA-03 | `api/` (+ `main.go` call sites at merge time) |
| 3 `feat/logging` | FEA-04 | `main.go` flags, `internal/logger` |
| 4 `feat/config-editing` | FEA-06 → FEA-05 | `internal/config/config.go` |
| 5 `feat/add-ergonomics` | FEA-07 | `addCmd`, config validation |
| 6 `feat/pidstore-policy` | FEA-08 → FEA-11 | `pidstore.go`, `recordProcess` |
| 7 `chore/go-min-version` | FEA-09 | `go.mod`, CI matrix, `Dockerfile` |
| 8 `refactor/cli-structure` | FEA-10 | `cmd/launch-maestro-cli/*` |
| 9 `docs/docker-variant` | FEA-12 | `Dockerfile*`, README, `Makefile` |

### Safe to run in parallel (different branches)

- **Day one, fully parallel:** track 1 (FEA-01), track 4 (FEA-06), track 7 (FEA-09),
  track 2 (FEA-03 api-side code) — disjoint files.
- Track 6 runs in parallel with everything except BUG-01/BUG-02 (merge after them).
- Tracks 3 and 5 develop in parallel but merge after the `main.go` bug fixes
  (BUG-04/BUG-05) and after BUG-06 for track 3.
- Track 9 is independent except `Makefile`/README overlap with track 1 — merge after
  FEA-02 or accept a trivial rebase.
- Track 8 (FEA-10) is the final `main.go` task; nothing else touches `cmd/` while it is open.

### Merge hotspots

- `main.go`: BUG-04/05/08/11/14 → FEA-03 call sites → FEA-04 → FEA-07 → FEA-10.
- `pidstore.go`: BUG-01 → BUG-02 → BUG-05 → FEA-08 → FEA-11.
- `Makefile`: BUG-12 → FEA-02 → FEA-12.
- `README.md`: touched by many tasks; expect small, easy-to-resolve conflicts.

### Cross-file dependencies (see BUGS.md)

- FEA-01 unverified-in-CI fixes: BUG-09 (Windows env) and the Windows side of BUG-03
  become verifiable only after FEA-01 — prioritize it.
- BUG-13 (AGENTS.md) should be re-checked after FEA-05/FEA-06 change config behavior.