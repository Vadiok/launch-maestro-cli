# Implementation Plan: Unify Process-Tree Termination (REF-01)

**Branch**: `011-unify-termination` | **Date**: 2027-01-01 | **Spec**: [spec.md](./spec.md)

## Summary

Replace the two divergent process-tree termination implementations — the
launch-path trio (`terminateProcessGroup` / `waitForRemainingGroup` /
`escalateProcessGroup` in `launcher.go`) and the PID-store stop pair
(`terminateTracked` / `waitForStop` in `pidstore.go`) — with a single shared
component in `internal/launcher/terminate.go`. Platform files
(`sysproc_*.go`, `procid_*.go`) are narrowed to four policy-free primitives
(signal group, force-kill group, group alive, process gone); all grace
timing, escalation and identity re-verification policy moves into the
platform-independent layer, documented in one doc comment. The change is
behavior-preserving: all BUG-01…BUG-05 / BUG-24 regression tests and the
termination matrix must pass unchanged.

## Technical Context

**Language/Version**: Go 1.27.5 (as declared in `go.mod`)

**Primary Dependencies**: `gopkg.in/yaml.v3`, `github.com/mattn/go-shellwords`,
`golang.org/x/sys` (the only three approved runtime modules; no new ones needed)

**Storage**: PID store JSON file (atomic write, `0600`); unchanged by this feature

**Testing**: standard library `testing` only, colocated `*_test.go`,
table-driven, `go test -race ./...`; no testify/gomock

**Target Platform**: Linux, macOS, Windows (amd64/arm64 cross-builds,
`CGO_ENABLED=0`); protocol tests run on Unix, Windows validated via
cross-compilation until FEA-01

**Project Type**: Go CLI tool with a small public `api/` package

**Performance Goals**: N/A (behavior-preserving refactor); existing timing
guarantees (grace windows, 2 s teardown wait, 10 ms group-liveness polling,
100 ms stop-phase polling) must remain identical

**Constraints**: behavior-preserving (exit codes, messages, residual-window
table unchanged); no new dependencies; no deprecated wrappers; single
documentation site for the protocol

**Scale/Scope**: ~5 files touched in `internal/launcher` plus call sites in
`launcher.go`, `pidstore.go` and tests; no changes outside the launcher package
except possibly README clarification

## Constitution Check

*GATE: Must pass before Phase 0 research. Re-check after Phase 1 design.*

| Principle | Status | Notes |
|---|---|---|
| I. Modular Architecture | PASS | New `terminate.go` lives in `internal/launcher`; pidstore calls the launcher-level component through exported API (same package, so no cross-package reach) |
| II. English-Only Artifacts | PASS | All new comments/messages in English |
| III. Test-First Development & Coverage | PASS | No behavior change → existing tests are the spec; new component keeps launcher ≥80% coverage; race-clean |
| IV. Automated Quality Gates | PASS | `make fmt && make vet && make test && make lint` gate; gofumpt/goimports; no lint set changes |
| V. Dependency Injection & Explicit State | PASS | Component takes explicit deps (identity recheck, liveness probe, signal fns) — already the `WithGroupAlive`/`WithStartTimeRecheck` pattern; no globals added |
| VI. Cross-Platform Portability | PASS | Policy confined to build-tag-free `terminate.go`; platform files keep build tags; cross-builds must compile |
| VII. Structured Observability | PASS | Logging via `*slog.Logger` attributes (`name`, `pid`, `error`); no fmt.Println; no `env` values logged |
| VIII. Public API Stability & SemVer | PASS | `api/` surface unchanged (behavior-preserving); internal signatures may change per spec assumptions |

**Verdict**: PASS — no violations, no Complexity Tracking entries needed.

## Project Structure

### Documentation (this feature)

```text
specs/011-unify-termination/
├── plan.md              # This file
├── research.md          # Phase 0 output
├── data-model.md        # Phase 1 output
├── quickstart.md        # Phase 1 output
├── contracts/           # Phase 1 output
│   └── termination-component.md
└── tasks.md             # Phase 2 output (/speckit.tasks — NOT created here)
```

### Source Code (repository root)

```text
internal/launcher/
├── terminate.go            # NEW: single shared termination component (policy layer)
├── terminate_test.go       # NEW: termination-matrix tests for the shared component
├── launcher.go             # MODIFIED: waitForCommand / runHealthCheck call the shared entry point
├── pidstore.go             # MODIFIED: Stop / StopAll delegate to the shared entry point
├── sysproc_unix.go         # MODIFIED: narrows to policy-free primitives
├── sysproc_windows.go      # MODIFIED: narrows to policy-free primitives
├── sysproc_darwin.go       # MODIFIED (group-liveness primitive only)
├── sysproc_linux.go        # MODIFIED (group-liveness primitive only)
├── sysproc_otherunix.go    # MODIFIED (group-liveness primitive only)
└── procid_*.go             # UNCHANGED (identity verification, pinned handles)

api/                        # UNCHANGED (behavior-preserving)
README.md                   # VERIFY: residual-window table still accurate
```

**Structure Decision**: Single-project layout already in place; the feature adds
one new file (`terminate.go`) in `internal/launcher` per the REFACTORING.md
REF-01 recommendation. No new packages, no new build tags, no directory moves
(those belong to REF-02/REF-03).

## Complexity Tracking

No violations to justify.

## Phase 6: Checklist Ambiguity Resolutions

Decisions recorded here resolve ambiguities raised in
`checklists/behavior-equivalence.md` that the implementation already
settles. The checklist itself is reviewer-owned and left untouched; every
item remains unchecked for the reviewer to evaluate. Evidence is
`file:line` at HEAD of branch `011-unify-termination`.

- **CHK012 (ctx-cancellation semantics)** — DECIDED by implementation
  (documented deviation since 30e9004): in **polling mode** (the stop
  path, no `Done` channel) the context is honored during the grace wait
  and the teardown wait — a canceled context ends the wait with the
  context error and no forced kill is issued after cancellation
  (`terminate.go` `awaitGracePolling`, `awaitTeardownPolling`; pinned by
  `TestTerminateTree_StopPathCanceledContext` and
  `TestTerminateTree_ContextCanceledDuringGraceWait`). In **leader mode**
  (launch/health-check paths) the context is deliberately ignored: the
  caller invokes the protocol *after* its context is done, and the
  teardown must still complete so no child outlives the launcher
  (`terminate.go` `terminateTreeLeader` doc comment, BUG-03, T079, T080).
  A signal already delivered is never unsent.
- **CHK021 / CHK037 (FR-006 removals vs FR-008 byte-stability)** — DECIDED
  by baseline audit: both removals are no-ops against the pinned
  post-BUGS baseline. The Unix launch path had no 50 ms delivery-vs-exit
  wait at baseline (research.md Finding 3), and the committed protocol
  contains none (the only `time.Sleep` calls in `terminate.go` are the
  AWAIT_TEARDOWN liveness polls). Exactly one forced group kill per
  escalation is issued in both protocol modes (`terminate.go`
  `escalateTree`, `terminateTreePolling` — one `verifyAndSignalGroup(SIGKILL,
  true)` each), so no observable log or timing changes arise from
  FR-006. Group-already-gone at escalation remains a silent no-op
  (`terminationGroupAlreadyGone`), matching baseline.
- **CHK007 (scope of the one-time BUG-10 warning)** — DECIDED by
  implementation: the warning is one-time per `Launcher` instance
  (`launcher.go` `unverifiedWarned` flag behind `unverifiedWarnMu`),
  shared by the launch and health-check paths collectively; it is not
  repeated per call or per process. The stop path never emits it — the
  operator decides via `--force-unverified` (`pidstore.go`
  `confirmStopEntry`). Pinned by `TestTerminateTree_UnverifiedPlatformFallback`
  (asserts the warning is not repeated) and the BUG-10 regression tests.
- **CHK024 (does test-helper refactoring count as modification under
  SC-002?)** — DECIDED in practice (authorized in dc6267): mechanical
  symbol renames in `sysproc_test.go`, `processgroup_linux_test.go` and
  `sysproc_windows_runtime_test.go` replaced references to deleted
  wrapper functions; every assertion, wait and failure message is
  unchanged (`git diff e97392f..HEAD --` those files shows renames
  only). SC-002 is interpreted as: no assertion may be weakened;
  renames required by deleted production symbols are permitted.
- **CHK036 (definition of "verified group SIGKILL")** — DECIDED by
  implementation: it means exactly the same identity re-verification as
  the SIGTERM step, performed immediately before the forced group signal
  by `signalGroupAfterVerify` (`terminate.go`), including the
  unverified-platform fallback and one-time warning. No stronger or
  separate verification exists.
- **CHK038 (pinned-handle fast path, objectively checkable)** — CONFIRMED
  preserved: `openProcessHandle` + `processHandle.confirmed` pin the
  instance on Linux (pidfd) and Windows (OpenProcess);
  `procid_darwin.go`/`procid_other.go` return unconfirmed handles as
  the documented fallback. Consumed only through `confirmIdentity`
  (`pidstore.go`), which gates the stop path before `terminateTree`; the
  usage set is identical to the pre-refactor baseline (verified by
  `git grep` at e97392f).

**Escalated to the reviewer (not decided here):** all remaining checklist
items are requirements-quality judgments about the spec text and stay
unchecked: CHK001–CHK006, CHK008–CHK011, CHK013, CHK015, CHK016–CHK020,
CHK022, CHK023, CHK025–CHK035. The interaction note (CHK014/CHK021/
CHK037 must be resolved together) is addressed for CHK021/CHK037 above;
CHK014 remains open because it asks whether the
`WithStartTimeRecheck`/`WithGroupAlive` injection points must be
preserved as API — the implementation preserved them and feeds
`terminationRequest`'s primitive fields, but the reviewer must confirm
that as a requirement.
