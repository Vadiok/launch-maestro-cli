//go:build windows

package launcher

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// lockPollInterval is how long acquireFileLock waits between two attempts
// to take the lock before re-checking the context.
const lockPollInterval = 20 * time.Millisecond

// isLockContention reports whether err is a lock-contention failure:
// only then does acquireFileLock retry the acquisition. Any other
// LockFileEx failure is fatal for the lock and must degrade the store
// to unlocked mode instead of spinning forever.
func isLockContention(err error) bool {
	return errors.Is(err, windows.ERROR_LOCK_VIOLATION)
}

// acquireFileLock takes the exclusive lock on the first byte of the file at
// path and returns the open file that holds it. The caller releases the
// lock with releaseFileLock.
//
// The lock is polled with LockFileEx and LOCKFILE_FAIL_IMMEDIATELY, so
// acquisition is cancellable through ctx: a pending acquisition aborts
// when ctx is done. Only lock-contention errors (ERROR_LOCK_VIOLATION)
// are retried; any other LockFileEx failure closes the file and returns
// an error wrapping errFileLockUnavailable so callers apply the same
// degrade-and-proceed policy.
func acquireFileLock(ctx context.Context, path string) (*os.File, error) {
	//nolint:gosec // The lock file path is derived from the pid store path provided by the user.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock file %s: %w", path, err)
	}

	overlapped := new(windows.Overlapped)
	for {
		err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, overlapped)
		if err == nil {
			return file, nil
		}

		if !isLockContention(err) {
			_ = file.Close()

			return nil, fmt.Errorf("acquire file lock %s: %w: %w", path, errFileLockUnavailable, err)
		}

		select {
		case <-ctx.Done():
			_ = file.Close()

			return nil, fmt.Errorf("acquire file lock %s: %w", path, ctx.Err())
		case <-time.After(lockPollInterval):
		}
	}
}

// releaseFileLock releases the lock and closes the file.
func releaseFileLock(file *os.File) error {
	defer func() { _ = file.Close() }()

	overlapped := new(windows.Overlapped)
	if err := windows.UnlockFileEx(windows.Handle(file.Fd()), 0, 1, 0, overlapped); err != nil {
		return fmt.Errorf("unlock file: %w", err)
	}

	return nil
}
