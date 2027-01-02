# Public Go API Contract: `api` package (post REF-11)

Date: 2027-01-02

The `api/` package is the project's only public surface. This contract documents the
exported surface as it will be after REF-11. All signatures are unchanged except
`NewRunner`, which gains an error return (breaking; permitted — no external
consumers yet).

## Types (aliases; consumers never import `internal/config`)

```go
type Config         = config.Config         // purpose documented, not provenance
type Command        = config.Command
type StringOrList   = config.StringOrList
type DelaySeconds   = config.DelaySeconds
type TimeoutSeconds = config.TimeoutSeconds
type HealthCheck    = config.HealthCheck

type RunnerOption func(*Runner)
type Runner struct{ /* unexported fields */ }

// Launch-guard refusal, re-exported for errors.Is / errors.As:
var ErrCommandsAlreadyRunning = launcher.ErrCommandsAlreadyRunning
type RunningCommandsError = launcher.RunningCommandsError
```

## Configuration load/edit/save flow

```go
func LoadConfig(path string) (*Config, error)   // expands ${VAR}, applies defaults; for launching
func LoadConfigRaw(path string) (*Config, error) // no expansion, no defaults; for editing
func NewConfig() *Config
func SaveConfig(cfg *Config, path string) error  // atomic, 0600
func AddCommand(cfg *Config, cmd Command) error
func RemoveCommand(cfg *Config, name string, cascade bool) error
func Validate(cfg *Config) error                 // warnings inspection via Config.Warnings
func Order(cfg *Config) ([]string, error)       // topological launch order
```

Edit flow contract: `LoadConfigRaw` → `AddCommand`/`RemoveCommand` → `SaveConfig`,
keeping `${VAR}` placeholders intact.

## Runner contract

```go
func NewRunner(cfg *Config, opts ...RunnerOption) (*Runner, error)  // CHANGED: +error
func WithLogger(log *slog.Logger) RunnerOption      // default: io.Discard
func WithWriter(w io.Writer) RunnerOption           // ignored if WithLogger set
func WithPIDStore(path string) RunnerOption        // required for Stop*/StopAll of detached processes
func WithStartCallback(f func(name string)) RunnerOption
func WithStopCallback(f func(name string)) RunnerOption

func (r *Runner) Run(ctx context.Context) error     // prepareErr surfaces here, if any
func (r *Runner) GetPIDs() map[string]int
func (r *Runner) Stop(ctx context.Context, name string) error            // signature unchanged
func (r *Runner) StopUnverified(ctx context.Context, name string) error  // unchanged
func (r *Runner) StopAll(ctx context.Context) error                     // unchanged
```

### `NewRunner` rules

1. `cfg == nil` → returns `(nil, error)` with a clear English message; no side
   effects. Never panics.
2. Valid `cfg` → runner holds a deep copy; caller mutations after creation have no
   effect (unchanged).
3. Preparation (defaults + single env expansion) happens at creation; preparation
   failures are stored and returned by `Run` before any process starts
   (`prepareErr` contract, unchanged).
4. No deprecated wrappers, compat aliases, or duplicate entry points are added;
   stop-result surfacing is FEA-03's breaking change, not this one.

## Documentation contract (enforced by SC-001)

Every exported doc comment references only symbols importable from `api` — no
`internal/...` paths, no internal-only symbols such as `config.Load`.
