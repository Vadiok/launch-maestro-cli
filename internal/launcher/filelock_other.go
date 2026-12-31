//go:build (!unix || aix || illumos) && !windows

package launcher

import (
	"context"
	"fmt"
	"os"
)

// acquireFileLock is not available on this platform, so the read-modify-write
// of the tracking file cannot be serialized with the other invocations of
// the tool. The error errFileLockUnavailable tells the caller to warn and to
// continue without the lock.
func acquireFileLock(_ context.Context, path string) (*os.File, error) {
	return nil, fmt.Errorf("%w: %s: the platform has no advisory file lock", errFileLockUnavailable, path)
}

// releaseFileLock closes the file that holds the lock. There is no lock to
// release on this platform.
func releaseFileLock(file *os.File) error {
	if file == nil {
		return nil
	}

	return file.Close()
}
