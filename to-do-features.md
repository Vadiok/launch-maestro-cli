# To-Do / Feature Requests

This file lists features and improvements identified during the code review that are **not bugs** — they are new functionality or enhancements. They are tracked here for future work.

## CLI / UX

### Commands: list, status, validate
**Description:** Add `list` (show commands), `status` (show running processes), and `validate` (validate config without running).
**Why:** Useful for managing and debugging configurations without launching anything.

### Default config path
**Description:** Default to `./launch-maestro.yaml` when `-config` is not provided, matching the `init` command default.
**Why:** Users should not be forced to pass `-config` for the most common case.

### Inherit global `-config` for subcommands
**Description:** Make `add`/`remove` inherit the global `-config` value instead of requiring their own flag.
**Why:** Currently `launch-maestro-cli -config x.yaml add ...` silently loses the global `-config`.

### `--args` shlex parsing
**Description:** Replace comma-split with shell-like argument parsing (e.g. `mattn/go-shellwords`) so arguments with spaces/commas can be passed.
**Why:** Currently `"a, b, c"` produces `["a", " b", " c"]` and arguments with commas are impossible.

### `version` as subcommand
**Description:** Add `version` subcommand in addition to the `--version` flag.
**Why:** More conventional CLI interface.

## API (public `api` package)

### Logger injection in Runner
**Description:** Add `WithLogger(*slog.Logger)` / `WithWriter(io.Writer)` options to `NewRunner`, defaulting to discard.
**Why:** GUI consumers (e.g., Wails) need to route logs to their own UI, not stderr.

### Config copy for race safety
**Description:** Copy the config in `NewRunner` or document immutability, to avoid data races if the GUI edits the config while `Run` is active.
**Why:** `Runner` stores a pointer to the user's config.

### Validate / Order / Stop / StopAll
**Description:** Add `Validate(cfg)`, `Order(cfg)` (preview launch plan), `Stop(name)` / `StopAll()` by PID, and start/stop callbacks for UI progress.
**Why:** GUI consumers need these to build a visual launcher.
