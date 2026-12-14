<!--
Sync Impact Report — temporary review scratch material.
Remove this comment before the amended constitution is committed.

Version change: (no previous version) → 1.0.0
  Initial adoption of concrete content from the resolved constitution scaffold
  (core template layer). No previously ratified constitution existed, so this
  is a new baseline rather than a MAJOR/MINOR/PATCH bump.

Added principles (all eight are new in v1.0.0):
  - I. Modular Architecture
  - II. English-Only Artifacts
  - III. Test-First Development and Coverage Gates
  - IV. Automated Quality Gates
  - V. Dependency Injection and Explicit State
  - VI. Cross-Platform Portability
  - VII. Structured Observability
  - VIII. Public API Stability and Semantic Versioning

Modified principles: none — no prior ratified principles existed.

Added sections:
  - Technical Constraints & Security (from the template's second section slot)
  - Development Workflow & Quality Gates (from the template's third section slot)

Removed sections: none.

Deferred items / TODO placeholders: none.
-->

# Launch Maestro Constitution

## Core Principles

### I. Modular Architecture

Launch Maestro MUST keep its code organized by responsibility in four packages:
`internal/config` (data structures, YAML parsing, validation, topological sort),
`internal/launcher` (process execution, dependency handling, context and signal
management), `internal/logger` (structured logging), and
`cmd/launch-maestro-cli` (flag parsing, wiring, graceful shutdown). The `api/`
directory is the only public surface and MUST remain outside `internal/`. A
package MUST NOT reach into another package for work that belongs to a third
one, and coupling between packages MUST go through exported APIs only.

Rationale: independently testable units keep process management predictable and
let external consumers reuse the library without depending on CLI internals.

### II. English-Only Artifacts

All comments, documentation, log messages, and error strings MUST be written in
English, and identifiers MUST use English names. Non-English text in
user-visible output is a defect, not a style preference.

Rationale: the tool is distributed under an open-source license and its output
is read by operators and scripts regardless of locale.

### III. Test-First Development and Coverage Gates

Every new or changed behavior MUST ship with tests in the same package
(`*_test.go`), written as table-driven tests where applicable and named
`Test<Function>_<Scenario>` or `Test<Type>_<Method>_<Scenario>`. Tests MUST pass
under the race detector (`go test -race ./...`) and MUST NOT depend on network
access, databases, or other external services; filesystem isolation MUST use
`t.TempDir()`. Coverage floors are: `config` at least 90%, `launcher` at least
80%, `logger` at least 70%, and the project overall at least 80%.

Rationale: the launcher manages operating-system processes, so regressions
surface as orphaned processes, deadlocks, or lost PID state — exactly the
failures that regression tests have to pin down.

### IV. Automated Quality Gates

Before a change is merged, `make fmt && make vet && make test && make lint` MUST
pass, and `.golangci.yml` is the authoritative lint configuration (including
`staticcheck`, `govet` with shadow checking, `errcheck`, `gosec`, `revive`,
`gocyclo` at complexity 15, `dupl` at threshold 100, and `misspell` in US
locale). The CI pipeline MUST keep the `test` job (race detector plus coverage
artifact), the `lint` job, the `vuln` job (govulncheck), and the `cross-build`
job green on every push and pull request to `main` or `master`. Commits MUST
follow Conventional Commits, and pull request titles MUST use the
`<type>(<scope>): <description>` format.

Rationale: the same gates run locally and in CI, so a green local run is real
evidence that CI will pass.

### V. Dependency Injection and Explicit State

Runtime state MUST be passed explicitly; packages MUST NOT expose package-level
mutable globals or singletons. `internal/logger` is a pure dependency-injection
package: each caller constructs its own `*slog.Logger` through `logger.New(...)`
and passes it down to the components that need it. Shared mutable state MUST be
protected by `sync.Mutex`, parallel execution MUST be coordinated with
`sync.WaitGroup`, and error collection MUST use a channel. Long-running
operations MUST accept a `context.Context` for cancellation and timeouts.
Expected failures MUST be returned as errors, never raised as panics, and errors
MUST be wrapped with `%w` together with a descriptive English message.

Rationale: explicit state keeps the launcher testable in isolation and prevents
state from leaking between invocations.

### VI. Cross-Platform Portability

Platform-specific behavior — process-group setup, process signaling, and shell
invocation — MUST live in build-tagged files (for example `sysproc_*.go`,
`procid_*.go`, `shell_*.go`) so that `linux`, `darwin`, and `windows` build from
one source tree. `make cross-build` and the CI `cross-build` job (linux,
darwin, and windows on amd64 and arm64 with `CGO_ENABLED=0`) MUST succeed.

Rationale: the CLI is released for several operating systems, so a build break
on any one of them blocks the release for all of them.

### VII. Structured Observability

All logging MUST go through `internal/logger` and the standard `log/slog` API,
MUST default to JSON output on stderr, and MUST use structured key/value
attributes such as `name`, `pid`, and `error`. Debug output via `fmt.Println` or
`log.Printf` MUST NOT be added to production paths. Values supplied through the
`env` field MUST NOT be written to logs, because they may carry secrets.

Rationale: operators parse this output in pipelines, so unstructured lines are
lost and leaked secrets cannot be recovered.

### VIII. Public API Stability and Semantic Versioning

Only the `api/` package is public; every other package MUST remain under
`internal/`. Breaking changes to the exported API of `api/` REQUIRE a MAJOR
version bump and migration notes in the release notes. The CLI flag set and the
YAML configuration schema are user-facing contracts: unknown YAML fields MUST
be rejected, settings that have no effect MUST produce warnings, and the
documented defaults (`detach: true`, `shell: false`) MUST be preserved unless
the release notes state otherwise. Releases MUST be published as semver tags
`vX.Y.Z` through `make release`.

Rationale: both the Go API and the config file are depended upon by external
consumers who cannot be forced to upgrade in lockstep with the tool.

## Technical Constraints & Security

- The Go language version is the one declared in `go.mod` (currently 1.27.5);
  local toolchains and CI MUST use that version.
- YAML parsing MUST use `gopkg.in/yaml.v3`; a second YAML implementation MUST NOT
  be introduced.
- Configuration files MUST be written atomically (temporary file plus rename)
  with `0600` permissions, because the `env` field may contain secrets.
- Secret values MUST NOT be committed to the repository, printed to standard
  output or standard error, or written to the PID file; the PID file stores only
  the process identity and start time needed to avoid signaling a reused PID.
- New runtime dependencies MUST be justified in the pull request and MUST leave
  `go mod tidy` clean; `govulncheck` MUST report no known vulnerabilities for
  the shipped dependency set.
- Only the standard library and the dependencies already declared in `go.mod`
  (`gopkg.in/yaml.v3`, `github.com/mattn/go-shellwords`, `golang.org/x/sys`) are
  permitted without an explicit review.

## Development Workflow & Quality Gates

- The local verification loop is `make fmt && make vet && make test && make
  lint`.
- Tests are colocated with the code they cover as `*_test.go` files in the same
  package; a new package MUST include a test file.
- Documentation MUST be updated in the same change whenever behavior changes:
  `README.md` for user-facing behavior, `AGENTS.md` and `.agents/*.md` for
  agent and contributor guidance.
- Pull requests MUST satisfy the checklist in `.agents/contributing.md` and MUST
  pass the CI pipeline before review.
- Releases follow the tag-then-CI flow: create a `vX.Y.Z` tag with
  `make release` and let the release workflow produce the artifacts.

## Governance

- This constitution is the highest-level governance document of the project and
  supersedes conflicting guidance in `README.md`, `AGENTS.md`, and
  `.agents/*.md`. Those documents remain the detailed day-to-day guidance and
  MUST be kept consistent with this constitution.
- Amendment procedure: update `.specify/memory/constitution.md` only, record a
  Sync Impact Report as an HTML comment describing the version change and the
  modified, added, and removed principles and sections, then obtain maintainer
  approval. The impact report is review scratch material and MUST be removed
  before the amendment is committed.
- Versioning policy: the constitution version follows semantic versioning —
  MAJOR for removing or redefining a principle, MINOR for adding a principle or
  materially expanding guidance, PATCH for clarifications, wording changes, and
  typo fixes.
- Compliance review: every pull request MUST be reviewed against the
  Automated Quality Gates principle and the Development Workflow section. A
  violation MUST be fixed, or explicitly waived in the pull request description,
  before merge.
- A change that invalidates a principle MUST update the corresponding code,
  tests, and documentation in the same change set.

**Version**: 1.0.0 | **Ratified**: 2026-12-14 | **Last Amended**: 2026-12-14
