# Data Model: Public `api` Package Hygiene (REF-11)

Date: 2027-01-02

No new entities are introduced. The change alters one creation contract and
documentation only. The existing entities (from the spec's Key Entities) and their
post-change rules:

## Configuration

- Represented to consumers solely by the exported alias `api.Config`
  (= `internal/config.Config`); consumers can never import the internal package.
- **Validation rules (unchanged)**: command name/cmd required, names unique,
  dependencies must exist, no dependency cycles; strict YAML (unknown fields
  rejected); defaults `detach: true`, `shell: false`.
- Lifecycle (load → edit → save): `LoadConfigRaw` (no env expansion, no defaults) →
  `AddCommand`/`RemoveCommand` → `SaveConfig` (atomic write, 0600). `LoadConfig`
  applies env expansion and defaults and is for launching, not editing.
- **Nil rule (new)**: a nil `*Config` passed to `NewRunner` is rejected with a clear
  error at creation time; no runner is created. Other entry points (`SaveConfig`,
  `Validate`, `Order`, `AddCommand`, `RemoveCommand`) keep their existing behavior
  on nil receivers (methods on the aliased type).

## Runner

- Created from a non-nil configuration plus options (`RunnerOption`).
- **Creation contract (changed)**: `NewRunner(cfg *Config, opts ...RunnerOption)
  (*Runner, error)` — returns `(nil, error)` when `cfg` is nil; error is a clear
  English message; no side effects (no PID store touched, no callbacks registered,
  no launcher constructed).
- **State transitions**: created → (prepareErr recorded if preparation fails) →
  `Run` (returns `prepareErr` before launching, or the launcher outcome) →
  running → `Stop`/`StopUnverified`/`StopAll`.
- Owns a deep copy of the configuration made at creation (`copyConfig`); later
  caller mutations never affect the runner (unchanged contract).
- Signatures unchanged in this feature; stop-result surfacing is FEA-03.

## RunnerOption

- Knobs applied at creation only: `WithLogger`, `WithWriter`, `WithPIDStore`,
  `WithStartCallback`, `WithStopCallback`. Unchanged.

## Launch-guard refusal

- Re-exported `ErrCommandsAlreadyRunning` (sentinel, `errors.Is`) and
  `RunningCommandsError` (typed, `errors.As`). Unchanged; documentation must keep
  directing consumers to these `api` symbols only.

## Warnings

- `Config.Warnings` (reachable via the alias) carries non-fatal validation
  warnings; documentation for `Validate` must describe warning inspection using only
  `api`-reachable symbols, never `config.Load`.
