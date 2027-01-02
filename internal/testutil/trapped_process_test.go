package testutil

import (
	"context"
	"errors"
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestStartTrappedProcess verifies the observable contract of
// StartTrappedProcess for a table of payload scripts: the handle is
// populated, the ready file exists before the call returns, the child
// runs in its own process group, and Kill plus WaitForGone tear it
// down completely.
func TestStartTrappedProcess_ReadyFileCreated(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		script string
	}{
		{
			name:   "plain sleeper",
			script: "sleep 60",
		},
		{
			name:   "group with background children",
			script: "sleep 60 & wait",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			proc := StartTrappedProcess(t, tc.script)

			if proc.PID <= 0 {
				t.Fatalf("expected a positive pid, got %d", proc.PID)
			}
			if proc.PGID != proc.PID {
				t.Errorf("expected the child to lead its own group (pgid=%d), got pgid=%d", proc.PID, proc.PGID)
			}
			if _, err := os.Stat(proc.ReadyFile); err != nil {
				t.Errorf("expected the ready file %s to exist, got: %v", proc.ReadyFile, err)
			}
			if !proc.Alive() {
				t.Error("expected the trapped process to be alive right after start")
			}

			proc.Kill()
			proc.WaitForGone(t)

			if proc.Alive() {
				t.Error("expected the trapped process to be gone after Kill")
			}
		})
	}
}

// TestTrappedProcess_IgnoresSIGTERM verifies the wrapper's trap: a
// SIGTERM delivered after the ready file exists never terminates the
// child, so termination tests observing survival after SIGTERM are
// deterministic.
func TestTrappedProcess_IgnoresSIGTERM(t *testing.T) {
	t.Parallel()

	proc := StartTrappedProcess(t, "sleep 60 & wait")

	if err := syscall.Kill(proc.PID, syscall.SIGTERM); err != nil {
		t.Fatalf("send SIGTERM to pid %d: %v", proc.PID, err)
	}

	if !proc.Alive() {
		t.Error("expected the trapped process to survive SIGTERM")
	}

	proc.Kill()
	proc.WaitForGone(t)
}

// TestTrappedProcess_KillScopedToPID verifies that a kill reaches
// exactly its own process and group — never any other test-owned
// process — and that killing an already-dead process is a safe no-op,
// because cleanup also kills.
func TestTrappedProcess_KillScopedToPID(t *testing.T) {
	t.Parallel()

	victim := StartTrappedProcess(t, "sleep 60 & wait")
	bystander := StartTrappedProcess(t, "sleep 60")

	victim.Kill()
	victim.WaitForGone(t)
	victim.Kill()

	if !bystander.Alive() {
		t.Error("expected the bystander process to be unaffected by the victim's kill")
	}

	bystander.Kill()
	bystander.WaitForGone(t)
}

// TestWaitForReadyMarker_Timeout verifies the readiness failure path:
// an expired deadline yields an error reporting the pid, the command,
// and the ready file path, with a static wrapped cause.
func TestStartTrappedProcess_TimeoutFails(t *testing.T) {
	t.Parallel()

	proc := &TrappedProcess{
		PID:       4242,
		PGID:      4242,
		ReadyFile: t.TempDir() + "/never-created",
		script:    "sh -c 'trap \"\" TERM; touch ready; sleep 60'",
	}

	err := waitForReadyMarker(proc, config{timeout: time.Nanosecond})
	if err == nil {
		t.Fatal("expected a timeout error, got nil")
	}
	if !errors.Is(err, errReadyFileTimeout) {
		t.Errorf("expected the static timeout cause, got: %v", err)
	}

	for _, want := range []string{"4242", "did not create its ready file", proc.ReadyFile, strconv.Quote(proc.script)} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("expected the error to mention %q, got: %v", want, err)
		}
	}
}

// TestWaitForReadyMarker_ContextCanceled verifies the context-bound
// readiness failure path: a canceled context aborts the wait even
// before the deadline, and the error wraps both a static cause and the
// context error.
func TestStartTrappedProcess_ContextCanceledFails(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	proc := &TrappedProcess{
		PID:       4242,
		PGID:      4242,
		ReadyFile: t.TempDir() + "/never-created",
		script:    "sh -c 'sleep 60'",
	}

	err := waitForReadyMarker(proc, config{timeout: 10 * time.Second, done: ctx.Done(), ctxErr: ctx.Err})
	if err == nil {
		t.Fatal("expected a context error, got nil")
	}
	if !errors.Is(err, errReadyFileCancelled) {
		t.Errorf("expected the static context cause, got: %v", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected the error to wrap the context cancellation, got: %v", err)
	}
}

// TestWaitForReadyMarker_Success verifies that an existing ready file
// returns immediately, without any sleep.
func TestWaitForReadyMarker_SuccessReturnsImmediately(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	ready := dir + "/ready"
	if err := os.WriteFile(ready, nil, 0o600); err != nil {
		t.Fatalf("create ready file: %v", err)
	}

	proc := &TrappedProcess{PID: 1, PGID: 1, ReadyFile: ready, script: "sh -c 'true'"}

	if err := waitForReadyMarker(proc, config{timeout: time.Second}); err != nil {
		t.Fatalf("expected the wait to succeed, got: %v", err)
	}
}
