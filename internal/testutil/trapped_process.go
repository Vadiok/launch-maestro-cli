// Package testutil provides deterministic, PID-scoped process-test
// helpers shared by the launcher, cli, and cmd test suites.
//
// Every wait in this package polls an observable condition (a ready
// file, process or group liveness, a persisted PID store entry) with a
// bounded deadline. Tests must never synchronize on fixed sleeps or on
// name-based process matching (pkill/pgrep); StartTrappedProcess and
// the wait helpers below are the only sanctioned synchronization
// primitives.
//
// The package is intentionally a regular (non _test) package so it can
// be imported from *_test.go files of other packages. It depends only
// on the standard library and must never import the packages under
// test.
package testutil

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// readyFileEnv is the environment variable through which the wrapped
// child script learns the absolute path of its readiness marker.
const readyFileEnv = "TESTUTIL_READY_FILE"

// pollInterval is the fixed interval between observable-condition
// checks inside every wait loop. It is a poll cadence, not a
// synchronization gate: the loop always also honors the deadline.
const pollInterval = 10 * time.Millisecond

// Sentinel errors for the readiness wait, wrapped into the concrete
// failure messages so callers can match on a static cause.
var (
	errReadyFileTimeout   = errors.New("trapped process did not create its ready file within the timeout")
	errReadyFileCancelled = errors.New("trapped process did not create its ready file before the context was canceled")
)

// config carries the effective options for StartTrappedProcess. The
// context is stored as its done channel and error accessor to keep
// the struct free of a context.Context field.
type config struct {
	timeout time.Duration
	done    <-chan struct{}
	ctxErr  func() error
}

// Option customizes StartTrappedProcess.
type Option func(*config)

// WithTimeout bounds the readiness-marker wait. The default is 10s.
func WithTimeout(d time.Duration) Option {
	return func(c *config) {
		c.timeout = d
	}
}

// WithContext binds the readiness wait and the child lifetime to ctx:
// canceling ctx aborts the readiness wait (failing the test) and tears
// the child down during cleanup.
func WithContext(ctx context.Context) Option {
	return func(c *config) {
		c.done = ctx.Done()
		c.ctxErr = ctx.Err
	}
}

// TrappedProcess is a handle to a test-owned child process whose signal
// trap is installed before the test may interact with it. All signals
// and liveness probes are scoped to exactly PID and its process group
// (PGID); no name- or pattern-based matching is ever used.
type TrappedProcess struct {
	// PID is the operating-system process id of the child shell.
	PID int

	// PGID is the process-group id of the child. On unix it equals
	// PID because the child is started as its own group leader; on
	// windows it mirrors PID and group operations degrade to
	// single-process operations.
	PGID int

	// ReadyFile is the absolute path (under t.TempDir()) of the
	// readiness marker created by the child strictly after its trap
	// is installed. StartTrappedProcess returns only once it exists.
	ReadyFile string

	cmd    *exec.Cmd
	script string
	killed bool
}

// StartTrappedProcess starts a child shell whose script installs a
// signal trap (ignoring SIGTERM) and then creates the ready file before
// running the user payload:
//
//	sh -c 'trap "" TERM; touch "$TESTUTIL_READY_FILE"; <script>'
//
// The child runs in its own process group, so the payload can populate
// the group with background children. StartTrappedProcess returns only
// after the ready file exists, which proves the trap is installed: a
// test that signals the process after this point can never signal an
// unprepared process.
//
// It fails the test when the ready file does not appear within the
// timeout (default 10s, WithTimeout-overridable, WithContext
// -cancellable), reporting the PID, the composed command, and the
// marker path. A t.Cleanup is registered that kills exactly this
// process (and its group) even on assertion failure.
func StartTrappedProcess(t *testing.T, script string, opts ...Option) *TrappedProcess {
	t.Helper()

	cfg := config{timeout: 10 * time.Second}
	for _, opt := range opts {
		opt(&cfg)
	}

	readyFile := filepath.Join(t.TempDir(), "ready")
	composed := `trap "" TERM; touch "$` + readyFileEnv + `"; ` + script

	//nolint:gosec,noctx // The script is provided by the test, never by untrusted input; the child lifetime is bounded by the t.Cleanup kill.
	cmd := exec.Command("sh", "-c", composed)
	cmd.Env = append(os.Environ(), readyFileEnv+"="+readyFile)
	applySysProcAttr(cmd)

	if err := cmd.Start(); err != nil {
		t.Fatalf("start trapped process %q: %v", composed, err)
	}

	proc := &TrappedProcess{
		PID:       cmd.Process.Pid,
		PGID:      cmd.Process.Pid,
		ReadyFile: readyFile,
		cmd:       cmd,
		script:    composed,
	}

	// Reap the child as soon as it exits so liveness probes observe
	// a real exit instead of a zombie.
	go func() { _ = cmd.Wait() }()

	t.Cleanup(func() { proc.cleanup() })

	if err := waitForReadyMarker(proc, cfg); err != nil {
		t.Fatalf("%v", err)
	}

	return proc
}

// waitForReadyMarker blocks until the child's ready file exists, the
// configured timeout elapses, or the bound context is canceled. All
// failure paths report PID, command, and marker path.
func waitForReadyMarker(proc *TrappedProcess, cfg config) error {
	deadline := time.Now().Add(cfg.timeout)
	for {
		if _, err := os.Stat(proc.ReadyFile); err == nil {
			return nil
		}
		if cfg.done != nil {
			select {
			case <-cfg.done:
				return fmt.Errorf(
					"%w: pid=%d command=%q ready file %s: %w",
					errReadyFileCancelled, proc.PID, proc.script, proc.ReadyFile, cfg.ctxErr(),
				)
			default:
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf(
				"%w: pid=%d command=%q ready file %s within %s",
				errReadyFileTimeout, proc.PID, proc.script, proc.ReadyFile, cfg.timeout,
			)
		}

		time.Sleep(pollInterval)
	}
}

// Alive reports whether the trapped process is still running. A
// process that has exited (and been reaped) is not alive.
func (proc *TrappedProcess) Alive() bool {
	return proc.alive()
}

// WaitForGone polls until the trapped process — and on unix every
// remaining member of its process group — has exited, failing the
// test when they are still alive after the bounded timeout. The poll
// observes liveness only; no sleep is used as a synchronization gate.
func (proc *TrappedProcess) WaitForGone(t *testing.T) {
	t.Helper()

	waitForConditionf(t, 5*time.Second, func() bool { return !proc.alive() },
		"trapped process pid=%d (pgid=%d) is still running", proc.PID, proc.PGID)
}

// Kill sends SIGKILL to exactly the trapped process and its process
// group, never matching by name or command line. Killing an already
// dead process is a no-op. Kill is intended for escalation scenarios;
// normal teardown is owned by the t.Cleanup registered at start.
func (proc *TrappedProcess) Kill() {
	proc.kill()
}

// cleanup is the t.Cleanup body: it kills the process (and group) even
// when assertions fail, so the test process never leaks children.
func (proc *TrappedProcess) cleanup() {
	proc.kill()
}
