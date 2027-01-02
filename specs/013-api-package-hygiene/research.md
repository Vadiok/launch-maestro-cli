# Research: Public `api` Package Hygiene (REF-11)

Date: 2027-01-02

## Findings from code inspection (`api/api.go`, 296 lines)

### Doc-comment defects found (full-text scan)

1. `Validate` doc comment (line 71–72): "Non-fatal warnings are ignored; use
   `config.Load` to inspect them." — references an internal-only symbol. Consumers
   cannot import `internal/config`. Decision: reword to describe warnings behavior
   using only `api` symbols (e.g. warnings are exposed on the loaded `Config`'s
   warnings field or via `LoadConfig`; confirm which surface actually exposes
   warnings — `config.Config` carries a `Warnings []string` field, which is reachable
   through the `Config` alias, so the comment can point to that field without naming
   the internal package).
2. Package comment and all other exported symbols were scanned: no other
   `internal/...` path or internal-only symbol appears in exported doc comments;
   the `Config = config.Config` aliases are acceptable per the spec's assumption as
   long as comments never direct consumers to `internal/config` (e.g. "alias for
   config.Config" must be reworded to describe the type's purpose rather than its
   internal provenance).
3. The load/edit/save flow and run contract are already partially described;
   `LoadConfig`/`LoadConfigRaw`/`SaveConfig`/`AddCommand`/`RemoveCommand` comments
   must be made mutually consistent (currently `LoadConfig`'s comment duplicates part
   of the flow).

### Nil-panic root cause

`NewRunner(cfg *Config, ...) *Runner` calls `copyConfig(cfg)`, which dereferences
`cfg` (`cfgCopy := *cfg`) — a nil `cfg` panics at `api/api.go:271`. Guard belongs at
the top of `NewRunner`, before any option application side effects.

**Decision**: change the signature to
`NewRunner(cfg *Config, opts ...RunnerOption) (*Runner, error)` returning
`(nil, fmt.Errorf("...: %w", ...))`-style descriptive error for nil cfg — per spec
clarification session 2027-01-02 (Option A).

**Rationale**: fails fast at the boundary; matches constitution Principle V
("expected failures MUST be returned as errors, never panics"); simplest to test.

**Alternatives considered**: returning a runner that errors on `Run` (mirrors the
existing `prepareErr` pattern — rejected: hides the mistake and keeps a half-usable
object alive); documented panic (rejected: contradicts the spec's "no panic"
requirement).

### Signature reshaping (FR-005)

**Decision**: keep all current signatures unchanged, including `Stop`/`StopAll`
which currently discard the launcher's stop results (`_, err := ...`). Add no
wrappers or aliases. Reshaping is deferred to FEA-03.

**Rationale**: spec clarification session 2027-01-02 (Option A); FEA-03's exact
stop-result shape is not yet specified, so reshaping now risks a second breaking
change. Alternatives considered: reshape now (rejected: speculative), partial
reshape (rejected: same risk with a worse half-state).

### Call sites of `api.NewRunner`

`internal/` and `cmd/` do not import the `api` package (they use `internal/config`
and `internal/launcher` directly); the only call sites are `api/api_test.go` and
`api/sysproc_*_test.go`, all updated in the same change. README and
`.agents/api-package.md` code examples must be updated to the two-return form.

### Error-message style

Project convention (constitution II, V): English, descriptive, wrapped with `%w`
where an underlying error exists. For the nil-config guard a fresh
`errors.New`/`fmt.Errorf` message like `"NewRunner: configuration must not be nil"`
is appropriate (no underlying error to wrap).

## Resolved NEEDS CLARIFICATION items

None remain — Technical Context had no unknowns; all research questions above are
resolved with decisions recorded.
