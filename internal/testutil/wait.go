package testutil

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
)

// waitForConditionf polls cond every pollInterval until it holds or
// the timeout elapses, failing the test with the formatted message on
// timeout. The poll observes the condition directly; the interval is
// only a cadence, never a synchronization gate.
func waitForConditionf(t *testing.T, timeout time.Duration, cond func() bool, format string, args ...any) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf(format, args...)
		}

		time.Sleep(pollInterval)
	}
}

// WaitForReadyFile polls until the ready file at path exists, failing
// the test when it does not appear within timeout. Fixture processes
// touch the file after they finished setting up (for example after a
// trap was installed), so a test that signals them only after the file
// appears never signals an unprepared process and cannot pass
// vacuously. Use it for trap-less fixtures; trapped fixtures get the
// same guarantee built into StartTrappedProcess.
func WaitForReadyFile(t *testing.T, path string, timeout time.Duration) {
	t.Helper()

	deadline := time.Now().Add(timeout)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("ready file %s did not appear within %s", path, timeout)
		}

		time.Sleep(pollInterval)
	}
}

// storeEntryPID extracts the PID recorded for name. The PID store file
// is a top-level JSON map from name to entry; both the current object
// form ({"pid": N, "startTime": ...}) and the legacy plain-number form
// are accepted. A missing file or entry yields (0, false).
func storeEntryPID(path, name string) (int, bool, error) {
	//nolint:gosec // The store path is provided by the test.
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, false, nil
		}

		return 0, false, err
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(content, &raw); err != nil {
		return 0, false, err
	}

	entry, ok := raw[name]
	if !ok {
		return 0, false, nil
	}

	var pid int
	if err := json.Unmarshal(entry, &pid); err == nil {
		return pid, true, nil
	}

	var object struct {
		PID int `json:"pid"`
	}
	if err := json.Unmarshal(entry, &object); err != nil {
		return 0, false, err
	}

	return object.PID, true, nil
}

// WaitForStoreEntry polls the PID store at pidStorePath until the
// named entry is recorded, and returns its PID. It fails the test when
// the entry does not appear within the bounded timeout, so a test that
// waits for the store never signals or stops before the launch has
// recorded the process. The file is read directly (it never imports
// the launcher package), which is safe because the store persists
// atomically via a temp-file rename.
func WaitForStoreEntry(t *testing.T, pidStorePath, name string) int {
	t.Helper()

	var pid int
	waitForConditionf(t, 5*time.Second, func() bool {
		found, present, err := storeEntryPID(pidStorePath, name)
		if err != nil {
			t.Fatalf("parse PID store %s: %v", pidStorePath, err)
		}
		if present {
			pid = found
		}

		return present
	}, "the launch did not record %q in the PID store %s", name, pidStorePath)

	return pid
}

// AssertStoreEntryAbsent checks that the named entry is not tracked by
// the PID store at pidStorePath, failing the test when it is still
// present, so a store update is proven persisted. The check reads the
// persisted file directly, exactly once.
func AssertStoreEntryAbsent(t *testing.T, pidStorePath, name string) {
	t.Helper()

	_, ok, err := storeEntryPID(pidStorePath, name)
	if err != nil {
		t.Fatalf("parse PID store %s: %v", pidStorePath, err)
	}
	if ok {
		t.Errorf("the store update must be persisted: %q is still tracked", name)
	}
}
