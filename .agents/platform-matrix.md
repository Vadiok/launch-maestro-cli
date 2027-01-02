# Platform Capability Matrix

The single source of truth for per-OS behavior. README.md and the other
documents link here instead of restating the tables. Every cell states the
implementation and a support level: **supported**, **degraded** (works with a
reduced guarantee or a warning), or **unsupported**.

| Capability | Linux | macOS (darwin) | Windows | Other Unix | Source of truth |
|---|---|---|---|---|---|
| Process identity & start time | **supported** — start time from `/proc`, instance pinned with a pidfd handle; the start time must match | **supported** — start time via `sysctl` (`kern.proc.pid.<pid>`); no handle pin, the start-time comparison is the only protection | **supported** — instance pinned with a process handle, creation time via `GetProcessTimes`; exit code 259 is disambiguated with `WaitForSingleObject` / `GetProcessTimes` | **unsupported** — no start time and no handle; only liveness is checked, so identity cannot be verified (stop requires `--force-unverified`) | `internal/launcher/procid_linux.go`, `procid_darwin.go`, `procid_windows.go`, `procid_other.go` |
| Zombie detection | **supported** — process state `Z` read from `/proc` | **supported** — kernel process table via `sysctl` kinfo (`SZOMB`) | **supported** — toolhelp process snapshot | **degraded** — the state cannot be read; a zombie is reported as running until its parent reaps it | `internal/launcher/sysproc_linux.go`, `sysproc_darwin.go`, `sysproc_windows.go`, `sysproc_otherunix.go` |
| Process group | **supported** — detached: `Setsid`; attached: `Setpgid`; group signaled with `kill(-pgid, sig)`, no raw-PID fallback | **supported** — same as Linux | **supported** — `CREATE_NEW_PROCESS_GROUP` (`+ DETACHED_PROCESS` when detached); graceful: console control event (`CTRL_BREAK_EVENT`) where a console is attached, then `taskkill /T` without `/F`; forced: `taskkill /T /F` after the grace period; the whole process tree is the unit of the wait | **supported** (group) — same as Linux for the group mechanics; identity verification is degraded (see above) | `internal/launcher/sysproc_unix.go`, `sysproc_windows.go`, `terminate.go` |
| Shell invocation (`shell: true`) | **supported** — `/bin/sh -c`; POSIX single-quote argument encoding (`'\''`) | **supported** — same as Linux | **supported, with caveats** — `cmd.exe /S /C`; dual-parser argument encoding (`CommandLineToArgvW` + `cmd.exe`); `cmd.exe` expands a percent reference to a variable that is set (no quoting prevents it), a warning naming the command, the argument position and the reference is printed and the run continues; `!VAR!` is left unchanged (delayed expansion is off) | **supported** — same as Linux | `internal/config/shell_unix.go`, `shell_windows.go`; `internal/launcher/shellcmd_windows.go`, `shellwarn_windows.go`, `shellwarn_other.go` |
| File locking (PID store + launch lock) | **supported** — `flock` (`LOCK_EX\|LOCK_NB`) with a context-aware 20 ms poll; a filesystem without the lock degrades to warn-and-proceed | **supported** — same as Linux | **supported** — `LockFileEx`; `ERROR_LOCK_VIOLATION` retried with a 20 ms poll, any other failure is fatal for the lock and degrades to warn-and-proceed | **degraded / unsupported** — no advisory lock (aix, illumos, and non-Unix): warn-and-proceed, concurrent invocations may race | `internal/launcher/filelock_unix.go`, `filelock_windows.go`, `filelock_other.go` |
| Termination grace | **supported** — SIGTERM to the group, 10 s grace (default), then a verified group SIGKILL | **supported** — same protocol, identical constants | **supported** — console event / `taskkill /T`, same 10 s grace, then `taskkill /T /F` | **supported** — same protocol; launch-time termination of the tool's own commands uses the unverified fallback with a one-time warning | `internal/launcher/terminate.go` (`defaultStopGracePeriod` in `pidstore.go`) |

Notes:

- The termination protocol and its constants (10 s default grace, 10 ms group
  liveness poll) are identical across platforms; only the identity check and
  the signal mechanism differ.
- `shell_path` replaces the default shell per command; on Windows it replaces
  `cmd.exe` and the arguments then follow the quoting rules of that shell.
- A detached Windows process (`DETACHED_PROCESS`) has no console, so the
  graceful phase is best effort there; the forced whole-tree termination after
  the grace period is the guarantee.
