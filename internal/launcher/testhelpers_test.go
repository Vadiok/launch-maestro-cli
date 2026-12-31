package launcher

import (
	"bytes"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

// testStopGrace is the short stop grace period used by the shared test
// helpers, so stop escalation tests do not wait for the default ten
// seconds.
const testStopGrace = 500 * time.Millisecond

// processGroupTerminatingCommand is the command used by the tests that
// exercise stop escalation: the shell ignores SIGTERM, and the background
// sleep keeps the process group alive, so the group can only be
// terminated by SIGKILL after the grace period.
const processGroupTerminatingCommand = "sh -c 'trap \"\" TERM; sleep 60 & wait'"

// newCapturedLogger returns a slog.Logger that writes every record to a
// new buffer, and returns that buffer so tests can assert on the
// captured output.
func newCapturedLogger() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer

	return slog.New(slog.NewTextHandler(&buf, nil)), &buf
}

// newShortGracePIDStore creates a PIDStore in a temp directory with a
// short stop grace period, for tests that exercise stop escalation.
func newShortGracePIDStore(t *testing.T) *PIDStore {
	t.Helper()

	logger, _ := newCapturedLogger()
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger, WithStopGracePeriod(testStopGrace))

	return store
}

// waitForProcessGone polls until the process with pid is gone, and fails
// the test when the process is still running after the timeout.
func waitForProcessGone(t *testing.T, pid int) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for IsProcessRunning(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("process %d is still running", pid)
		}

		time.Sleep(10 * time.Millisecond)
	}
}

// waitForGroupGone polls until no process of the process group led by
// pgid remains, and fails the test when the group is still alive after
// the timeout.
func waitForGroupGone(t *testing.T, pgid int) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for processGroupAlive(pgid) {
		if time.Now().After(deadline) {
			t.Fatalf("process group %d is still alive", pgid)
		}

		time.Sleep(10 * time.Millisecond)
	}
}

// waitForReadyFile polls until the ready file exists, and fails the test
// when it does not appear within the timeout. Fixture processes touch the
// ready file after they finished setting up (for example after a trap was
// installed), so a test that signals them only after the file appears
// never signals an unprepared process and cannot pass vacuously.
func waitForReadyFile(t *testing.T, path string) {
	t.Helper()

	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("ready file %s did not appear", path)
		}

		time.Sleep(10 * time.Millisecond)
	}
}

// waitForStoreEntry polls the PID store at path until the named entry is
// recorded, and returns its PID. It fails the test when the entry does
// not appear within the timeout, so a test that waits for the store
// never signals or stops before the launch has recorded the process.
func waitForStoreEntry(t *testing.T, path, name string) int {
	t.Helper()

	observer := NewPIDStore(path, logger.New())
	deadline := time.Now().Add(5 * time.Second)
	for {
		if err := observer.Load(); err != nil {
			t.Fatalf("reload store: %v", err)
		}
		if pid, ok := observer.Get(name); ok {
			return pid
		}
		if time.Now().After(deadline) {
			t.Fatalf("the launch did not record %q", name)
		}

		time.Sleep(10 * time.Millisecond)
	}
}

// waitForLaunchStart waits until the started signal fires, and fails the
// test when the launch returns first or does not start within the timeout.
func waitForLaunchStart(t *testing.T, started <-chan struct{}, done <-chan error, desc string) {
	t.Helper()

	select {
	case <-started:
	case err := <-done:
		t.Fatalf("the launch failed before it held the guard: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not start the attached command", desc)
	}
}

// waitLaunchReturns waits for the launch to return, and fails the test on
// timeout.
func waitLaunchReturns(t *testing.T, done <-chan error, desc string) {
	t.Helper()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s did not return", desc)
	}
}

// killTestProcess terminates the process with the given PID as a test
// cleanup backstop; a process that is already gone is fine.
func killTestProcess(pid int) {
	if pid == 0 {
		return
	}
	if proc, err := os.FindProcess(pid); err == nil {
		_ = proc.Kill()
	}
}

// readFileOrFail reads the file at path and fails the test on error.
func readFileOrFail(t *testing.T, path, what string) []byte {
	t.Helper()

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", what, err)
	}

	return content
}

// assertStoreEntryAbsent reloads the store at path and fails the test when
// the named entry is still tracked, so a store update is proven persisted.
func assertStoreEntryAbsent(t *testing.T, path, name string) {
	t.Helper()

	reloaded := NewPIDStore(path, logger.New())
	if err := reloaded.Load(); err != nil {
		t.Fatalf("reload store: %v", err)
	}
	if _, ok := reloaded.Get(name); ok {
		t.Errorf("the store update must be persisted: %q is still tracked", name)
	}
}

// TestTestHelpers_ShortGraceStore verifies the short stop grace helper.
func TestShortStopGraceHelperStore(t *testing.T) {
	store := newShortGracePIDStore(t)

	if store.stopGrace != testStopGrace {
		t.Errorf("expected the short stop grace %v, got %v", testStopGrace, store.stopGrace)
	}
	if store.log == nil {
		t.Error("expected the store logger to be captured")
	}
}

// TestTestHelpers_WaitForGoneIdentifiers verifies the wait helpers with
// identifiers that do not exist.
func TestWaitHelpersWithNonexistentIdentifiers(t *testing.T) {
	waitForProcessGone(t, 0)
	waitForGroupGone(t, 0)
}

// TestTestHelpers_ProcessGroupTerminatingCommand verifies the fixture
// command that ignores SIGTERM.
func TestProcessGroupTerminatingCommandConstant(t *testing.T) {
	want := "sh -c 'trap \"\" TERM; sleep 60 & wait'"
	if processGroupTerminatingCommand != want {
		t.Errorf("unexpected fixture command %q, want %q", processGroupTerminatingCommand, want)
	}
}
