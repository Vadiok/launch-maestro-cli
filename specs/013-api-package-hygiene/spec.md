# Feature Specification: Public `api` Package Hygiene (REF-11)

**Feature Branch**: `refactor/api-hygiene`

**Created**: 2027-01-02

**Status**: Draft

**Input**: User description: "Clean up the public api package: consumer-facing documentation must reference only api symbols, describe the load/edit/save flow and the run contract, and guard against a nil configuration. Scope: REF-11 in `.agents/to-do/REFACTORING.md`."

## Clarifications

### Session 2027-01-02

- Q: When `NewRunner` receives a nil configuration, what exact behavior should the consumer see? → A: `NewRunner(nil, ...)` returns a descriptive error immediately at creation time; no runner is created (Option A).
- Q: Should this change actually reshape `Stop`/`StopAll` signatures now, or only forbid compat wrappers? → A: Keep current signatures; the only obligation is "no deprecated wrappers or compat aliases"; reshaping is deferred to FEA-03 (Option A).

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Documentation references only importable symbols (Priority: P1)

A Go developer building a consumer of the `api` package (for example, the planned GUI
frontend) reads the package documentation with an editor's "hover/go-to-definition"
support or the rendered godoc. Today some doc comments tell them to use
`config.Load` — an internal symbol they cannot import — and one comment mentions
`config.Load` to inspect warnings instead of the public `Validate` surface. The
developer should be able to rely on every consumer-facing doc comment mentioning only
symbols reachable from the `api` package itself, so nothing in the documentation
points at code they cannot use.

**Why this priority**: Misleading documentation actively misdirects the stated target
consumer (the GUI use case) and is the core complaint of REF-11; fixing it is
self-contained and unblocks correct consumer integration.

**Independent Test**: Full-text inspection of every exported doc comment in the
`api` package: no `internal/...` path or internal-only symbol (e.g. `config.Load`)
is mentioned; the load/edit/save flow and the run contract are described accurately.

**Acceptance Scenarios**:

1. **Given** the `api` package documentation, **When** a consumer reads the comment
   on `Validate` (or any other exported symbol), **Then** it suggests only `api`
   package symbols for related operations, never internal ones.
2. **Given** a consumer who wants to load a configuration for editing, **When** they
   read `LoadConfig`/`LoadConfigRaw`/`SaveConfig`/`AddCommand`/`RemoveCommand`
   documentation, **Then** the load → edit → save flow is described consistently and
   correctly across these entry points.

### User Story 2 - Nil configuration handled predictably (Priority: P2)

A consumer calls `NewRunner(nil)` (or `copyConfig` receives a nil configuration) —
for example because a file load failed and the error was not checked. Today this
panics deep inside the package, crashing the consumer's application. Instead, the
consumer must get a clear, actionable error returned by `NewRunner` itself, so their
application can present a message instead of crashing.

**Why this priority**: An avoidable panic in the public surface can take down the
consumer's whole application; guarding it is small, independently testable, and
prevents the worst failure mode.

**Independent Test**: Call `NewRunner(nil)` and assert a clear error — no panic
and no runner created; the existing happy-path api tests remain green.

**Acceptance Scenarios**:

1. **Given** a nil configuration, **When** `NewRunner(nil)` is called, **Then** the
   call does not panic, no runner is created, and the consumer receives a clear
   error explaining that a configuration is required.
2. **Given** a valid configuration, **When** `NewRunner(cfg)` is called, **Then**
   behavior is unchanged: the runner copies the configuration, prepares it and is
   ready to `Run`.

### User Story 3 - Signature reshaping for the future API surface (Priority: P3)

A consumer building the stop/completion surface of the upcoming FEA-03 needs the
`api` shapes to fit. Since the project has no external consumers yet, the public
signatures could be reshaped freely now (discarding stop results is the current
smell: `Stop`/`StopAll` drop information). However, FEA-03's exact stop-result
shape is not yet specified, so this change keeps the current signatures and only
guarantees that no deprecated wrappers or compat aliases are added; signature
reshaping is deferred to FEA-03, which will then do it in one breaking change with
all call sites, tests and docs updated in the same change.

**Why this priority**: It protects against API accretion, but changes nothing visible
today; it is the enabling constraint rather than user-facing value.

**Independent Test**: All `api` tests, CLI tests and full checks
(`make test`, `make lint`, `make fmt-check`, `go test -race ./...`) pass with the
unchanged signatures; no compat aliases exist.

**Acceptance Scenarios**:

1. **Given** the public `api` surface, **When** FEA-03 is planned, **Then** it can
   reshape and extend the existing entry points in one breaking change rather than
   adding parallel compat variants.
2. **Given** the change, **When** docs and tests are reviewed, **Then** no deprecated
   wrappers, compat aliases or duplicate entry points were introduced, and the
   current `Stop`/`StopAll` signatures are unchanged.

### Edge Cases

- What happens when `NewRunner` receives a nil configuration (panic must be
  prevented — a clear error is returned at creation and no runner is created)?
- What happens when a configuration pointer is valid but its `Commands` are invalid:
  the runner must report the preparation error on `Run` exactly as today
  (the `prepareErr` contract is preserved).
- What happens when a consumer mutates their configuration after `NewRunner`
  returns: the runner's copy must isolate the run (existing contract, unchanged).
- What about the package-level type aliases (`Config`, `Command`, …): their doc
  comments must not imply consumers can or should reach the internal types.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: Every exported doc comment in the public `api` package MUST reference
  only symbols importable from the `api` package itself; no comment may direct
  consumers to internal packages or internal-only symbols.
- **FR-002**: The documentation MUST accurately describe the load/edit/save flow
  (load a file for editing without env expansion, add/remove commands, save) and the
  run contract (configuration is copied and prepared at runner creation; preparation
  errors surface on `Run`; the launch-guard refusal is matchable via the re-exported
  sentinel/typed error).
- **FR-003**: `NewRunner` MUST NOT panic when given a nil configuration; it MUST
  return a clear error immediately at creation time (no runner is created) and
  have no side effects.
- **FR-004**: The nil guard MUST be covered by a dedicated test alongside the
  existing api test suite, and all existing api tests MUST remain green.
- **FR-005**: Current public signatures (including `Stop`/`StopAll`) MUST remain
  unchanged in this task; the change MUST NOT introduce deprecated wrappers or
  compat aliases. Signature reshaping is deferred to FEA-03, which MUST then update
  every call site, test and doc in the same change.
- **FR-006**: User-visible CLI behavior MUST remain identical; this is a
  refactor-phase task with no behavioral change to the CLI.
- **FR-007**: README and `.agents/api-package.md` MUST stay consistent with the
  changed `api` surface.

### Key Entities

- **Configuration**: the command set a consumer loads, edits and saves; in the api
  surface it is represented solely by the package's exported type alias.
- **Runner**: the object a consumer creates from a (non-nil) configuration plus
  options, and then runs, queries and stops; owns the copied/prepared configuration
  and the run contract.
- **RunnerOption**: configuration knobs (logger, writer, PID store path, start/stop
  callbacks) applied at runner creation only.
- **Launch-guard refusal**: the re-exported sentinel/typed error a consumer matches
  to detect that commands are already running.

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Zero mentions of internal packages or internal-only symbols in the
  `api` package's exported documentation (verified by a full-text check).
- **SC-002**: A consumer passing a nil configuration to runner creation gets a clear
  error, no runner, and no panic in 100% of tested cases.
- **SC-003**: All existing api tests plus the new nil-guard test pass; the full check
  suite (`make test`, `make lint`, `make fmt-check`, `go test -race ./...`) is green
  and Windows/macOS cross-builds compile.
- **SC-004**: A consumer can describe the correct load/edit/save flow and the run
  contract purely from the package documentation, without consulting internal code
  or maintainers (documentation review sign-off).

## Assumptions

- No external consumers exist yet, so breaking signature changes are acceptable and
  no backward-compatibility wrappers are required (per the global REFACTORING.md
  contract for this phase).
- Surfacing stop results (completion surface) is FEA-03's scope; this task only
  ensures no parallel compat entry points are created. Signature reshaping is
  deferred to FEA-03, whose exact stop-result shape is not yet specified.
- The `Config = config.Config` alias mechanism itself stays: consumers cannot import
  `internal/config`, but aliasing internal types is fine as long as documentation
  never directs consumers to the internal package.
- CLI behavior and flags are unchanged in this phase; only the `api` package, its
  tests and its documentation (README, `.agents/api-package.md`) are touched.
