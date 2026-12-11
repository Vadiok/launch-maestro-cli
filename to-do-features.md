# To-Do / Feature Requests

This file lists features and improvements identified during the code review that are **not bugs** — they are new functionality or enhancements. They are tracked here for future work.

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
