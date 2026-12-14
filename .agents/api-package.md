# API Package

Public Go API for external libraries (e.g., Wails GUI).

## Key Types
- `api.Config` — alias for `config.Config`
- `api.Command` — alias for `config.Command`
- `api.HealthCheck` — alias for `config.HealthCheck` (readiness probe of a command)
- `api.StringOrList`, `api.DelaySeconds`, `api.TimeoutSeconds` — aliases for the matching config types
- `api.Runner` — launches commands from config
- `api.LoadConfig(path)` — load YAML config (expands env vars, applies defaults)
- `api.LoadConfigRaw(path)` — load YAML config for editing (keeps `${VAR}` placeholders)
- `api.SaveConfig(cfg, path)` — save config

## Editing a configuration
Use the raw load, so that the `${VAR}` placeholders of the file are kept and
the values of the current environment are not baked into the saved file:

```go
cfg, _ := api.LoadConfigRaw("config.yaml")
_ = api.AddCommand(cfg, api.Command{Name: "api", Cmd: "my-api"})
_ = api.SaveConfig(cfg, "config.yaml")
```

## Usage
```go
import "github.com/vadiok/launch-maestro-cli/api"

cfg, _ := api.LoadConfig("config.yaml")
runner := api.NewRunner(cfg)
err := runner.Run(ctx)
```
