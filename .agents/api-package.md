# API Package

Public Go API for external libraries (e.g., Wails GUI).

## Key Types
- `api.Config` — alias for `config.Config`
- `api.Runner` — launches commands from config
- `api.LoadConfig(path)` — load YAML config
- `api.SaveConfig(cfg, path)` — save config

## Usage
```go
import "github.com/vadiok/launch-maestro-cli/api"

cfg, _ := api.LoadConfig("config.yaml")
runner := api.NewRunner(cfg)
err := runner.Run(ctx)
