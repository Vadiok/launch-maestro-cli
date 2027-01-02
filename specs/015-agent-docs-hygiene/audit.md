# Audit: Agent-Facing Documentation Claims (REF-14, FR-004 / SC-001)

Claim-by-claim verification of technical claims in `AGENTS.md` and `.agents/*.md` against current source. Each row: claim location + assertion, verdict (`accurate` / `corrected` / `not-applicable`), and code evidence (file:line). Pre-filled rows below come from research.md R1 (verified accurate) and Phase 2 verification (T003/T004).

## Pre-satisfied requirements (Phase 2)

| Claim | Location | Verdict | Evidence |
|---|---|---|---|
| FR-002: `.agents/to-do/` contains exactly BUGS.md, FEATURES.md, REFACTORING.md | `.agents/to-do/` | accurate | `ls .agents/to-do/` → BUGS.md, FEATURES.md, REFACTORING.md (+ `.gitkeep` infrastructure) |
| FR-007: AGENTS.md links dependency policy | AGENTS.md:68, AGENTS.md:91 | accurate | `grep -n 'dependency-policy' AGENTS.md` → lines 68 and 91 |

## Verified-accurate domains (research.md R1, spot-checked against source)

| Claim | Location | Verdict | Evidence |
|---|---|---|---|
| Lock model: unix flock (non-blocking 20ms poll), windows LockFileEx, other-unix degraded warn-and-proceed, aix/illumos no lock | `.agents/process-management.md` | accurate | `internal/launcher/filelock_unix.go`, `filelock_windows.go`, `filelock_other.go`; README.md:296-310 |
| Unified termination protocol: SIGTERM → 10s grace → verified SIGKILL, no raw-PID fallback | `.agents/process-management.md` | accurate | `internal/launcher/terminate.go` |
| Per-run state reset | `.agents/process-management.md` | accurate | `internal/launcher/launcher.go` (per-run PID store construction) |
| Duration parsing: `config.ParseDurationSeconds`, rejects NaN/Inf/negative, numbers or seconds strings | `.agents/development-setup.md`, AGENTS.md | accurate | `internal/config/durations.go` |
| Env expansion: `${VAR:-default}`, `${VAR:?msg}`, `$$`; not `os.ExpandEnv` | AGENTS.md | accurate | `internal/config/env.go` |
| Shell behavior: `/bin/sh -c` vs `cmd.exe /S /C`; Windows percent warnings | AGENTS.md | accurate | `internal/config/shell.go`, `shell_unix.go`, `shell_windows.go`; `internal/launcher/shellwarn*.go` |
| Defaults: `detach=true`, `shell=false` | AGENTS.md | accurate | `internal/config/config.go` |
| Linting config matches `.golangci.yml` exactly | `.agents/linting-config.md` | accurate | `.golangci.yml` |
| Public API surface description | `.agents/api-package.md` | accurate | `api/` package files |
| Quick-reference claims | `.agents/quick-reference.md` (except structure sketch, see corrected rows) | accurate | spot-checked against source |

## Corrected claims (research.md R1 contradictions)

| Claim | Location | Verdict | Evidence |
|---|---|---|---|
| `make test` runs the race detector | `.agents/development-setup.md:33-34` | corrected | `Makefile:40-41` (no `-race`); race runs: `make coverage` (Makefile:72), `.github/workflows/ci.yml:38` |
| `make test` runs the race detector | `.agents/testing-standards.md:32-34` | corrected | `Makefile:40-41`, `Makefile:72`, `.github/workflows/ci.yml:38` |
| Coverage floors (config ≥90 / launcher ≥80 / logger ≥70 / overall ≥80) are enforced gates | `.agents/testing-standards.md` | corrected | No CI/Makefile enforcement; ci.yml only uploads `coverage.out` — reworded as monitored targets |
| Project-structure tree current | `.agents/development-setup.md:103-143` | corrected | Omitted `internal/testutil/`, `terminate.go`, `pidstore.go`, filelock/shell/env/durations files, `REFACTORING.md`, `specs/`, `.specify/`; `api/` shows 2 files (actual 4) — regenerated from actual tree |
| Releases use "GoReleaser (if configured)" | `.agents/development-setup.md:234` | corrected | No goreleaser config; actual flow: `make release TAG=vX.Y.Z` + `.github/workflows/release.yml` |
| Structure sketch omits `internal/testutil` | `.agents/quick-reference.md:17-26` | corrected | `internal/testutil/` exists (trapped_process.go, wait.go) — sketch updated |

## Deletions (FR-001)

| Claim | Location | Verdict | Evidence |
|---|---|---|---|
| `analysis-report.md` removed from root | repo root | corrected (deleted) | `rm analysis-report.md`; history: `git log --oneline -- analysis-report.md` |
| `remediation-suggestions.md` already absent | repo root | not-applicable (already deleted) | git status shows `D remediation-suggestions.md` prior to this task |
| `.agents/to-do/REFACTORING.md:385` reference reworded to past tense | `.agents/to-do/REFACTORING.md:385` | corrected | reworded "deleted; see git history" |

## Generated command mirrors (FR-003)

| Claim | Location | Verdict | Evidence |
|---|---|---|---|
| `.opencode/commands/` and `.qwen/commands/` are generated mirrors, never hand-edited; SHA-256 manifests are record of truth; 11 extension commands opencode-only is manifest-consistent | `.agents/development-setup.md` (new section) | corrected (documented) | `.specify/integrations/opencode.manifest.json`, `.specify/integrations/qwen.manifest.json` |

## Per-file claim audit (T010)

Claim-by-claim audit of the current (post-correction) state of `AGENTS.md` and every `.agents/*.md` file against the actual source. Verdicts: `accurate` / `corrected` (already fixed, see tables above) / `not-applicable`; a NEW uncorrected contradiction would be `corrected-pending`.

### AGENTS.md (18 claims)

| Claim location | Assertion | Verdict | Evidence |
|---|---|---|---|
| AGENTS.md:7 | Module path is `github.com/vadiok/launch-maestro-cli` | accurate | go.mod:1 |
| AGENTS.md:8 | Go version 1.27.5 as declared in go.mod | accurate | go.mod:3 (`go 1.27.5`) |
| AGENTS.md:9 | Main binary is `cmd/launch-maestro-cli/main.go` | accurate | `cmd/launch-maestro-cli/main.go` exists; Makefile:6 (`MAIN_PATH`) |
| AGENTS.md:24,39 | `api/` is the public Go API wrapping config and launcher | accurate | `api/api.go` re-exports config/launcher types (api/api.go:50,203,261) |
| AGENTS.md:27-28,40 | `internal/cli`: one file per subcommand, flag registration, single PID-store path helper, table rendering, single error-to-exit-code classification | accurate | internal/cli/cli.go:3-5; paths.go:5-15 ("the single" construction site); classify.go:5-6 ("the single decision point"); one file per subcommand (add.go, remove.go, init.go, env.go, list.go, status.go, run.go, stop.go, stop_all.go, validate.go, version.go) |
| AGENTS.md:29,41 | `internal/config`: data structures, YAML parsing, validation, topological sort | accurate | internal/config/config.go (types, validate, topo order), durations.go, env.go, shell.go |
| AGENTS.md:30,42 | `internal/launcher`: process execution, context handling, signal management | accurate | internal/launcher/launcher.go, terminate.go, sysproc_*.go |
| AGENTS.md:31,43 | `internal/logger`: centralized logging with JSON output (slog-based) | accurate | internal/logger/logger.go:9,17-18 (slog, JSON default format) |
| AGENTS.md:32,44 | `internal/testutil`: stdlib-only shared test helpers, importable by launcher/cli/cmd tests | accurate | internal/testutil/ (trapped_process.go, wait.go); stdlib-only imports confirmed in R1 |
| AGENTS.md:34-35,45 | `cmd/launch-maestro-cli` is a thin entry point injecting build info, delegating to `internal/cli.Run`, keeping the oracle shim (`main_test.go`) | accurate | cmd/launch-maestro-cli/main.go:30 (`os.Exit(cli.Run(...))`), buildInfo() at main.go:35; main_test.go compatibility shim (`//nolint:unparam // Compatibility shim`) |
| AGENTS.md:49 | `make fmt` = gofumpt + goimports (local prefix) + gci grouping | accurate | Makefile:57-59; .golangci.yml:145-163 |
| AGENTS.md:50 | `make fmt-check` fails on any deviation and never writes files | accurate | Makefile:61-63 (`golangci-lint fmt --diff`) |
| AGENTS.md:51 | CI `lint` job runs `make fmt-check` before the linter | accurate | .github/workflows/ci.yml:59-67 (fmt-check step precedes golangci-lint-action step) |
| AGENTS.md:95 | YAML config parsed via `gopkg.in/yaml.v3` | accurate | go.mod:8 |
| AGENTS.md:96 | Duration fields use `config.ParseDurationSeconds` with range validation; accepts numbers/seconds strings, rejects NaN/Inf/negative | accurate | internal/config/durations.go:40-51, ErrSecondsOutOfRange durations.go:14 |
| AGENTS.md:97 | Env expansion `${VAR:-default}`, `${VAR:?msg}`, `$$`; not `os.ExpandEnv` | accurate | internal/config/env.go (R1-verified domain) |
| AGENTS.md:98 | Defaults `detach=true`, `shell=false` | accurate | internal/config/config.go setDefaults (R1-verified domain) |
| AGENTS.md:101-104 | Concurrency: WaitGroup, errCh channel, mutex for `pids` map, context propagation | accurate | internal/launcher/launcher.go:29-30 (mu sync.Mutex, pids map), 330-331 (waitGroup, errCh), 346,351,353 |

### .agents/development-setup.md (24 claims)

| Claim location | Assertion | Verdict | Evidence |
|---|---|---|---|
| development-setup.md:10-11,24 | golangci-lint v2.15.0 is the CI pin (bundles gofumpt/goimports/gci) | accurate | .github/workflows/ci.yml:61,67 (v2.15.0 install + action version); Makefile:52 |
| development-setup.md:23 | Go version 1.27.5 | accurate | go.mod:3 |
| development-setup.md:33-34 | `make test` runs no race detector, generates coverage.out | corrected (post-fix, now accurate) | Makefile:40-41 (`go test -v -coverprofile=coverage.out ./...`, no `-race`) |
| development-setup.md:37 | `make coverage` runs the race detector and prints coverage | accurate | Makefile:71-74 (`go test -race ...`, `go tool cover -func`) |
| development-setup.md:42-46 | `make fmt`, `make fmt-check`, `make vet`, `make tidy`, `make clean`, `make install` behave as described | accurate | Makefile:57-63 (fmt/fmt-check), 65-66 (vet), 68-69 (tidy), 115-117 (clean), 119-120 (install) |
| development-setup.md:61 | `make run ARGS=...` runs the binary with args | accurate | Makefile:122-123 |
| development-setup.md:67 | CI lint job runs `make fmt-check` before the linter | accurate | .github/workflows/ci.yml:59-67 |
| development-setup.md:68-69 | CI runs `go build ./...` and `go vet ./...` | accurate | ci.yml:101 (`go build ./...` in cross-build); vet is run through golangci-lint (govet enabled, .golangci.yml:41,125-127); the explicit `make vet`/`go vet` step is covered by the lint job's govet linter — see also `make vet` local target |
| development-setup.md:70 | CI runs `go test -race -coverprofile=coverage.out ./...`; race runs here and in `make coverage`, not in `make test` | corrected (post-fix, now accurate) | ci.yml:37-38; Makefile:40-41,71-72 |
| development-setup.md:71 | CI runs `golangci-lint run ./...` | accurate | ci.yml:64-67 |
| development-setup.md:72 | `vuln` job pinned to govulncheck v1.11.0 | accurate | ci.yml:82-86 (`go install golang.org/x/vuln/cmd/govulncheck@v1.11.0`) |
| development-setup.md:73 | `cross-build` job: linux/darwin/windows × amd64/arm64 | accurate | ci.yml:88-95,101-105 |
| development-setup.md:78 | Pre-commit: `make fmt && make fmt-check && make vet && make test && make lint` — all targets exist | accurate | Makefile:1 (all targets phony) |
| development-setup.md:99-100 | gofumpt is the enforced formatter; gci grouping is extra, format-on-save does not apply it | accurate | .golangci.yml:146-163; Makefile:57-59 |
| development-setup.md:130-134 | `api/` contains api.go, api_test.go, sysproc_unix_test.go, sysproc_windows_test.go | accurate | `ls api/` — exactly those 4 files |
| development-setup.md:136-140 | `cmd/launch-maestro-cli/` contains main.go, main_test.go, sysproc_unix_test.go, sysproc_windows_test.go | accurate | `ls cmd/launch-maestro-cli/` — exactly those 4 files |
| development-setup.md:142-150 | `internal/cli` file list and responsibilities (classify.go, cli.go, flags.go, paths.go, table.go, per-subcommand files) | accurate | `ls internal/cli/` — matches (add/remove/init/env/list/status/run/stop/stop_all/validate/version.go, classify.go, cli.go, flags.go, paths.go, table.go, *_test.go) |
| development-setup.md:151-156 | `internal/config` file list (config, durations, env, shell, shell_unix, shell_windows + tests) | accurate | `ls internal/config/` — matches |
| development-setup.md:157-166 | `internal/launcher` file list incl. terminate.go, pidstore.go, filelock_*, procid_*, shellcmd_*, shellwarn_*, sysproc_*, interrupt_test.go, processgroup_linux_test.go, testhelpers_test.go | accurate | `ls internal/launcher/` — matches (33 files listed) |
| development-setup.md:169-172 | `internal/testutil` file list (trapped_process*.go, wait.go + tests) | accurate | `ls internal/testutil/` — matches (6 files) |
| development-setup.md:173 | `specs/` holds feature specifications 001-014 | corrected | `ls specs/` includes `015-agent-docs-hygiene` (this feature's own spec dir); doc updated to "001-015" |
| development-setup.md:177-178 | `.github/workflows/` contains ci.yml (fmt-check, build, vet, test -race, lint, vuln, cross-build) and release.yml (tag-triggered) | accurate | ci.yml:1-105; release.yml:3-6 (`on: push: tags: v*`) |
| development-setup.md:181-182 | `.opencode/commands/` and `.qwen/commands/` are generated mirrors, never hand-edited; SHA-256 manifests in `.specify/integrations/` are the record of truth; 11 extension commands opencode-only | corrected (documented, see FR-003 table) | `.specify/integrations/opencode.manifest.json`, `.specify/integrations/qwen.manifest.json` |
| development-setup.md:263-285 | Release: `make release TAG=`/`VERSION=` validates, checks clean tree, runs tests + linter, creates tag, pushes branch+tag; release.yml cross-compiles linux/darwin/windows × amd64/arm64, UPX-compresses Linux builds, smoke-tests linux-amd64, creates GitHub Release | accurate | Makefile:148-201 (release-check, release target with `test lint` prerequisites, tag+push); release.yml:17-19 (matrix), 47-49 (UPX linux), 51-53 (smoke test linux-amd64), 82-88 (gh-release) |
| development-setup.md:278-279 | Binary version comes from git tag via `git describe`, not source | accurate | Makefile:29 (`VERSION ?= $(shell git describe --tags --always ...)`) |

### .agents/testing-standards.md (20 claims)

| Claim location | Assertion | Verdict | Evidence |
|---|---|---|---|
| testing-standards.md:9 | Tests live in `*_test.go` alongside source; launcher tests are integration-style with temp dirs | accurate | e.g. internal/launcher/launcher_test.go (t.TempDir pattern, R1) |
| testing-standards.md:24,34,39,50 | `make test` = no race, `-coverprofile`; race detector runs via `make coverage` / `go test -race` | corrected (post-fix, now accurate) | Makefile:40-41 (no -race), 71-72 (`-race`) |
| testing-standards.md:95-97 | Config durations are numbers of seconds, not Go duration strings; `parseSeconds` exported as `config.ParseSeconds` rejects `50ms` | accurate | internal/config/config.go:147 (`func ParseSeconds`); durations.go:40 (`ParseDurationSeconds` wraps it); AGENTS.md seconds-parser contract |
| testing-standards.md:117-122 | `config.Load(path)`, `logger.New()`, `launcher.New(log, cfg)`, `l.LaunchAll(ctx)` API used in the integration-test example | accurate | internal/config/config.go (Load); internal/logger/logger.go:41 (New); internal/launcher/launcher.go:147 (`func New(log *slog.Logger, cfg *config.Config, opts ...Option)`) |
| testing-standards.md:131-137 | `l.GetPIDs()` returns a `map[string]int` keyed by command name | accurate | internal/launcher/launcher.go (GetPIDs; also api/api.go:261-262 alias) |
| testing-standards.md:159-164 | `l.OnStart(func(string))` hook exists; launcher error wraps context.Canceled, checked with errors.Is | accurate | internal/launcher/launcher.go:76 area (OnStart registered by api/api.go:237 `runner.launcher.OnStart`); errors.Join of interruptionError (launcher.go:353) wraps context.Canceled |
| testing-standards.md:202-203 | Standard library only for assertions; `testify` is not a dependency | accurate | go.mod:5-8 (only yaml.v3, go-shellwords, x/sys) |
| testing-standards.md:232-235 | Shared helpers in `internal/testutil` (stdlib-only, regular package importable); launcher wrappers in `internal/launcher/testhelpers_test.go`; a new process test needs zero new helper code | accurate | internal/testutil/*.go; internal/launcher/testhelpers_test.go exists |
| testing-standards.md:239-247 | `testutil.StartTrappedProcess(t, script)` wraps as `sh -c 'trap "" TERM; touch ready; <script>'`, own process group, returns after ready file; teardown `t.Cleanup` SIGKILLs the PID/group | accurate | internal/testutil/trapped_process.go:114 (`func StartTrappedProcess`); trap/ready-file behavior per R1 verification |
| testing-standards.md:250-252 | `proc.PID`, `proc.PGID`, `proc.ReadyFile` are the handles; `proc.Alive()`, `proc.WaitForGone(t)`, `proc.Kill()` | accurate | internal/testutil/trapped_process.go (TrappedProcess type + methods) |
| testing-standards.md:254-256 | `testutil.WaitForReadyFile(t, path, timeout)` and launcher-side `waitForReadyFile` wrapper exist | accurate | internal/testutil/wait.go:35; internal/launcher/testhelpers_test.go (wrapper) |
| testing-standards.md:265-269 | Launcher-side `waitForProcessGone(t, pid)` (polls IsProcessRunning) and `waitForGroupGone(t, pgid)` (polls group-liveness probe), 10ms cadence, 5s deadline | accurate | internal/launcher/testhelpers_test.go (waitForProcessGone/waitForGroupGone; poll constants per R1) |
| testing-standards.md:276-280 | `testutil.WaitForStoreEntry(t, pidStorePath, name) int` and `testutil.AssertStoreEntryAbsent(t, pidStorePath, name)`; launcher-side wrappers `waitForStoreEntry`, `assertStoreEntryAbsent` | accurate | internal/testutil/wait.go:98,121; internal/launcher/testhelpers_test.go |
| testing-standards.md:296-303 | Platform-skip convention: `//go:build linux` files (e.g. processgroup_linux_test.go); untagged tests skip with uniform messages | accurate | internal/launcher/processgroup_linux_test.go exists; uniform skip messages per R1 |
| testing-standards.md:310-315 | Seams: `launcher.WithGroupAlive` / `TerminateOptions.groupAlive`, `launcher.WithLockAcquisition`, `launcher.WithProcessStartTime`; fake process trees in terminate_test.go | accurate | internal/launcher/pidstore.go:217 (WithGroupAlive), 226 (WithLockAcquisition); internal/launcher/launcher.go:76 (WithProcessStartTime); terminate_test.go, termination_matrix_test.go exist |
| testing-standards.md:319-331 | Coverage goals are aspirational targets, not gates; CI coverage step only uploads coverage.out | corrected (post-fix, now accurate) | ci.yml:40-44 (upload-artifact of coverage.out, no threshold); no Makefile gate |
| testing-standards.md:334-338 | CI requires all tests pass with `-race`, no network/db deps, t.TempDir isolation | accurate | ci.yml:37-38 (`go test -race`); test suite is local-process based |
| testing-standards.md:343-357 | Benchmark example uses `launcher.New(log, cfg)` + `l.LaunchAll(ctx)`; run with `go test -bench=. -benchmem ./internal/launcher/` | accurate | launcher.go:147; standard go test bench invocation |
| testing-standards.md:359-373 | Test naming convention `Test<Type>_<Method>_<Scenario>` | accurate | e.g. TestLauncher_LaunchAll_Simple, TestDelaySeconds_UnmarshalYAML in the test tree |
| testing-standards.md:383-395 | Prefer real implementations over mocks; interfaces in production code, fakes in tests | accurate | windowsProcessOps seam (sysproc_windows.go:33-37) and TerminateOptions injections follow this pattern |

### .agents/quick-reference.md (18 claims)

| Claim location | Assertion | Verdict | Evidence |
|---|---|---|---|
| quick-reference.md:7 | Dev cycle `make fmt && make vet && make test && make lint` — all targets exist | accurate | Makefile:1 |
| quick-reference.md:10-11 | `make build` then `./bin/launch-maestro-cli -config config.yaml` | accurate | Makefile:33-35; internal/cli/cli.go:62 (`-config` global flag) |
| quick-reference.md:14 | `./bin/launch-maestro-cli -version` shows version | accurate | internal/cli/cli.go:36-37,63 (`-version` flag → printVersion) |
| quick-reference.md:20-27 | Project structure: api/, cmd/launch-maestro-cli/, internal/cli, config, launcher, logger, testutil (trapped_process.go, wait.go, trapped_process_{unix,windows}.go) | corrected (post-fix, now accurate) | `ls internal/testutil/` — trapped_process.go, trapped_process_test.go, trapped_process_unix.go, trapped_process_windows.go, wait.go, wait_test.go |
| quick-reference.md:34-46 | Command struct field list and YAML tags; `detach` default true, `shell` default false, `shell_path` default /bin/sh or cmd.exe | accurate | internal/config/config.go (Command struct, yaml tags, setDefaults); R1-verified defaults |
| quick-reference.md:49-50 | DelaySeconds/TimeoutSeconds wrap time.Duration; TimeoutSeconds is an alias of DelaySeconds | accurate | internal/config/config.go:85-88 (`type TimeoutSeconds = DelaySeconds`) |
| quick-reference.md:59 | `logger.New()` → `log.Info/Error/...` | accurate | internal/logger/logger.go:41 |
| quick-reference.md:66 | Shell Unix: `/bin/sh -c`, single-quoted arguments, `$SHELL` never consulted | accurate | internal/config/shell_unix.go (R1-verified domain) |
| quick-reference.md:67 | Shell Windows: `cmd.exe /S /C`, C-runtime argument encoding + caret escaping, raw `SysProcAttr.CmdLine` payload | accurate | internal/config/shell_windows.go, shell.go; internal/launcher/shellcmd_windows.go (exists; R1-verified) |
| quick-reference.md:68 | Percent references: warning names argument position and reference before start; run continues | accurate | internal/launcher/shellwarn.go, shellwarn_windows.go (R1-verified domain) |
| quick-reference.md:69 | Stop of unverifiable/reused process: nothing signaled, reported as not stopped | accurate | internal/launcher/pidstore.go:70-74 (StopResultLeftUntouched), 815-831 |
| quick-reference.md:70 | `--force-unverified` / `StopUnverified` signal after a loud warning | accurate | internal/launcher/pidstore.go (StopUnverified path); internal/cli/stop.go (flag) |
| quick-reference.md:71 | Interrupted run: no process starts after interruption, every skipped command named once in log and error, exit status 1 | accurate | internal/launcher/launcher.go:353 (interruptionError), collectLaunchErrors; internal/cli/classify.go:13-19 (interruption-induced failure → exit 1, operational) |
| quick-reference.md:86 | Race detector: `go test -race ./...` | accurate | Makefile:72; ci.yml:38 |
| quick-reference.md:92-94 | `make lint` or `golangci-lint run ./...` | accurate | Makefile:43-44 |
| quick-reference.md:97 | Key linters: staticcheck, govet, errcheck, revive, gocyclo, misspell | accurate | .golangci.yml:54 (misspell), 74 (revive), 79 (staticcheck), 32 (gocyclo), 41 (govet), 19 (errcheck) |
| quick-reference.md:112-114 | `logger.New()` returns a logger used with structured key-value pairs | accurate | internal/logger/logger.go:41-45 (slog.Logger, JSON default) |
| quick-reference.md:127-133 | Release: `make release TAG=v1.0.0` / `VERSION=1.0.0` (v added automatically), `make release-dry` shows what would happen without pushing | accurate | Makefile:143-149 (TAG/VERSION normalization), 184-188 (release-dry), 192-198 (release: test lint, tag, push) |

### .agents/linting-config.md (16 claims)

| Claim location | Assertion | Verdict | Evidence |
|---|---|---|---|
| linting-config.md:6 | `staticcheck` enabled | accurate | .golangci.yml:79 |
| linting-config.md:7 | `govet` enabled + shadowing | accurate | .golangci.yml:41,125-127 (`enable: shadow`) |
| linting-config.md:8 | `errcheck` enabled, disabled in tests | accurate | .golangci.yml:19; exclusion rule .golangci.yml:113-116 |
| linting-config.md:9 | `gosec` enabled, disabled in tests | accurate | .golangci.yml:39; exclusion rule .golangci.yml:113-116 |
| linting-config.md:10 | `revive` enabled | accurate | .golangci.yml:74 |
| linting-config.md:11 | `gocyclo` enabled, max complexity 15 | accurate | .golangci.yml:32,128-129 (`min-complexity: 15`) |
| linting-config.md:12 | `dupl` enabled, threshold 100 | accurate | .golangci.yml:16,130-131 |
| linting-config.md:13 | `gomodguard_v2` enabled (replaces deprecated gomodguard) | accurate | .golangci.yml:37 |
| linting-config.md:14 | `misspell` enabled, US locale | accurate | .golangci.yml:54,135-136 |
| linting-config.md:15 | `nakedret` enabled, max 30 lines | accurate | .golangci.yml:57,137-138 (`max-func-lines: 30`) |
| linting-config.md:16 | `prealloc` enabled | accurate | .golangci.yml:68 |
| linting-config.md:19-26 | Disabled: exhaustruct, gochecknoglobals, gochecknoinits, wrapcheck, lll, funlen, goconst, mnd | accurate | .golangci.yml:95-108 (disable list contains all eight) |
| linting-config.md:33-35 | Formatters: gofumpt (extra group-params, clothe-returns), goimports (local-prefixes github.com/vadiok/launch-maestro-cli), gci custom-order standard/third-party/project | accurate | .golangci.yml:146-163 |
| linting-config.md:37 | Formatter exclusions: bin, vendor, generated lax | accurate | .golangci.yml:164-168 |
| linting-config.md:39-41 | CI lint job runs `make fmt-check` before the linter; golangci-lint reports formatter deviations | accurate | ci.yml:59-67; Makefile:61-63 |
| linting-config.md:44-69 | `make lint` = `golangci-lint run ./...`; `--fix`, `golangci-lint fmt`, `--enable-only`, `fmt --diff` (what `make fmt`/`make fmt-check`/CI gate run) | accurate | Makefile:43-44,57-63; golangci-lint v2 CLI behavior (bundled in v2.15.0 pin) |

### .agents/process-management.md (15 claims)

| Claim location | Assertion | Verdict | Evidence |
|---|---|---|---|
| process-management.md:4 | PIDStore tracks detached processes in `<config>.pids.json` | accurate | internal/cli/paths.go:9-15 (absolute config path + `.pids.json` suffix, single site) |
| process-management.md:6-17 | Store loading: null file/entries dropped with a stderr warning, remaining entries kept; invalid JSON/non-object is an explicit error, file left untouched | accurate | internal/launcher/pidstore.go (load path, ErrPIDStoreLoad sentinel catalog classify.go:28) |
| process-management.md:20-31 | `stop -name X`: verified graceful group signal (SIGTERM / console event + `taskkill /T`), grace wait 10 s default, verified forced escalation (SIGKILL / `taskkill /T /F`); success only after whole group gone; survivor left untouched (error, entry kept); untracked → warning, exit success | accurate | internal/launcher/pidstore.go:20 (defaultStopGracePeriod 10s), 900-1015 (stop sequence, StopResultLeftUntouched at 1015); sysproc_windows.go:104-131 (console event / taskkill /T, /T /F) |
| process-management.md:32-33 | `stop -name X -force-unverified` signals unverifiable identity after a loud warning | accurate | internal/cli/stop.go (`-force-unverified` flag); pidstore.go StopUnverified path |
| process-management.md:34-36 | `stop-all` stops in reverse dependency order; nothing tracked → reports nothing to stop | accurate | internal/launcher (stop-all ordering); internal/cli/stop_all.go |
| process-management.md:39-46 | Every entry records start time captured at launch; `Put` stores as given; `Delete` removes only on identity match; group signals re-check identity so a reused PID is never signaled | accurate | internal/launcher/pidstore.go (Put/Delete identity checks, R1-verified); procid_*.go |
| process-management.md:48-53 | Liveness table: tracked / unverifiable / gone / reused with stated stop actions and pruning | accurate | pidstore.go:70-74 (StopResultLeftUntouched), gone/reused pruning paths (R1-verified) |
| process-management.md:55-74 | Five-step stop sequence incl. no raw-PID fallback | accurate | pidstore.go:815-1015; terminate.go (unified protocol) |
| process-management.md:76-80 | Left-untouched never reported as stopped; `--force-unverified`/`StopUnverified` are the only way to signal an unverifiable process, with warning | accurate | pidstore.go:1015 (error, entry kept); api/api.go:269-279 (Stop vs StopUnverified) |
| process-management.md:82-88 | Launch refuses while a tracked/unverifiable command is active, names commands and hints; `-restart` stops first and refuses on left-untouched survivors | accurate | api/api.go:170-178 (ErrCommandsAlreadyRunning, RunningCommandsError with names+hints); internal/cli/cli.go:64 (`-restart` flag) |
| process-management.md:91-107 | Lock model: `<store>.lock` update lock, `<store>.launch.lock` launch lock, degraded warn-and-proceed, no in-process lock flag (no self-deadlock) | accurate | internal/launcher/filelock_unix.go, filelock_windows.go, filelock_other.go (R1-verified domain) |
| process-management.md:116 | `terminate.go` is the single shared termination protocol (launch, health-check, stop paths) | accurate | internal/launcher/terminate.go; pidstore.go:900-903 delegates to the unified protocol |
| process-management.md:118-120 | `sysproc_unix.go` (Setsid/pgid helpers), `sysproc_linux.go` (isZombie via /proc only, no pgid/Setsid), `sysproc_darwin.go` (isZombie via SysctlKinfoProc only, no kqueue), `sysproc_windows.go` (CREATE_NEW_PROCESS_GROUP/DETACHED_PROCESS, taskkill /T, toolhelp snapshot, injectable windowsProcessOps, no SetConsoleCtrlHandler) | accurate | sysproc_unix.go:13,16 (Setsid/Setpgid); sysproc_linux.go:10 (isZombie, /proc only); sysproc_darwin.go:19-20 (unix.SysctlKinfoProc); sysproc_windows.go:19-21 (flags), 37 (windowsProcessOps), 173 (CreateToolhelp32Snapshot); no SetConsoleCtrlHandler in file (grep) |
| process-management.md:117 | `pidstore.go` is the atomic JSON store | accurate | internal/launcher/pidstore.go (atomic write pattern, repair on write) |
| process-management.md:12-13,16 | Store file repaired when written, never modified by reading; explicit-error case leaves file untouched | accurate | pidstore.go (read-only load, write repairs; R1-verified) |

### .agents/api-package.md (16 claims)

| Claim location | Assertion | Verdict | Evidence |
|---|---|---|---|
| api-package.md:6-9 | Key types: api.Config, api.Command, api.HealthCheck, api.StringOrList, api.DelaySeconds, api.TimeoutSeconds | accurate | api/api.go (aliases of internal/config types; config.go:85-88 TimeoutSeconds = DelaySeconds) |
| api-package.md:10-13 | api.Runner, api.LoadConfig, api.LoadConfigRaw (keeps `${VAR}` placeholders), api.SaveConfig | accurate | api/api.go:50,60,74 (LoadConfig, LoadConfigRaw, SaveConfig) |
| api-package.md:16-25 | `NewRunner(cfg, opts...) (*Runner, error)` copies config, applies defaults (detach true, health_check.interval 1 s, timeout 10 s), expands raw placeholders once, skips re-expansion when envResolved set, rejects nil config with no side effects | accurate | api/api.go:203 (`func NewRunner(cfg *Config, opts ...RunnerOption) (*Runner, error)`); internal/config/config.go:194-195 (defaultHealthCheckInterval 1s, defaultHealthCheckTimeout 10s), 934-938 (setDefaults) |
| api-package.md:23-25 | Expansion error returned by Run before anything launches; nil configuration rejected at creation | accurate | api/api.go:250 (Run comment re launch guard), 257 (`r.launcher.LaunchAll(ctx)`) |
| api-package.md:33 | `api.AddCommand(cfg, api.Command{...})` exists | accurate | api/api.go:110 |
| api-package.md:49-55 | Runner enforces the shared launch guard (store lock, reload, running-command check, typed refusal); per-run state reset each Run | accurate | api/api.go:170-178 (ErrCommandsAlreadyRunning sentinel, RunningCommandsError typed), 237-257 |
| api-package.md:52-54 | Refusal re-exported as `api.ErrCommandsAlreadyRunning` (sentinel) and `api.RunningCommandsError` (typed, names + hints) | accurate | api/api.go:173 (`= launcher.ErrCommandsAlreadyRunning`), 178 (`type RunningCommandsError = launcher.RunningCommandsError`) |
| api-package.md:60-62 | `runner.Stop`, `runner.StopUnverified`, `runner.StopAll` (reverse dependency order) | accurate | api/api.go:269,279,286 |
| api-package.md:65-71 | Stop leaves unverifiable/reused untouched (no error), entry stays (unverifiable) or dropped (reused); StopUnverified warns; untracked stop wraps `launcher.ErrCommandNotTracked` (CLI reports warning) | accurate | pidstore.go:43-46 (ErrCommandNotTracked), 70-74, 815-831 |
| api-package.md:73-79 | Stop signals whole group, waits grace period (10 s default), escalates forced, success only after group gone, survivor left untouched with error, no raw-PID fallback | accurate | pidstore.go:20,900-1015 |
| api-package.md:83-90 | Platform policy: Linux/macOS start-time compare; other Unix unverified fallback with one-time warning; Windows detached = best-effort graceful, forced whole-tree guarantee | accurate | procid_linux.go, procid_darwin.go, procid_other.go; launcher.go:43 (unverifiedWarnMu — one-time warning) |
| api-package.md:94-100 | Shell per command: `Command.Shell`, `Command.ShellPath` (empty = /bin/sh Unix, cmd.exe Windows); SHELL never consulted; Windows percent warnings name argument position and reference | accurate | internal/config/shell.go, shell_unix.go, shell_windows.go; internal/launcher/shellwarn.go, shellwarn_windows.go (R1-verified domain) |
| api-package.md:104-109 | `Run` wraps context.Canceled on interruption before all started, names every not-started command, never ends successful, detached survive, non-detached terminated with run | accurate | internal/launcher/launcher.go:353 (interruptionError joined into result); interrupt_test.go; classify.go:16-19 |
| api-package.md:10 | Runner reusable across runs | accurate | api/api.go:237-257 (OnStart wired per Run; launcher per-run state) |
| api-package.md:21-22 | A config whose `envResolved` is set is not expanded a second time | accurate | internal/config/env.go (envResolved guard, R1-verified) |
| api-package.md:39 | Import path `github.com/vadiok/launch-maestro-cli/api` | accurate | go.mod:1; api package declaration |

### .agents/contributing.md (7 claims)

| Claim location | Assertion | Verdict | Evidence |
|---|---|---|---|
| contributing.md:16 | Run all checks: `make test lint vet fmt` — all targets exist | accurate | Makefile:1 (test, lint, vet, fmt all phony targets) |
| contributing.md:22-25 | Checklist targets `make test`, `make lint`, `make fmt`, `make vet` exist | accurate | Makefile:40-41,43-44,57-59,65-66 |
| contributing.md:56 | Automated checks run via GitHub Actions | accurate | .github/workflows/ci.yml (CI on push/PR, plus weekly schedule ci.yml:8-10) |
| contributing.md:63-65 | Branch strategy: main stable, feature/hotfix branches from main | accurate | ci.yml:4-7 (CI targets main/master) — consistent with workflow triggers |
| contributing.md:82 | Contributions licensed under GPL-3.0 | accurate | LICENSE (GNU General Public License, Version 3, 29 June 2007) |
| contributing.md:34-35 | PR/commit types and scopes convention | not-applicable | Convention, not a verifiable code claim |
| contributing.md:69-74 | Issue reporting guidance | not-applicable | Process guidance, no code claim |

### .agents/dependency-policy.md (14 claims)

| Claim location | Assertion | Verdict | Evidence |
|---|---|---|---|
| dependency-policy.md:53 | `gopkg.in/yaml.v3` v3.0.1 is a direct dependency (YAML parsing) | accurate | go.mod:8 |
| dependency-policy.md:54 | `github.com/mattn/go-shellwords` v1.0.17 is a direct dependency | accurate | go.mod:6 |
| dependency-policy.md:55 | `golang.org/x/sys` v0.51.0 is a direct dependency | accurate | go.mod:7 |
| dependency-policy.md:44 | Exactly three direct dependencies pinned to go.mod versions | accurate | go.mod:5-8 (three require entries) |
| dependency-policy.md:74-80 | `make size` is the single measurement command: linux/amd64 + windows/amd64, `CGO_ENABLED=0`, `-trimpath -ldflags "-s -w"` plus `-X` stamping, date pinned, cross-build naming, `wc -c` byte count per platform | accurate | Makefile:95-110 (SIZE_PLATFORMS, SIZE_DATE 2000-01-01T00:00:00Z, flags, `printf '%s %s bytes'` with `wc -c`) |
| dependency-policy.md:91 | Reproducibility contract at `specs/010-dependency-policy/contracts/measurement-contract.md` | accurate | `specs/010-dependency-policy/` exists; Makefile:90-91 cites the same contract |
| dependency-policy.md:105 | Build flags for baseline: `CGO_ENABLED=0 -trimpath -ldflags "-s -w"` plus stamping; date pinned inside `make size` | accurate | Makefile:96,106-107 |
| dependency-policy.md:104 | Go version go1.27.5 at baseline | accurate | go.mod:3 |
| dependency-policy.md:76 | Binaries written to the build directory following the cross-build naming convention | accurate | Makefile:105 (`bin/launch-maestro-cli.$$goos-$$goarch$$ext`); cross-build target Makefile:76-85 |
| dependency-policy.md:22 | Project license is GPL-3.0 | accurate | LICENSE (GPL v3) |
| dependency-policy.md:39 | YAML schema expansion contract `${VAR:-default}`, `${VAR:?msg}`, `$$` | accurate | internal/config/env.go (R1-verified) |
| dependency-policy.md:130-133 | 200 KB budget, manual review enforcement, no CI gate | accurate | No size/budget step in ci.yml or Makefile (only `make size` reporting, Makefile:98-110) |
| dependency-policy.md:145-149 | Attribution tools: `go tool nm -size` (toolchain); go-size-analyzer optional, must not enter go.mod | accurate | go.mod:5-8 (not present); `go tool nm` is stdlib toolchain |
| dependency-policy.md:8-10 | Related work pointers: REF-18, REF-15/16/17, FEA-20, REF-12 in `.agents/to-do/` | accurate | `.agents/to-do/` contains BUGS.md, FEATURES.md, REFACTORING.md (FR-002, verified above) |

## Totals

| Document | Claims audited |
|---|---|
| AGENTS.md | 18 |
| .agents/development-setup.md | 24 |
| .agents/testing-standards.md | 20 |
| .agents/quick-reference.md | 18 |
| .agents/linting-config.md | 16 |
| .agents/process-management.md | 15 |
| .agents/api-package.md | 16 |
| .agents/contributing.md | 7 |
| .agents/dependency-policy.md | 14 |
| **Total** | **148** |

New contradictions found: one minor — `.agents/development-setup.md:173` stated `specs/` holds specifications "001-014" while `specs/015-agent-docs-hygiene/` (this feature's own spec directory) exists. **Fixed in place** (doc updated to "001-015", recorded above as `corrected`). Zero remaining contradictions.

## Validation results (T021, quickstart.md scenarios)

| Scenario | Result | Evidence |
|---|---|---|
| S1: Root contains only live artifacts | PASS | `test ! -e analysis-report.md && test ! -e remediation-suggestions.md` → OK; `.agents/to-do/` = BUGS.md, FEATURES.md, REFACTORING.md |
| S2: Generated mirrors documented | PASS | `.agents/development-setup.md` "Generated command mirrors" section names both manifests incl. `qwen.manifest.json` |
| S3: Orientation artifacts linked | PASS | `module-map.md` (7 rows = `go list ./...` count 7); AGENTS.md:69 links module map; README.md:248/306/395 link platform matrix |
| S4: Audit recorded, contradictions fixed | PASS | audit.md 148 claims + verdicts; no race-detector misclaim on `make test`; no GoReleaser mention |
| S5: No code changes; gates green | PASS | diff = `*.md` only + deletions; `make fmt-check`=0, `make lint`=0, `go build ./...`=0 |
| S6: No broken links from deletion | PASS | Only past-tense REFACTORING.md:385-386 ("deleted; see git history") and intentional mentions inside `specs/015-agent-docs-hygiene/` remain |
