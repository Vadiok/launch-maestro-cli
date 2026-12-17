package launcher

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// stopGracePeriod is how long stop waits for a process to exit after
// SIGTERM before escalating to SIGKILL.
const stopGracePeriod = 10 * time.Second

// maxStopConcurrency limits how many processes are stopped at the same time.
const maxStopConcurrency = 8

// errStopGraceExpired is returned when a process is still running after the
// stop grace period.
var errStopGraceExpired = errors.New("stop grace period expired")

// ErrCommandNotTracked is returned when stopping a command that has no
// tracked process. The CLI matches it to report the situation as a warning
// instead of an error.
var ErrCommandNotTracked = errors.New("command is not tracked: no running process")

// trackedProcess is a process tracked in the store.
type trackedProcess struct {
	// PID is the process ID of the tracked process.
	PID int `json:"pid"`
	// StartTime identifies the process instance, so a PID that was reused
	// by another process is not mistaken for the tracked one. It is zero
	// when the start time could not be determined.
	StartTime uint64 `json:"startTime,omitempty"`
}

// identityState is the result of comparing a tracked process with the
// process that currently owns its PID.
type identityState int

const (
	// identityTracked means the PID still belongs to the tracked process.
	identityTracked identityState = iota
	// identityGone means the tracked process no longer exists.
	identityGone
	// identityReused means the PID is owned by an unrelated process.
	identityReused
	// identityUnverifiable means the process exists, but its identity could
	// not be confirmed.
	identityUnverifiable
)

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
	log *slog.Logger
	mu  sync.Mutex
	// fileMu serializes the access to the store file, so that concurrent
	// saves cannot commit stale data and a load cannot discard entries that
	// were written in the meantime.
	fileMu sync.Mutex
	path   string
	data   map[string]trackedProcess
}

// NewPIDStore creates a PIDStore backed by the given file. The store is
// not populated until Load is called.
func NewPIDStore(path string, log *slog.Logger) *PIDStore {
	return &PIDStore{
		log:  log,
		path: path,
		data: make(map[string]trackedProcess),
	}
}

// Load reads the persisted PIDs from the store file. A missing or empty
// file is not an error and results in an empty store.
func (s *PIDStore) Load() error {
	s.fileMu.Lock()
	defer s.fileMu.Unlock()

	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			s.setData(make(map[string]trackedProcess))

			return nil
		}

		return fmt.Errorf("read pid store %s: %w", s.path, err)
	}
	if len(data) == 0 {
		s.setData(make(map[string]trackedProcess))

		return nil
	}

	parsed, err := parseStore(data)
	if err != nil {
		return fmt.Errorf("parse pid store %s: %w", s.path, err)
	}

	// A file that cannot be used carries no tracking data of its own, so it
	// must not cost the store the processes it already knows.
	if parsed.unusable || len(parsed.dropped) > 0 {
		s.mergeData(parsed.entries)
	} else {
		s.setData(parsed.entries)
	}

	switch {
	case parsed.unusable:
		s.log.Warn("pid store is not usable, the previous tracking data could not be used", "path", s.path)
	case len(parsed.dropped) > 0:
		s.log.Warn("pid store is not fully usable, the previous tracking data could not be used",
			"path", s.path, "dropped", strings.Join(parsed.dropped, ", "))
	}

	return nil
}

// parsedStore is the decoded content of a store file.
type parsedStore struct {
	// entries are the tracked processes of the file.
	entries map[string]trackedProcess
	// dropped names the entries whose value is null. They carry no process
	// identity, so they are dropped when the file is loaded.
	dropped []string
	// unusable reports that the whole file contains the JSON value null.
	unusable bool
}

// parseStore parses the store file. Both the current format, a map of
// command name to process details, and the legacy format, a map of command
// name to PID, are supported. A file that holds the JSON value null is
// reported as unusable, and an entry whose value is null is dropped.
func parseStore(data []byte) (parsedStore, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return parsedStore{}, fmt.Errorf("unsupported pid store format: %w", err)
	}
	if raw == nil {
		// The file holds the JSON value null, which carries no tracking
		// data at all.
		return parsedStore{entries: make(map[string]trackedProcess), unusable: true}, nil
	}

	entries := make(map[string]trackedProcess, len(raw))
	dropped := make([]string, 0, len(raw))
	for name, value := range raw {
		if isJSONNull(value) {
			dropped = append(dropped, name)

			continue
		}

		var current trackedProcess
		if err := json.Unmarshal(value, &current); err == nil {
			entries[name] = current

			continue
		}

		var legacy int
		if err := json.Unmarshal(value, &legacy); err != nil {
			return parsedStore{}, fmt.Errorf("unsupported pid store format: %w", err)
		}
		entries[name] = trackedProcess{PID: legacy}
	}
	sort.Strings(dropped)

	return parsedStore{entries: entries, dropped: dropped}, nil
}

// isJSONNull reports whether the raw JSON value is the JSON value null.
func isJSONNull(value json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(value), []byte("null"))
}

// setData replaces the tracked processes.
func (s *PIDStore) setData(data map[string]trackedProcess) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = data
}

// mergeData adds the given tracked processes to the store and keeps the
// entries it already knows. It is used when the tracking file cannot be
// used, so that the processes that are already tracked are not lost.
func (s *PIDStore) mergeData(data map[string]trackedProcess) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for name, entry := range data {
		s.data[name] = entry
	}
}

// Put records the pid of the process launched under name and persists it.
// The start time of the process is recorded as well, so that a PID reused
// by an unrelated process is not terminated later on.
func (s *PIDStore) Put(name string, pid int) {
	entry := trackedProcess{PID: pid}
	if startTime, ok := processStartTime(pid); ok {
		entry.StartTime = startTime
	}

	s.mu.Lock()
	s.data[name] = entry
	s.mu.Unlock()

	if err := s.save(); err != nil {
		s.log.Warn("failed to persist pid store", "path", s.path, "error", err)
	}
}

// Get returns the pid tracked under name, if any.
func (s *PIDStore) Get(name string) (int, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, ok := s.data[name]

	return entry.PID, ok
}

// Delete removes name from the store and persists the change. A failure to
// persist the change is logged, because the caller cannot handle it.
func (s *PIDStore) Delete(name string) {
	if err := s.remove(name); err != nil {
		s.log.Warn("failed to persist pid store", "path", s.path, "error", err)
	}
}

// All returns a copy of all tracked PIDs.
func (s *PIDStore) All() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()

	result := make(map[string]int, len(s.data))
	for k, v := range s.data {
		result[k] = v.PID
	}

	return result
}

// Running returns the tracked processes that are still running, keyed by
// command name. A process whose PID was reused by an unrelated process is
// not reported as running.
func (s *PIDStore) Running() map[string]int {
	s.mu.Lock()
	entries := make(map[string]trackedProcess, len(s.data))
	for name, entry := range s.data {
		entries[name] = entry
	}
	s.mu.Unlock()

	running := make(map[string]int)
	for name, entry := range entries {
		if checkIdentity(entry) == identityTracked {
			running[name] = entry.PID
		}
	}

	return running
}

// IsRunning reports whether the process tracked under name is still running.
func (s *PIDStore) IsRunning(name string) bool {
	s.mu.Lock()
	entry, ok := s.data[name]
	s.mu.Unlock()
	if !ok {
		return false
	}

	return checkIdentity(entry) == identityTracked
}

// checkIdentity compares the tracked process with the process that currently
// owns its PID. It reports whether the tracked process is still the owner of
// the PID, whether it is gone, whether the PID was reused by an unrelated
// process, or whether the identity could not be confirmed.
func checkIdentity(entry trackedProcess) identityState {
	if entry.PID <= 0 {
		return identityGone
	}

	if entry.StartTime == 0 {
		// The start time was not recorded, so only the liveness of the PID
		// can be checked.
		if IsProcessRunning(entry.PID) {
			return identityTracked
		}

		return identityGone
	}

	startTime, ok := processStartTime(entry.PID)
	if !ok {
		if IsProcessRunning(entry.PID) {
			return identityUnverifiable
		}

		return identityGone
	}
	if startTime != entry.StartTime {
		return identityReused
	}

	return identityTracked
}

// save writes the store atomically to its file. The whole write is
// serialized, so that concurrent saves cannot commit stale data.
func (s *PIDStore) save() error {
	s.fileMu.Lock()
	defer s.fileMu.Unlock()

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

// Stop stops the process tracked under name: it sends SIGTERM to the process
// group, waits for the process to exit within the grace period, and escalates
// to SIGKILL otherwise. The entry is removed from the store once the process
// is gone. A PID that is owned by an unrelated process is never signaled.
func (s *PIDStore) Stop(ctx context.Context, name string) error {
	s.mu.Lock()
	entry, ok := s.data[name]
	s.mu.Unlock()
	if !ok {
		return fmt.Errorf("command %q: %w", name, ErrCommandNotTracked)
	}

	if s.stopUntracked(entry, name) {
		return nil
	}

	if err := terminateProcess(entry.PID); err != nil {
		if errors.Is(err, os.ErrProcessDone) {
			_ = s.remove(name)
			s.log.Info("process already stopped", "name", name, "pid", entry.PID)

			return nil
		}

		return fmt.Errorf("stop command %q (pid %d): %w", name, entry.PID, err)
	}

	if err := s.waitForStop(ctx, entry, name); err != nil {
		return err
	}

	if err := s.remove(name); err != nil {
		return err
	}
	s.log.Info("process stopped", "name", name, "pid", entry.PID)

	return nil
}

// waitForStop waits for the terminated process to exit and escalates to
// SIGKILL when it does not stop within the grace period.
func (s *PIDStore) waitForStop(ctx context.Context, entry trackedProcess, name string) error {
	if err := s.waitUntilExit(ctx, entry.PID, stopGracePeriod); err != nil {
		if !errors.Is(err, errStopGraceExpired) {
			return err
		}

		// Grace period expired: force kill the process group.
		if err := forceKillProcess(entry.PID); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return fmt.Errorf("kill command %q (pid %d): %w", name, entry.PID, err)
		}
		if err := s.waitUntilExit(ctx, entry.PID, stopGracePeriod); err != nil {
			return fmt.Errorf("command %q (pid %d) did not stop: %w", name, entry.PID, err)
		}
	}

	return nil
}

// stopUntracked removes the entry of a process that is not running anymore
// and reports whether the stop is finished. A process that cannot be
// identified is never signaled, so an unrelated process is not terminated.
func (s *PIDStore) stopUntracked(entry trackedProcess, name string) bool {
	switch checkIdentity(entry) {
	case identityReused:
		// The PID was reused by an unrelated process: signaling it would
		// terminate a process that was never launched by launch-maestro.
		_ = s.remove(name)
		s.log.Warn("pid reused by another process, leaving it untouched", "name", name, "pid", entry.PID)

		return true
	case identityUnverifiable:
		_ = s.remove(name)
		s.log.Warn("cannot verify the process identity, leaving it untouched", "name", name, "pid", entry.PID)

		return true
	case identityGone:
		_ = s.remove(name)
		s.log.Info("process already stopped", "name", name, "pid", entry.PID)

		return true
	case identityTracked:
	}

	return false
}

// StopAll stops all tracked processes and returns all errors combined. The
// processes are stopped in parallel, so the total wait is bounded by the
// stop grace period instead of growing with the number of processes.
func (s *PIDStore) StopAll(ctx context.Context) error {
	s.mu.Lock()
	names := make([]string, 0, len(s.data))
	for name := range s.data {
		names = append(names, name)
	}
	s.mu.Unlock()

	sort.Strings(names)

	return s.stopAll(ctx, names)
}

// stopAll stops the given processes in parallel and returns all errors
// combined. At most maxStopConcurrency processes are stopped at the same
// time.
func (s *PIDStore) stopAll(ctx context.Context, names []string) error {
	var waitGroup sync.WaitGroup
	errCh := make(chan error, len(names))
	semaphore := make(chan struct{}, maxStopConcurrency)

	for _, name := range names {
		waitGroup.Add(1)
		go func(name string) {
			defer waitGroup.Done()

			semaphore <- struct{}{}
			defer func() { <-semaphore }()

			if err := s.Stop(ctx, name); err != nil {
				errCh <- fmt.Errorf("stop %q: %w", name, err)
			}
		}(name)
	}

	waitGroup.Wait()
	close(errCh)

	var errs []error
	for err := range errCh {
		errs = append(errs, err)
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
