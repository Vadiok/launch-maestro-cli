//go:build unix && !aix && !illumos

package launcher

import (
	"context"
	"errors"
	"fmt"
	"os"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// lockPollInterval is how long acquireFileLock waits between two attempts
// to take the advisory lock before re-checking the context.
const lockPollInterval = 20 * time.Millisecond

// acquireFileLock takes the exclusive advisory lock on the file at path and
// returns the open file that holds it. The caller releases the lock with
// releaseFileLock.
//
// The lock is polled non-blocking (LOCK_EX|LOCK_NB), so acquisition is
// cancellable through ctx: a pending acquisition aborts when ctx is done.
// A file system that does not support the lock reports the error
// errFileLockUnavailable, so that the caller can warn and continue without
// the lock.
func acquireFileLock(ctx context.Context, path string) (*os.File, error) {
	//nolint:gosec // The lock file path is derived from the pid store path provided by the user.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock file %s: %w", path, err)
	}

	for {
		err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			return file, nil
		}
		if !isLockBusy(err) {
			_ = file.Close()

			return nil, fmt.Errorf("%w: %s: %w", errFileLockUnavailable, path, err)
		}

		select {
		case <-ctx.Done():
			_ = file.Close()

			return nil, fmt.Errorf("acquire file lock %s: %w", path, ctx.Err())
		case <-time.After(lockPollInterval):
		}
	}
}

// isLockBusy reports whether err is a contention or interruption error,
// meaning the lock is held by another process and the caller should wait.
func isLockBusy(err error) bool {
	return errors.Is(err, syscall.EWOULDBLOCK) ||
		errors.Is(err, syscall.EAGAIN) ||
		errors.Is(err, syscall.EINTR)
}

// releaseFileLock releases the advisory lock and closes the file.
func releaseFileLock(file *os.File) error {
	defer func() { _ = file.Close() }()

	if err := unix.Flock(int(file.Fd()), unix.LOCK_UN); err != nil {
		return fmt.Errorf("unlock file: %w", err)
	}

	return nil
}
