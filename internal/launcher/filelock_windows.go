//go:build windows

package launcher

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// acquireFileLock takes the exclusive lock on the first byte of the file at
// path and returns the open file that holds it. The caller releases the lock
// with releaseFileLock.
//
// A file system that does not support the lock reports the error
// errFileLockUnavailable, so that the caller can warn and continue without
// the lock.
func acquireFileLock(path string) (*os.File, error) {
	//nolint:gosec // The lock file path is derived from the pid store path provided by the user.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock file %s: %w", path, err)
	}

	overlapped := new(windows.Overlapped)
	if err := windows.LockFileEx(windows.Handle(file.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 1, 0, overlapped); err != nil {
		_ = file.Close()

		return nil, fmt.Errorf("%w: %s: %w", errFileLockUnavailable, path, err)
	}

	return file, nil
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
