//go:build windows

package launcher

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// TestIsLockContention verifies that only ERROR_LOCK_VIOLATION is
// classified as lock contention; every other failure is fatal and must
// degrade to unlocked mode (T067, FR-016, SC-008).
func TestIsLockContention(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{name: "lock violation", err: windows.ERROR_LOCK_VIOLATION, want: true},
		{name: "sharing violation", err: windows.ERROR_SHARING_VIOLATION, want: false},
		{name: "access denied", err: windows.ERROR_ACCESS_DENIED, want: false},
		{name: "invalid parameter", err: windows.ERROR_INVALID_PARAMETER, want: false},
		{name: "generic error", err: errors.New("boom"), want: false},
		{name: "nil", err: nil, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isLockContention(tt.err); got != tt.want {
				t.Fatalf("isLockContention(%v): got %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

// TestAcquireFileLock_RealContentionErrorIsClassified verifies that a
// second lock attempt on the same file from a different handle really
// produces ERROR_LOCK_VIOLATION, the error class acquireFileLock
// retries (T067).
func TestAcquireFileLock_RealContentionErrorIsClassified(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.lock")

	held, err := acquireFileLock(context.Background(), path)
	if err != nil {
		t.Fatalf("acquireFileLock: %v", err)
	}
	defer func() { _ = releaseFileLock(held) }()

	// A second handle to the same file: LockFileEx on the same byte
	// range must fail with a lock violation, not with any other error.
	file, err := lockTestFile(path)
	if err != nil {
		t.Fatalf("open second handle: %v", err)
	}
	defer func() { _ = file.Close() }()

	overlapped := new(windows.Overlapped)
	err = windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, overlapped)
	if err == nil {
		_ = windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, overlapped)
		t.Fatal("expected the second lock attempt to fail")
	}
	if !isLockContention(err) {
		t.Fatalf("expected a lock violation, got %v", err)
	}
}

// TestAcquireFileLock_ContendedRealLockAbortsOnCanceledContext
// verifies that a pending acquisition against a genuinely held lock
// aborts when the context is canceled (T067, SC-007).
func TestAcquireFileLock_ContendedRealLockAbortsOnCanceledContext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.lock")

	held, err := acquireFileLock(context.Background(), path)
	if err != nil {
		t.Fatalf("acquireFileLock: %v", err)
	}
	defer func() { _ = releaseFileLock(held) }()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	start := time.Now()
	file, err := acquireFileLock(ctx, path)
	if err == nil {
		_ = releaseFileLock(file)
		t.Fatal("expected the canceled acquisition to fail")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected a context error, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("canceled acquisition took %v, want <= 1s", elapsed)
	}
}

// TestAcquireFileLock_SucceedsAfterRelease verifies that the lock is
// released and can be taken again (T067).
func TestAcquireFileLock_SucceedsAfterRelease(t *testing.T) {
	path := filepath.Join(t.TempDir(), "store.lock")

	held, err := acquireFileLock(context.Background(), path)
	if err != nil {
		t.Fatalf("acquireFileLock: %v", err)
	}
	if err := releaseFileLock(held); err != nil {
		t.Fatalf("releaseFileLock: %v", err)
	}

	again, err := acquireFileLock(context.Background(), path)
	if err != nil {
		t.Fatalf("acquireFileLock after release: %v", err)
	}
	defer func() { _ = releaseFileLock(again) }()
}

// lockTestFile opens path read-write for the contention probe.
func lockTestFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
}
