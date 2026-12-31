# Tasks: Fix Process Safety and State Defects

**Input**: Design documents from `/home/tvv/Projects/golang/launch-maestro-cli/specs/009-fix-process-safety-defects/`

**Prerequisites**: plan.md (required), spec.md (required for user stories), research.md, data-model.md, contracts/cli.md, contracts/api.md, quickstart.md

**Tests**: Required by feature spec FR-033 and BUGS.md DoD: every defect scenario and acceptance criterion needs regression verification (colocated Go tests, race-clean, cross-platform build gates). Tests are listed first within each story and must fail before the corresponding implementation.

**Organization**: Tasks are grouped by user story (US1–US6) to enable independent implementation and testing. Paths follow the existing single-project Go layout (`cmd/launch-maestro-cli`, `internal/config`, `internal/launcher`, `api`).

## Format: `[ID] [P?] [Story] Description`

- **[P]**: Can run in parallel (different files, no dependencies on incomplete tasks)
- **[Story]**: Which user story this task belongs to (US1–US6)
- Include exact file paths in descriptions
- Constrained fields cite `data-model.md` and the exact `Entity.field` where applicable

## Path Conventions

- **Single project**: Go packages at repository root (`api/`, `cmd/launch-maestro-cli/`, `internal/{config,launcher,logger}/`), colocated `*_test.go` files.

---

## Phase 1: Setup (Shared Infrastructure)

**Purpose**: Confirm baseline and toolchain constraints before any bug-fix work; no dependency changes allowed.

- [x] T001 Verify working branch/worktree context (`009-fix-process-safety-defects`) and run baseline gates from repo root: `make fmt-check && make vet && go build ./... && GOOS=windows go build ./... && GOOS=darwin go build ./...`; record baseline failures without changing code.
- [x] T002 Confirm `go.mod` stays on Go 1.27.5 with exactly the existing three dependencies (`gopkg.in/yaml.v3`, `github.com/mattn/go-shellwords`, `golang.org/x/sys`) and `.golangci.yml` `run.go: "1.27"`; no new runtime or test dependencies.

---

## Phase 2: Foundational (Blocking Prerequisites)

**Purpose**: Shared type declarations, test helpers, and injection scaffolding required by multiple stories.

**⚠️ CRITICAL**: No user story implementation can begin until this phase is complete.

- [x] T003 [P] Add shared launcher test helpers in `internal/launcher/testhelpers_test.go`: short stop-grace helper, TERM-ignoring process-group fixture (`sh -c 'trap "" TERM; sleep 60 & wait'`), wait-for-gone/group helpers, and captured slog logger helper used by US1/US2/US3/US4/US6 tests.
- [x] T004 [P] Add shared launcher contract types in `internal/launcher/pidstore.go` and `internal/launcher/launcher.go` with no behavior change yet: `LivenessState` enum values `LivenessTracked`, `LivenessUnverifiable`, `LivenessGone`, `LivenessReused`, `LivenessNotTracked` per `data-model.md` §Tracked process entry liveness mapping, plus `ErrCommandsAlreadyRunning` and `RunningCommandsError{Names []string}` (implementing `Error()` and `Unwrap()`).
- [x] T005 [P] Add unexported `envResolved bool` field to `Config` in `internal/config/config.go` (per `data-model.md` §Configuration `envResolved`) and stub `func (c *Config) PrepareForRun() error` to be completed in US4; ensure `Load`/`LoadRaw` behavior is unchanged until T034.
- [x] T006 [P] Add typed `usageError` (`type usageError struct { err error }`, `Error()`, `Unwrap()`), `newUsageError`, and `errors.As`-based `isUsageError` in `cmd/launch-maestro-cli/main.go` per `data-model.md` §CLI error classification and exit status, without changing existing call sites yet.

**Checkpoint**: Foundation ready - user stories can proceed in dependency order (US1 → US2 → US3 → US4/US5/US6 as documented below).

---

## Phase 3: User Story 1 - Stop exactly the tracked process group, and only report success when it is gone (Priority: P1) 🎯 MVP

**Goal**: Stop honors the full grace period, escalates only after grace, reports success only after the whole process group is gone, never signals a reused PID, never falls back to raw PID after group disappearance, and uses the launch-time identity snapshot for updates/cleanup (BUG-01..BUG-05).

**Independent Test**: `go test -race ./internal/launcher/... -run 'Test.*(Stop|Grace|Escalat|Group|PIDReuse|Snapshot)'` plus quickstart Scenario 1 and 2.

### Tests for User Story 1

- [x] T007 [US1] Add stop grace/escalation tests in `internal/launcher/pidstore_test.go`: graceful signal delivery returns before exit; full grace wait; escalation only after grace; success only after group gone; group survives forced window → `StopResultLeftUntouched` + error + entry kept; context cancellation → `LeftUntouched` + ctx error + entry kept. Cite `data-model.md` §Process group and stop outcome (`StopResult` table, stop sequence steps 2–4).
- [x] T008 [US1] Add group-liveness, no-raw-PID-fallback, and PID-reuse tests in `internal/launcher/pidstore_test.go` and `internal/launcher/processgroup_linux_test.go`: leader exits with surviving descendant does not report success; `ESRCH` group signal maps to group gone without raw-PID signal; PID reuse during grace and after forced termination treated stopped/gone without signaling unrelated process; conditional delete preserves a replacement entry. Cite `data-model.md` §Tracked process entry (`pid`, `startTime`) and snapshot rules.
- [x] T009 [US1] Add launch snapshot tests in `internal/launcher/launcher_test.go` and `internal/launcher/pidstore_test.go`: `Put(name, entry)` persists the launch snapshot without re-reading `processStartTime`; non-detached exit calls `Delete(name, entry)` with the same snapshot and preserves a replacement entry; `recordProcess` passes the captured snapshot. Cite `data-model.md` §Tracked process entry (`pid`, `startTime`).

### Implementation for User Story 1

- [x] T010 [US1] Refactor `internal/launcher/sysproc_unix.go`: split signal delivery (`signalProcessGroup(pid, sig)` using `syscall.Kill(-pid, sig)` only; `ESRCH` → `os.ErrProcessDone`) from exit waiting; remove raw-PID fallback (`signalPid`) and the 50 ms sleep/exit check from the graceful path; keep the forced group signal primitive for escalation; update build-tagged references.
- [x] T011 [US1] Rewrite the stop path in `internal/launcher/pidstore.go`: `terminateTracked` sends one verified graceful group signal; `waitForStop` owns the grace timer, `stopComplete(entry)` (identity reused OR `!processGroupAlive(pid)`), verified forced escalation after grace, bounded forced window (reuse `stopGrace`), `LeftUntouched`+error+keep-entry on survival/cancel/signal error, `Gone` on reused without signal, and conditional remove on snapshot; per `data-model.md` §Process group and stop outcome `StopResult` semantics.
- [x] T012 [US1] Change `PIDStore.Put`/`Delete` in `internal/launcher/pidstore.go` to accept `trackedProcess` snapshots (per `data-model.md` §Tracked process entry `pid` and `startTime`), and update `Launcher.launchCommand`/`recordProcess` in `internal/launcher/launcher.go` to capture the snapshot once at launch and pass it to `Put` and non-detached `Delete`; update all callers/tests.
- [x] T013 [US1] Add structured slog outcome logging for stop delivery/escalation/left-untouched in `internal/launcher/pidstore.go` (no env values, no raw-PID fallback), and update existing pidstore/launcher tests to the new stop semantics.

**Checkpoint**: User Story 1 is functional and testable independently.

---

## Phase 4: User Story 2 - Status, launch refusal, and restart never confuse "not verifiable" with "not running" (Priority: P1)

**Goal**: Distinguish tracked-running, unverifiable-live, gone, and reused; status renders unverifiable distinctly and prunes only gone/reused; launch/restart refuse with names and hints when unverifiable-live or left-untouched may be alive; partial stop-all keeps left-untouched in-memory tracking (BUG-06, BUG-07, BUG-13).

**Independent Test**: `go test -race ./internal/launcher/... ./cmd/launch-maestro-cli/... -run 'Test.*(State|Unverifiable|Restart|StopAll)'` plus quickstart Scenario 3.

### Tests for User Story 2

- [x] T014 [US2] Add liveness `State`/`States` tests in `internal/launcher/pidstore_test.go` covering tracked-running, unverifiable-live, gone, reused, not-tracked; `Running`/`IsRunning` safe semantics (true for tracked and unverifiable-live); legacy entry with `startTime == 0` protected; cite `data-model.md` §Tracked process entry liveness state mapping.
- [x] T015 [P] [US2] Add CLI status/prune tests in `cmd/launch-maestro-cli/main_test.go`: unverifiable rendered distinctly and retained; gone/reused pruned; tracked rendered running; cite `data-model.md` §Tracked process entry liveness state mapping and §CLI command behavior changes (`status`).
- [x] T016 [US2] Add launch/restart refusal tests in `internal/launcher/launcher_test.go` and `cmd/launch-maestro-cli/main_test.go`: refusal names commands and hints `stop-all`/`--force-unverified`; `-restart` refuses when left-untouched tracked/unverifiable remain, names them, preserves entries, returns non-zero with hint; verified gone/reused do not block; cite `data-model.md` §Tracked process entry liveness state mapping and §CLI error classification and exit status.
- [x] T017 [US2] Add StopAll tracking tests in `internal/launcher/launcher_test.go`: partial `StopAll` keeps left-untouched names in `pids`, full success empties; cite `data-model.md` §Launcher / Runner state (`pids`) and §Process group and stop outcome (`StopAllReport` counts/per-name results).

### Implementation for User Story 2

- [x] T018 [US2] Implement `LivenessState`, `PIDStore.State`, and `PIDStore.States` in `internal/launcher/pidstore.go` mapping `confirmIdentity`/`identityStateOf` to tracked/unverifiable/gone/reused/not-tracked; update `Running`/`IsRunning` to safe semantics; cite `data-model.md` §Tracked process entry liveness state mapping.
- [x] T019 [US2] Update `statusCmd`, `pruneStopped`, and `printStatusTable` in `cmd/launch-maestro-cli/main.go` to use `States()`: render unverifiable distinctly, prune only gone/reused, never delete unverifiable-live; cite `data-model.md` §Tracked process entry liveness state mapping.
- [x] T020 [US2] Implement active-command/restart refusal helpers and messages in `internal/launcher/launcher.go` using `States()`: tracked + unverifiable-live block, names + hints, restart refusal preserves left-untouched entries, gone/reused do not block; cite `data-model.md` §Tracked process entry liveness state mapping and §CLI error classification and exit status.
- [x] T021 [US2] Change internal `PIDStore.stopAll` in `internal/launcher/pidstore.go` to return per-name `map[string]StopResult` alongside `StopAllReport`, and update `Launcher.StopAll` in `internal/launcher/launcher.go` to remove from `l.pids` only `StopResultStopped`/`StopResultGone` names, retaining `LeftUntouched`; cite `data-model.md` §Launcher / Runner state (`pids`) and §Process group and stop outcome (`StopAllReport`).

**Checkpoint**: User Story 2 works independently (status/prune/refusal/stop-all tracking).

---

## Phase 5: User Story 3 - Concurrent launches are serialized without blocking inspection or stop (Priority: P1)

**Goal**: Separate launch lock from short store-update lock; context-cancellable acquisition; no same-process self-deadlock; degraded mode warns and proceeds; every launch entry point shares the running check + guard with typed refusal; guard released on failure/interruption (BUG-08, BUG-09, BUG-17).

**Independent Test**: `go test -race ./internal/launcher/... ./api/... ./cmd/launch-maestro-cli/... -run 'Test.*(Lock|Guard|Concurrent|Degrad|Restart)'` plus quickstart Scenario 4.

### Tests for User Story 3

- [x] T022 [P] [US3] Add lock model tests in `internal/launcher/pidstore_test.go`: dedicated `<store>.launch.lock` vs short `<store>.lock`; `update()` succeeds while launch lock held; two stores for one path serialize without self-deadlock; canceled pending acquisition aborts <= 1s; injected `lockFile` returning `errFileLockUnavailable` logs a warning naming the lock path and proceeds; cite `data-model.md` §Launch guard and lock model (resource/path/scope table).
- [x] T023 [P] [US3] Add shared guard tests in `internal/launcher/launcher_test.go` and `api/api_test.go`: `LaunchAllWithOptions` reloads store, clears transient load failure, refuses active commands with `*RunningCommandsError`/`ErrCommandsAlreadyRunning`; `Restart` stop+recheck under guard; two concurrent `api.Runner.Run` same store at most one succeeds with no overwritten entries; guard released on error/interruption; cite `data-model.md` §Launch guard and lock model and §Launcher / Runner state (`pidStoreErr`).
- [x] T024 [P] [US3] Add CLI delegation tests in `cmd/launch-maestro-cli/main_test.go`: run delegates guard/restart to launcher, refusal/restart refusal exit 1 with hints, no reliance on outer `Lock`/`stopRunningProcessesIfRestart`; cite `data-model.md` §CLI error classification and exit status.

### Implementation for User Story 3

- [x] T025 [US3] Make file locking context-aware in `internal/launcher/filelock_unix.go`, `internal/launcher/filelock_windows.go`, and `internal/launcher/filelock_other.go`: `acquireFileLock(ctx, path)` polls non-blocking (`LOCK_EX|LOCK_NB` Unix `flock`, `LOCKFILE_FAIL_IMMEDIATELY` Windows `LockFileEx`) honoring `ctx.Done()`; `filelock_other.go` returns `errFileLockUnavailable`; update existing callers/tests.
- [x] T026 [US3] Refactor `PIDStore` in `internal/launcher/pidstore.go`: add `launchLockPath = path + ".launch.lock"`, remove `launchLockHeld` and the skip in `update()`, make `Lock(ctx)` acquire the launch lock with degraded warning naming path on `errFileLockUnavailable`, keep `update()` on short `lockPath`, add unexported `lockFile` injection field defaulting to platform `acquireFileLock`; cite `data-model.md` §Launch guard and lock model (store update lock vs launch lock rows and seam).
- [x] T027 [US3] Add `LaunchOptions{Restart bool}`, `LaunchAllWithOptions`, shared guard (lock → reload → clear `pidStoreErr` on success → `States` check → restart stop+recheck → launch → defer unlock), typed refusal, and `LaunchAll` delegation in `internal/launcher/launcher.go`; cite `data-model.md` §Launch guard and lock model, §Tracked process entry liveness state mapping, §Launcher / Runner state (`pidStoreErr`).
- [x] T028 [US3] Update `run()` in `cmd/launch-maestro-cli/main.go` to delegate to `launchAllWithOptions`/`LaunchAllWithOptions` and remove outer `store.Lock()`/`Load()`/`stopRunningProcessesIfRestart`; format refusal/restart errors with hints; cite `data-model.md` §CLI error classification and exit status and §Tracked process entry liveness state mapping.
- [x] T029 [US3] Re-export `ErrCommandsAlreadyRunning` and `RunningCommandsError` from `api/api.go` (additive only), document shared guard/refusal in `api` comments, and confirm `Runner.Run` uses the launcher guard; cite `data-model.md` §Launcher / Runner state and `contracts/api.md` §Additive error exports.

**Checkpoint**: User Story 3 works independently; status/stop remain prompt during long launches.

---

## Phase 6: User Story 4 - Repeated runs and programmatic configuration behave predictably (Priority: P2)

**Goal**: Per-run state reset; nil-safe interruption errors; deadline during delay classified as not started; transient store load failure cleared on reload; Windows case-insensitive env last-wins, Unix case-sensitive; programmatic config gets defaults and env expanded once (BUG-11, BUG-12, BUG-14, BUG-15, BUG-16).

**Independent Test**: `go test -race ./internal/launcher/... ./api/... ./internal/config/... -run 'Test.*(Reuse|Deadline|Reload|Env|Runner|Prepare)'` plus quickstart Scenario 6.

### Tests for User Story 4

- [x] T030 [US4] Add launcher reuse/error tests in `internal/launcher/launcher_test.go`: per-run reset of `skipped`, `failed`, `pids`; `interruptionError` returns nil when `ctx.Err() == nil` (no `%!w(<nil>)`); deadline during delay yields skipped/not-started with `errors.Is(err, context.DeadlineExceeded)`; cite `data-model.md` §Launcher / Runner state (`skipped`, `failed`, `pids`).
- [x] T031 [US4] Add store reload tests in `internal/launcher/launcher_test.go`: transient load failure cleared on successful guarded reload; corrupt store still refused with error wrapping `ErrPIDStoreLoad`; cite `data-model.md` §Launcher / Runner state (`pidStoreErr`).
- [x] T032 [US4] Add env normalization tests in `internal/launcher/launcher_test.go`: pure `buildEnvWithPolicy` with Windows policy collapses `Path`/`PATH` case variants to one deterministic last-wins entry; Unix policy keeps distinct keys; single pass, no duplicates; cite `data-model.md` §Configuration env merge rules.
- [x] T033 [P] [US4] Add programmatic defaults/expansion tests in `api/api_test.go` and `internal/config/config_test.go`: `NewRunner` applies defaults (`detach: true`, health-check interval 1s/timeout 10s) and expands raw placeholders once; `LoadConfig` result not double-expanded; `LoadConfigRaw`/hand-built config expanded once by runner; caller config not mutated; expansion error returned from `Run`; cite `data-model.md` §Configuration (`envResolved`, defaults/env expansion contract) and §Launcher / Runner state (`prepareErr`).

### Implementation for User Story 4

- [x] T034 [P] [US4] Implement `Config.PrepareForRun()` in `internal/config/config.go` (expand once guarded by `envResolved`, then `setDefaults`; idempotent), mark `envResolved` in `Load` only, leave `LoadRaw` unresolved; cite `data-model.md` §Configuration (`envResolved`, defaults/env expansion contract).
- [x] T035 [US4] Update `api.NewRunner`/`Runner.Run` in `api/api.go` to copy config preserving `envResolved`, call `PrepareForRun`, store `prepareErr`, and return it from `Run` before launch; keep `NewRunner` signature unchanged; cite `data-model.md` §Launcher / Runner state (`prepareErr`) and §Configuration (`envResolved`).
- [x] T036 [P] [US4] Implement per-run state reset (`skipped`, `failed`, `pids`) at the start of `LaunchAllWithOptions` under `launchMu`, nil-safe `interruptionError`, and deadline/cancel-wrapped `errCommandNotStarted` in `awaitStart` in `internal/launcher/launcher.go`; cite `data-model.md` §Launcher / Runner state (`skipped`, `failed`, `pids`).
- [x] T037 [US4] Implement `buildEnvWithPolicy` single-pass normalized env merge in `internal/launcher/launcher.go` (Windows case-insensitive last-wins, Unix case-sensitive, O(N+M)); cite `data-model.md` §Configuration env merge rules.
- [x] T038 [US4] Ensure guarded store reload clears `pidStoreErr` on success and preserves corrupt refusal in `internal/launcher/launcher.go` (coordinate with T027); cite `data-model.md` §Launcher / Runner state (`pidStoreErr`).

**Checkpoint**: User Story 4 works independently.

---

## Phase 7: User Story 5 - CLI and configuration operations do not leak secrets or misclassify errors (Priority: P2)

**Goal**: `list` shows file as written; typed usage errors via unified path; whitespace/env key parsing; cycle-safe cascade removal + warning refresh; decoder-based YAML multi-doc detection (BUG-18..BUG-23).

**Independent Test**: `go test -race ./cmd/launch-maestro-cli/... ./internal/config/... ./api/... -run 'Test.*(List|Usage|Parse|Remove|Warning|YAML|Document)'` plus quickstart Scenarios 7–11.

### Tests for User Story 5

- [x] T039 [US5] Add list/secret tests in `cmd/launch-maestro-cli/main_test.go`: `list` uses `LoadRaw`, preserves `${VAR}` placeholders, never outputs resolved secrets, renders all columns with DETACH default `true`; `validate` still uses `Load`; cite `data-model.md` §Configuration (`Commands`, defaults) and §CLI command behavior changes (`list`).
- [x] T040 [US5] Add typed usage-error tests in `cmd/launch-maestro-cli/main_test.go`: global and subcommand parse errors exit 2 through `usageError`; operational error message starting `invalid value ` exits 1; `-restart` with subcommand/unknown subcommand/missing required flag/malformed env key exit 2; no message-prefix matching; cite `data-model.md` §CLI error classification and exit status.
- [x] T041 [US5] Add flag parsing tests in `cmd/launch-maestro-cli/main_test.go`: `parseStringList` trims single/comma forms and drops empty items; `parseEnv` trims keys/values, rejects missing `=`, empty key, whitespace-containing key with usage error; cite `data-model.md` §CLI command behavior changes (`--depends_on`/`--env`).
- [x] T042 [P] [US5] Add removal tests in `internal/config/config_test.go` and `api/api_test.go`: cyclic A↔B hand-built config cascade returns defined error without panic/mutation; non-cascade dependents error unchanged; successful removal refreshes `Warnings` (removed command warning gone, unrelated warning remains); cite `data-model.md` §Configuration (`Commands`, `Warnings`, removal closure).
- [x] T043 [US5] Add YAML document tests in `internal/config/config_test.go`: column-0 `---` inside multi-line quoted scalar loads; genuine multi-doc rejected with config path; trailing `---` tolerated; leading `---` opens first document; duration violations precedence preserved; cite `data-model.md` §Configuration YAML document detection.

### Implementation for User Story 5

- [x] T044 [P] [US5] Update `listCmd` in `cmd/launch-maestro-cli/main.go` to load with `config.LoadRaw` while keeping all columns and DETACH default `true`; cite `data-model.md` §CLI command behavior changes (`list`).
- [x] T045 [US5] Replace `isUsageError`/`isFlagParseError` in `cmd/launch-maestro-cli/main.go` with typed `usageError` classification; wrap all `FlagSet.Parse` errors (init/add/remove/stop/stop-all) and usage sentinel errors with `newUsageError`; switch global flag parsing to a `ContinueOnError` FlagSet routed through the unified error path; cite `data-model.md` §CLI error classification and exit status.
- [x] T046 [US5] Update `parseStringList` and `parseEnv` in `cmd/launch-maestro-cli/main.go` for consistent whitespace trimming and malformed env-key rejection; update the README add-command flag table; cite `data-model.md` §CLI command behavior changes (`--depends_on`/`--env`).
- [x] T047 [P] [US5] Rewrite `Config.RemoveCommand`/`dependentsOf` in `internal/config/config.go` to iterative cycle-safe removal closure with defined cycle error, no mutation on failure, rollback on validation error, and warnings refresh via `validate()` on success; cite `data-model.md` §Configuration (`Commands`, `Warnings`, removal closure).
- [x] T048 [US5] Replace line-scan YAML document detection (`firstYAMLDocument`, `findYAMLSeparators`, `isYAMLSeparator`, `isYAMLComment`) in `internal/config/config.go` with decoder-based first-document decode + second-document `yaml.Node` check tolerating trailing empty separator, preserving `collectDurationViolations` precedence; remove obsolete helpers/tests; cite `data-model.md` §Configuration YAML document detection.

**Checkpoint**: User Story 5 works independently.

---

## Phase 8: User Story 6 - Cross-platform termination and liveness match documented guarantees (Priority: P2)

**Goal**: Platforms without start-time still terminate their own timed-out/interrupted command group with one-time warning while stop-path safety stays strict; Windows graceful stop tries console control event then graceful tree fallback, escalates to forced tree only after grace with no leader-only forced kill during grace; Windows exit code 259 detected gone (BUG-10, BUG-24, BUG-25).

**Independent Test**: `go test -race ./internal/launcher/... -run 'Test.*(Unverified|Windows|ProcessGone|Stop)'` plus `GOOS=windows go build ./...` and Windows-only test compilation; quickstart Scenario 5 and 12.

### Tests for User Story 6

- [x] T049 [US6] Add platform-no-start-time tests in `internal/launcher/launcher_test.go`: `WithProcessStartTime` returning `(0,false)`; command timeout/interrupt kills own leader+group and emits exactly one warning; stop path still leaves unverifiable entry untouched without `--force-unverified`; cite `data-model.md` §Launcher / Runner state (`processStartTime`, `unverifiedWarned`) and §Platform policy matrix (Other Unix row).
- [x] T050 [P] [US6] Add Windows-only seam tests in `internal/launcher/sysproc_windows_test.go` (build-tagged windows): graceful order console ctrl event → `taskkill /T` without `/F`; no leader-only `TerminateProcess` during grace; forced `/T /F` only after grace; taskkill failure returns error; exit code 259 with exit time or signaled handle → gone, live → alive; cite `data-model.md` §Platform policy matrix (Windows row) and §Tracked process entry liveness state mapping.

### Implementation for User Story 6

- [x] T051 [P] [US6] Update `terminateProcessGroup`/`escalateProcessGroup` in `internal/launcher/launcher.go` to pass `allowUnverified=true` to `signalGroupAfterVerify` and emit one-time structured Warn when verification is unavailable; keep `PIDStore.Stop` strict; cite `data-model.md` §Launcher / Runner state (`unverifiedWarned`) and §Platform policy matrix.
- [x] T052 [US6] Implement Windows graceful/forced termination in `internal/launcher/sysproc_windows.go`: `GenerateConsoleCtrlEvent(CTRL_BREAK_EVENT)` when console attached + `taskkill /PID <pid> /T` (no `/F`) graceful; no leader-only `TerminateProcess` during grace; forced `taskkill /PID <pid> /T /F` after grace returning error on failure; unexported injectable ops seam for tests; keep Unix files unchanged; cite `data-model.md` §Platform policy matrix (Windows row).
- [x] T053 [US6] Implement Windows exit-code-259 liveness in `internal/launcher/sysproc_windows.go`: `processGone` uses `GetExitCodeProcess` plus `WaitForSingleObject(h,0)`/`GetProcessTimes` exit time, documents residual and `processGroupAlive` leader-handle approximation; cite `data-model.md` §Platform policy matrix (Windows row) and §Tracked process entry liveness state mapping.

**Checkpoint**: User Story 6 works independently; cross-compile gates green.

---

## Phase 9: Polish & Cross-Cutting Concerns

**Purpose**: Documentation, BUGS.md traceability, end-to-end validation, and full quality gates.

- [x] T054 [P] Update `README.md` per FR-031: stop grace/escalation and whole-group teardown, removed raw-PID fallback, restart refusal, unverifiable status/pruning, degraded locking, `list` as written, exit status classification (typed usage errors), Windows stop semantics/detached caveat, platform identity guarantees, env expansion contract.
- [x] T055 [P] Update `.agents/process-management.md` and `.agents/api-package.md` for PIDStore liveness/lock model/stop semantics, runner defaults/expansion once/typed refusal/reusable runner, platform guarantees; cite `data-model.md` §Launch guard and lock model, §Tracked process entry liveness state mapping, §Platform policy matrix.
- [x] T056 [P] Update `.agents/to-do/BUGS.md` checkboxes for BUG-01..BUG-25 only as each behavior, regression test, and documentation item is verified; record the FEA-01 Windows CI dependency for BUG-24/25 runtime verification.
- [x] T057 Run all `specs/009-fix-process-safety-defects/quickstart.md` scenarios under `/tmp/opencode/lm009`; record outcomes and fix any failures in the owning package files without expanding scope.
- [x] T058 Run full gates: `make fmt && make vet && make test && make lint && make fmt-check && go test -race ./... && GOOS=windows go build ./... && GOOS=darwin go build ./... && make cross-build`; verify coverage floors (`config` >= 90%, `launcher` >= 80%, `logger` >= 70%, overall >= 80%) and govulncheck clean; confirm `go.mod` unchanged.
- [x] T059 Final cross-check: verify BUG-01..BUG-25 and SC-001..SC-018 coverage against `spec.md`, plan/research/data-model/contracts consistency, no public API signature breaks (only additive error exports), and reviewer checklist markers untouched by implementation.

---

## Dependencies & Execution Order

### Phase Dependencies

- **Setup (Phase 1)**: T001–T002 can start immediately.
- **Foundational (Phase 2)**: T003–T006 depend on Setup; block all user story implementation.
- **User Stories (Phase 3–8)**: All depend on Foundational completion. Story order and hard dependencies follow BUGS.md:
  - **US1 (Phase 3)**: first; no dependency on other stories.
  - **US2 (Phase 4)**: depends on US1 stop path (`T007`–`T013`), because liveness/stop-all/restart refusal build on the corrected stop outcomes.
  - **US3 (Phase 5)**: depends on US1 + US2 (guard uses `States()` and stop/restart refusal helpers).
  - **US4 (Phase 6)**: depends on US1 + US3 (per-run reset/reload/guard integration in `launcher.go`; API prepare in `api.go`).
  - **US5 (Phase 7)**: independent of US1–US4 at file level (main.go config commands and config.go), but `run()` delegation in T028 must already be present; can proceed in parallel with US4 once US3 completes.
  - **US6 (Phase 8)**: T049/T051 depend on US1 + US2; T050/T052/T053 Windows files can be implemented in parallel after Foundational, with runtime verification deferred to FEA-01 Windows CI.
- **Polish (Phase 9)**: depends on all desired user stories; T057/T058 after T054–T056; T059 last.

### Within Each User Story

- Tests are written first and must fail before implementation tasks in the same story.
- Shared files (`pidstore.go`, `launcher.go`, `main.go`, `config.go`) create sequencing hotspots: only one task touching the same file runs at a time; [P] markers are applied only across disjoint files.
- Story complete before moving to next priority (or merge after its checkpoint).

### Parallel Opportunities

- Foundational: T003, T004, T005, T006 touch disjoint files and can run in parallel.
- US2: T015 (`main_test.go`) can run in parallel with T014 (`pidstore_test.go`); T016/T017 sequence on `launcher_test.go`/`main_test.go`.
- US3 tests: T022 (`pidstore_test.go`), T023 (`launcher_test.go`+`api_test.go`), T024 (`main_test.go`) touch disjoint files and can run in parallel.
- US4: T033 (`api_test.go`+`config_test.go`) can run in parallel with launcher tests; T034 (`config.go`) and T036 (`launcher.go`) can be implemented in parallel after their tests.
- US5: T042/T043 sequence on `config_test.go`; T044 (`main.go` list) and T047 (`config.go` removal) touch disjoint files; T045/T046 sequence after T044 on `main.go`; T048 after T047 on `config.go`.
- US6: T050 (`sysproc_windows_test.go`) can be written in parallel with T049 (`launcher_test.go`); T051 (`launcher.go`) and T052 (`sysproc_windows.go`) are disjoint files.
- Polish: T054 (README), T055 (`.agents/*.md`), T056 (BUGS.md) can run in parallel.

---

## Parallel Example: User Story 3 Tests

```bash
# Disjoint test files, write in parallel before implementation:
go test ./internal/launcher/... -run TestPIDStore_Lock  # T022 pidstore_test.go
go test ./internal/launcher/... ./api/... -run TestLaunch  # T023 launcher_test.go + api_test.go
go test ./cmd/launch-maestro-cli/... -run TestRun  # T024 main_test.go
```

## Parallel Example: Polish Docs

```bash
# T054, T055, T056 touch different documentation files:
README.md
.agents/process-management.md .agents/api-package.md
.agents/to-do/BUGS.md
```

---

## Implementation Strategy

### MVP First (User Story 1 Only)

1. Complete Phase 1 (Setup) and Phase 2 (Foundational).
2. Complete Phase 3 (US1: stop path, group wait, no raw-PID fallback, launch snapshot).
3. **STOP and VALIDATE**: run US1 tests (`go test -race ./internal/launcher/... -run 'Test.*(Stop|Grace|Escalat|Group|PIDReuse|Snapshot)'`) and quickstart Scenarios 1–2.
4. This is the MVP: stop no longer aborts early, never signals reused PIDs, and reports success honestly.

### Incremental Delivery

1. US1 (P1) → stop correctness MVP.
2. US2 (P1) → liveness/status/refusal/restart honesty.
3. US3 (P1) → non-blocking lock model and shared CLI/API launch guard.
4. US4 (P2) → reusable runner/programmatic config/env/state predictability.
5. US5 (P2) → CLI/config privacy, usage errors, whitespace, cycle-safe removal, YAML handling.
6. US6 (P2) → platform identity fallback and Windows stop/liveness.
7. Polish → docs, BUGS.md, quickstart validation, full gates.

### Parallel Team Strategy

- After Foundational, one developer can complete US1 then hand off to US2/US3; another can start US5 (main.go/config.go) in parallel once US3's `run()` delegation is merged; US6 Windows files can start early with compile-only verification until FEA-01 Windows CI is available.
- Respect merge hotspots: `pidstore.go` (US1 → US2 → US3), `launcher.go` (US1 → US2 → US3 → US4 → US6), `main.go` (US2 → US3 → US5), `config.go` (US4 → US5).

---

## Notes

- [P] tasks = different files, no dependencies on incomplete tasks
- [Story] label maps task to specific user story for traceability
- Each user story is independently completable and testable at its checkpoint
- Write failing regression tests before implementation; use `t.TempDir()` and stdlib-only tests
- Commit after each task or logical group with Conventional Commits
- Avoid: vague tasks, same-file parallel edits, cross-story dependencies that break independence
- Windows runtime tests for T050 require the FEA-01 Windows CI matrix; local gate is `GOOS=windows go build ./...` and `GOOS=windows go test -c ./internal/launcher`

---

## Phase 10: Convergence

**Purpose**: Close the remaining code, regression-test, and acceptance-ledger gaps found when auditing the implemented tree against `spec.md`, `plan.md`, `data-model.md`, and `.agents/to-do/BUGS.md`.

- [x] T060 [US1] Fix the stop escalation PID-reuse path in `internal/launcher/pidstore.go` (`waitForStop` Step 4, lines 1030–1046): when `terminateTracked(..., force=true)` returns `errGroupIdentityReused`, treat the tracked instance as gone — conditionally remove only the snapshot entry and return `StopResultGone` (or `StopResultStopped`) without signaling the reused PID/group, instead of returning `StopResultLeftUntouched` + error; keep `errGroupIdentityUnverified` handling unchanged. Add the BUG-04 acceptance regression test in `internal/launcher/pidstore_test.go` using `WithStartTimeRecheck` that flips after the first call, asserting a prompt `StopResultStopped`/`Gone`, entry removed, and no signal reaches the unrelated PID/group (FR-005, BUG-04).
- [x] T061 [US1] Add the two BUG-01 acceptance regression tests in `internal/launcher/pidstore_test.go` using `WithStopGracePeriod` and ready-file synchronization: (1) process with child ignores SIGTERM (`trap '' TERM; touch ready; sleep 30`, wait for ready) → `StopResultStopped`, whole group gone, entry removed; (2) leader exits gracefully ~200 ms–1 s after SIGTERM → Stop waits, `StopResultStopped`, no SIGKILL sent, no error. Replace or strengthen the existing `time.Sleep(50ms)`-based stop tests so they wait for trap installation and verify group teardown instead of passing vacuously (FR-001, FR-002, BUG-01).
- [x] T062 [US1] Add injectable per-`PIDStore` (not package-global, per Constitution V) seams for group signaling and group liveness so the forced-window survival path is deterministic; add the BUG-03 acceptance test in `internal/launcher/pidstore_test.go`: group survives even the SIGKILL escalation window → honest `StopResultLeftUntouched` + error wrapping `errStopGraceExpired`, entry kept (FR-003, BUG-03).
- [x] T063 [US4] Add the BUG-11 acceptance test in `internal/launcher/launcher_test.go`: run 1 fails a dependency and skips its dependent; a second `LaunchAll` on the same Launcher with a fresh context starts the dependent successfully (e.g., the dependency fails only on its first invocation via a marker file), proving per-run `failed`/`skipped`/`pids` state reset (FR-018, BUG-11).
- [x] T064 [US4] Add the BUG-16 acceptance test in `api/api_test.go`: construct a programmatic config with `HealthCheck{Timeout: 0}` and a hanging probe via `NewRunner`, assert `Runner.Run` is bounded by the default 10 s health-check timeout and returns the health-check timeout error; clean up any launched process (FR-022, BUG-16).
- [x] T065 [US6] Reconcile the BUG-10 acceptance wording with the repository: the plan and current matrices keep `linux/darwin/windows`, so correct the checked BUG-10 item in `.agents/to-do/BUGS.md` to remove the false "freebsd/amd64 added to the cross-build matrix" claim and state that `GOOS=freebsd GOARCH=amd64 CGO_ENABLED=0 go build ./...` was verified separately (or add `freebsd/amd64` consistently to `Makefile` `PLATFORMS` and CI/release matrices); re-run the FreeBSD build verification (FR-031, Constitution IV/VI).

## Phase 11: Convergence

**Purpose**: Close the remaining constitution, cross-platform, regression-test, and acceptance-ledger gaps found when re-auditing the implemented tree against `spec.md`, `plan.md`, `data-model.md`, `contracts/`, and `.agents/to-do/BUGS.md`.

- [x] T066 [CRITICAL] Replace the package-level mutable Windows seam variables in `internal/launcher/sysproc_windows.go` (`sendConsoleCtrl`, `runTaskkill`, `openProcessForGone`, `getExitCodeForGone`, `waitForExitSignal`, `readProcessExitTime`) with explicitly injected operations (for example a `windowsProcessOps` value passed to `killProcessTree`/`processGone` helpers, with production wrappers supplying the real syscall/exec implementations) and update `internal/launcher/sysproc_windows_test.go` to pass test operations instead of mutating globals; keep `GOOS=windows go build ./...`, Windows `go vet`, and Windows test compilation green per Constitution V, plan Constitution Check Gate 5, and `research.md` decision 17 (contradicts).
- [x] T067 [HIGH] Classify Windows lock errors in `internal/launcher/filelock_windows.go`: retry only on lock-contention errors (for example `ERROR_LOCK_VIOLATION`), and close the file and return an error wrapping `errFileLockUnavailable` naming `path` for any other `LockFileEx` failure so `PIDStore.Lock` and `update()` use the same degraded warning-and-proceed policy instead of polling forever; add a Windows-compilable seam test for the classification per FR-016, US3 AC4, SC-008, and T025 (partial).
- [x] T068 [HIGH] Add the missing SC-006/BUG-08 acceptance regression test proving that while one launch holds `<store>.launch.lock` during a long delay or attached command, `status` and `stop-all` from a second `PIDStore`/`Launcher` (or the CLI handlers) complete promptly within the 2 s target, signal/stop the recorded process, and update the store; use goroutine synchronization and cleanup so the test is deterministic and race-clean per SC-006, FR-014, US3 AC1, the BUG-08 acceptance checklist, and T022 (missing).
- [x] T069 [HIGH] Make Windows stop wait on whole-tree liveness rather than only the leader: `processGroupAlive` in `internal/launcher/sysproc_windows.go` currently returns `!processGone(leader)`, so a graceful leader exit while a descendant survives completes the stop as `StopResultStopped` without reaching grace escalation; track or query the process tree (for example with a Job Object or a toolhelp/snapshot descendant check) so wait and escalation continue until the whole tree is gone and success is reported only then, and add Windows tests plus README/.agents wording updates per FR-002, FR-008, US6 AC3, BUG-24, and T053 (partial).
- [x] T070 [MEDIUM] Make in-process launch-guard acquisition context-aware in `internal/launcher/launcher.go` (`LaunchAllWithOptions` blocks in `l.launchMu.Lock()` before checking `ctx`): replace the blocking mutex acquisition with a context-aware semaphore/channel wait that aborts promptly with the context error when canceled, still serializes one launch at a time and releases on every exit path; add a test where a concurrent `LaunchAll`/`Runner.Run` on the same instance with a canceled context aborts within <= 1 s without touching the store per FR-015, FR-017, and US3 AC2 (partial).
- [x] T071 [MEDIUM] Preserve env-expansion warnings for unrelated commands when `Config.RemoveCommand` refreshes warnings: `Load` appends `resolveEnvVars` warnings (missing variable / unsupported form) to `Warnings`, but `RemoveCommand` calls `validate()`, which clears `Warnings` and recomputes only validation warnings; retain or recompute the remaining commands' env warnings while dropping removed commands' warnings and keeping rollback-on-failure semantics; add a test with an env warning on an unrelated command plus a removed command warning per FR-029, US5 AC6, and SC-016 (partial).
- [x] T072 [MEDIUM] Close the Windows runtime acceptance gap and reconcile the acceptance ledger: add Windows-only runtime integration tests (not only seam stubs) that start a child process tree and verify `stop` gives a graceful window before forced tree termination and that a process exiting with code 259 is reported gone; run them in the FEA-01 Windows CI matrix when available, tick the two remaining unticked acceptance checkboxes in `.agents/to-do/BUGS.md` (BUG-24 child-tree stop, BUG-25 exit-259 liveness), and record the run evidence so SC-018 "no acceptance checkbox remains unticked" is met per SC-017, SC-018, FR-033, T050, and T056 (partial).
- [x] T073 [LOW] Remove the duplicate conditional store removal in the forced-escalation PID-reuse path: `forcedSignalFailure` in `internal/launcher/pidstore.go` calls `removeStoppedEntry` and returns `StopResultGone`, then `stopTrackedEntry` calls `removeStoppedEntry` again, producing a second store write and the misleading log "the tracked entry was replaced by another invocation, keeping the new entry"; let the stop path remove once (return a removed flag or move removal to the caller) and add a log-assertion test per FR-005, FR-024, and T060 (partial).

## Phase 12: Convergence

**Purpose**: Close the remaining cross-platform quality-gate gap found when re-auditing the implemented tree against `spec.md`, `plan.md` (Constitution Check Gate 5), and the constitution (Principles IV/VI).

- [x] T074 [MEDIUM] Eliminate the Windows `go vet` finding in `internal/config/shell_windows_test.go` (line 51: `possible misuse of unsafe.Pointer` from converting the `lazyProc.Call` result and `unsafe.Slice`/`unsafe.Add` pointer arithmetic back to `unsafe.Pointer`), for example by using the `golang.org/x/sys/windows` wrapper API for `CommandLineToArgvW`/`LocalFree` instead of raw `syscall.LazyProc.Call` plus unsafe pointer arithmetic, so that `GOOS=windows go vet ./...` is clean as required by T066 and plan Constitution Check Gate 5 while `make lint`, `make vet`, Windows test compilation, and the existing test behavior remain green (plan: Constitution Check Gate 5, Constitution IV/VI) (partial)
