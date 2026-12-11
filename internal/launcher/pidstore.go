package launcher

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"syscall"
	"time"
)

// stopGracePeriod is how long stop waits for a process to exit after
// SIGTERM before escalating to SIGKILL.
const stopGracePeriod = 10 * time.Second

// errStopGraceExpired is returned when a process is still running after the
// stop grace period.
var errStopGraceExpired = errors.New("stop grace period expired")

// errCommandNotTracked is returned when stopping a command that has no
// tracked process.
var errCommandNotTracked = errors.New("command is not tracked: no running process")

// IsProcessRunning reports whether the process with pid exists and is not a
// zombie. A pid less than or equal to zero is not running. A process owned
// by another user counts as running.
func IsProcessRunning(pid int) bool {
	if pid <= 0 {
		return false
	}

	return !processGone(pid)
}

// PIDStore persists PIDs of detached processes so they can be stopped after
// the CLI has exited. PIDs are keyed by command name.
type PIDStore struct {
	log  *slog.Logger
	mu   sync.Mutex
	path string
	data map[string]int
}

// NewPIDStore creates a PIDStore backed by the given file. The store is
// not populated until Load is called.
func NewPIDStore(path string, log *slog.Logger) *PIDStore {
	return &PIDStore{
		log:  log,
		path: path,
		data: make(map[string]int),
	}
}

// Load reads the persisted PIDs from the store file. A missing or empty
// file is not an error and results in an empty store.
func (s *PIDStore) Load() error {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.data = make(map[string]int)

			return nil
		}

		return fmt.Errorf("read pid store %s: %w", s.path, err)
	}
	if len(data) == 0 {
		s.data = make(map[string]int)

		return nil
	}

	var dataMap map[string]int
	if err := json.Unmarshal(data, &dataMap); err != nil {
		return fmt.Errorf("parse pid store %s: %w", s.path, err)
	}
	s.data = dataMap

	return nil
}

// Put records the pid of the process launched under name and persists it.
func (s *PIDStore) Put(name string, pid int) {
	s.mu.Lock()
	s.data[name] = pid
	s.mu.Unlock()

	if err := s.save(); err != nil {
		s.log.Warn("failed to persist pid store", "path", s.path, "error", err)
	}
}

// Get returns the pid tracked under name, if any.
func (s *PIDStore) Get(name string) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	pid, ok := s.data[name]

	return pid, ok
}

// Delete removes name from the store and persists the change.
func (s *PIDStore) Delete(name string) {
	s.mu.Lock()
	delete(s.data, name)
	s.mu.Unlock()

	_ = s.save()
}

// All returns a copy of all tracked PIDs.
func (s *PIDStore) All() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()

	result := make(map[string]int, len(s.data))
	for k, v := range s.data {
		result[k] = v
	}

	return result
}

// save writes the store atomically to its file.
func (s *PIDStore) save() error {
	s.mu.Lock()
	data, err := json.Marshal(s.data)
	s.mu.Unlock()
	if err != nil {
		return fmt.Errorf("marshal pid store: %w", err)
	}

	dir := filepath.Dir(s.path)
	tmp, err := os.CreateTemp(dir, ".pids-*.json")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)

		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)

		return err
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		_ = os.Remove(tmpName)

		return err
	}

	return nil
}

// remove deletes name from the store and persists the change.
func (s *PIDStore) remove(name string) error {
	s.mu.Lock()
	delete(s.data, name)
	s.mu.Unlock()

	return s.save()
}

// Stop stops the process tracked under name: it sends SIGTERM, waits for
// the process to exit within the grace period, and escalates to SIGKILL
// otherwise. The entry is removed from the store once the process is gone.
func (s *PIDStore) Stop(ctx context.Context, name string) error {
	s.mu.Lock()
	pid, ok := s.data[name]
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("command %q: %w", name, errCommandNotTracked)
	}

	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		if errors.Is(err, syscall.ESRCH) {
			_ = s.remove(name)
			s.log.Info("process already stopped", "name", name, "pid", pid)

			return nil
		}

		return fmt.Errorf("stop command %q (pid %d): %w", name, pid, err)
	}

	if err := s.waitUntilExit(ctx, pid, stopGracePeriod); err != nil {
		if !errors.Is(err, errStopGraceExpired) {
			return err
		}

		// Grace period expired: force kill the process.
		if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			return fmt.Errorf("kill command %q (pid %d): %w", name, pid, err)
		}
		if err := s.waitUntilExit(ctx, pid, stopGracePeriod); err != nil {
			return fmt.Errorf("command %q (pid %d) did not stop: %w", name, pid, err)
		}
	}

	if err := s.remove(name); err != nil {
		return err
	}
	s.log.Info("process stopped", "name", name, "pid", pid)

	return nil
}

// StopAll stops all tracked processes and returns all errors combined.
func (s *PIDStore) StopAll(ctx context.Context) error {
	s.mu.Lock()
	names := make([]string, 0, len(s.data))
	for name := range s.data {
		names = append(names, name)
	}
	s.mu.Unlock()

	sort.Strings(names)

	var errs []error
	for _, name := range names {
		if err := s.Stop(ctx, name); err != nil {
			errs = append(errs, fmt.Errorf("stop %q: %w", name, err))
		}
	}

	return errors.Join(errs...)
}

// waitUntilExit waits for the process with pid to exit, returning nil once
// it is gone. It returns errStopGraceExpired if the process is still
// running after grace, or ctx.Err() if the context is canceled first.
func (s *PIDStore) waitUntilExit(ctx context.Context, pid int, grace time.Duration) error {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	timer := time.NewTimer(grace)
	defer timer.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			return errStopGraceExpired
		case <-tick.C:
			if processGone(pid) {
				return nil
			}
		}
	}
}
