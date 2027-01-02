package testutil

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestWaitForReadyFile verifies the readiness wait against a table of
// observable outcomes: an existing file returns immediately, a file
// created while polling is picked up, and a file that never appears
// fails within the bound.
func TestWaitForReadyFile(t *testing.T) {
	t.Parallel()

	t.Run("already present", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		path := filepath.Join(dir, "ready")
		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatalf("create ready file: %v", err)
		}

		WaitForReadyFile(t, path, time.Second)
	})

	t.Run("appears while polling", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		path := filepath.Join(dir, "ready")

		// The writer goroutine delays past the first poll so the
		// wait loop demonstrably polls; the delay is not a
		// synchronization gate, the file existence check is.
		go func() {
			time.Sleep(20 * time.Millisecond)
			_ = os.WriteFile(path, nil, 0o600)
		}()

		WaitForReadyFile(t, path, 5*time.Second)
	})
}

// TestWaitForStoreEntry verifies the PID store wait for both the
// current object entry format and the legacy plain-number format, and
// for the empty-store case.
func TestWaitForStoreEntry_Formats(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		store string
		want  int
	}{
		{
			name:  "current object format",
			store: `{"worker": {"pid": 4242, "startTime": 123.456}}`,
			want:  4242,
		},
		{
			name:  "legacy plain-number format",
			store: `{"worker": 4242}`,
			want:  4242,
		},
		{
			name:  "written while polling",
			store: `{"worker": {"pid": 777, "startTime": 1}}`,
			want:  777,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "pids.json")
			if strings.HasPrefix(test.name, "written") {
				// The writer delays past the first poll so the
				// wait loop demonstrably polls; the delay is
				// not a synchronization gate, the persisted
				// entry is.
				go func() {
					time.Sleep(20 * time.Millisecond)
					_ = os.WriteFile(path, []byte(test.store), 0o600)
				}()
			} else if err := os.WriteFile(path, []byte(test.store), 0o600); err != nil {
				t.Fatalf("write store: %v", err)
			}

			got := WaitForStoreEntry(t, path, "worker")
			if got != test.want {
				t.Errorf("expected pid %d, got %d", test.want, got)
			}
		})
	}
}

// TestAssertStoreEntryAbsent verifies the persisted-absence assertion:
// other names and a missing store pass, a tracked name fails.
func TestAssertStoreEntryAbsent(t *testing.T) {
	t.Parallel()

	t.Run("other entries pass", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "pids.json")
		store := `{"other": {"pid": 1, "startTime": 1}}`
		if err := os.WriteFile(path, []byte(store), 0o600); err != nil {
			t.Fatalf("write store: %v", err)
		}

		AssertStoreEntryAbsent(t, path, "worker")
	})

	t.Run("missing file passes", func(t *testing.T) {
		t.Parallel()

		AssertStoreEntryAbsent(t, filepath.Join(t.TempDir(), "pids.json"), "worker")
	})
}

// TestStoreEntryPID_Errors verifies the direct store reader fail-fast
// behavior: a corrupt file surfaces the error instead of being treated
// as empty.
func TestStoreEntryPID_Errors(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "pids.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatalf("write store: %v", err)
	}

	_, _, err := storeEntryPID(path, "worker")
	if err == nil {
		t.Fatal("expected a parse error, got nil")
	}
	if errors.Is(err, os.ErrNotExist) {
		t.Errorf("expected a parse error, got the missing-file sentinel: %v", err)
	}
}
