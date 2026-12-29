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

// defaultStopGracePeriod is how long stop waits for a process to exit after
// SIGTERM before escalating to SIGKILL.
const defaultStopGracePeriod = 10 * time.Second

// maxStopConcurrency limits how many processes are stopped at the same time.
const maxStopConcurrency = 8

// errStopGraceExpired is returned when a process is still running after the
// stop grace period.
var errStopGraceExpired = errors.New("stop grace period expired")

// errGroupIdentityUnverified is returned when the identity of a process
// cannot be re-confirmed right before a raw group signal is sent, so the
// group signal is withheld.
var errGroupIdentityUnverified = errors.New("process identity could not be re-confirmed, group signal withheld")

// errGroupIdentityReused is returned when the PID is owned by another
// process than the tracked one, so the group signal is withheld.
var errGroupIdentityReused = errors.New("process identifier was reused by another process, group signal withheld")

// ErrCommandNotTracked is returned when stopping a command that has no
// tracked process. The CLI matches it to report the situation as a warning
// instead of an error.
var ErrCommandNotTracked = errors.New("command is not tracked: no running process")

// errFileLockUnavailable is returned when the lock file of the tracking file
// cannot be locked. The run continues without the lock, and the operator is
// warned that concurrent invocations may lose entries.
var errFileLockUnavailable = errors.New("the tracking file cannot be locked")

// StopOptions carries the explicit choices of the operator for a stop.
type StopOptions struct {
	// AllowUnverified stops the process even when its identity could not be
	// confirmed. The default is false: a process that cannot be identified
	// is never signaled.
	AllowUnverified bool
}

// StopResult is the outcome of a stop request.
type StopResult int

const (
	// StopResultStopped means the process was signaled and is gone.
	StopResultStopped StopResult = iota
	// StopResultGone means the process was not running anymore, so nothing
	// was signaled.
	StopResultGone
	// StopResultLeftUntouched means the process was left alone: its identity
	// could not be verified and the override was not used, or its identifier
	// was reused by an unrelated process. The command is reported as not
	// stopped.
	StopResultLeftUntouched
)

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
	// lockPath is the file that carries the advisory lock between the
	// invocations of the tool. It is a separate file, because the tracking
	// file is replaced by a rename and a lock on it would belong to the
	// file that was replaced.
	lockPath string
	data     map[string]trackedProcess
	// launchLockMu serializes Lock/Unlock calls so concurrent goroutines
	// in the same process do not race on the launch lock file.
	launchLockMu sync.Mutex
	// launchLockFile holds the advisory lock file for cross-process launch
	// serialization. It reuses the same lock file as update() (s.lockPath)
	// so that a single inter-process lock protects both the launch check and
	// the read-modify-write cycles (BUG-05, T072). launchLockHeld records
	// whether Lock() currently holds the lock, so that update() can skip
	// re-acquiring it and avoid a self-deadlock.
	launchLockFile *os.File
	launchLockHeld bool
	// stopGrace is how long stop waits for a process to exit after SIGTERM
	// before escalating to SIGKILL.
	stopGrace time.Duration
	// recheckStartTime re-reads the start time of a process before a raw
	// process-group signal, so a reused PID is never signaled.
	recheckStartTime func(pid int) (uint64, bool)
}

// PIDStoreOption configures a PIDStore.
type PIDStoreOption func(*PIDStore)

// WithStopGracePeriod sets how long stop waits for a process to exit after
// SIGTERM before escalating to SIGKILL.
func WithStopGracePeriod(grace time.Duration) PIDStoreOption {
	return func(s *PIDStore) {
		s.stopGrace = grace
	}
}

// WithStartTimeRecheck sets the function used to re-read the start time of a
// process before a raw process-group signal. Tests use it to simulate a PID
// being taken over by another process between the identity check and the
// signal.
func WithStartTimeRecheck(recheck func(pid int) (uint64, bool)) PIDStoreOption {
	return func(s *PIDStore) {
		s.recheckStartTime = recheck
	}
}

// NewPIDStore creates a PIDStore backed by the given file. The store is
// not populated until Load is called.
func NewPIDStore(path string, log *slog.Logger, opts ...PIDStoreOption) *PIDStore {
	store := &PIDStore{
		log:              log,
		path:             path,
		lockPath:         path + ".lock",
		data:             make(map[string]trackedProcess),
		stopGrace:        defaultStopGracePeriod,
		recheckStartTime: processStartTime,
	}
	for _, opt := range opts {
		opt(store)
	}

	return store
}

// Lock acquires an advisory lock on the store's lock file (the same lock
// used by update()), serializing launch checks across processes. Reusing the
// same lock file as update() means a single inter-process lock protects both
// the check-then-launch and the read-modify-write cycles (BUG-05, T072).
// The caller must call Unlock when done. While Lock is held, update() skips
// re-acquiring the lock to avoid a self-deadlock.
func (s *PIDStore) Lock() error {
	s.launchLockMu.Lock()
	defer s.launchLockMu.Unlock()

	if s.launchLockFile == nil {
		f, lockErr := acquireFileLock(s.lockPath)
		if lockErr != nil {
			return fmt.Errorf("acquire launch lock: %w", lockErr)
		}
		s.launchLockFile = f
	}
	s.launchLockHeld = true

	return nil
}

// Unlock releases the launch lock acquired by Lock.
func (s *PIDStore) Unlock() error {
	s.launchLockMu.Lock()
	defer s.launchLockMu.Unlock()

	if s.launchLockFile != nil {
		if err := releaseFileLock(s.launchLockFile); err != nil {
			s.launchLockFile = nil
			s.launchLockHeld = false

			return fmt.Errorf("release launch lock: %w", err)
		}
		s.launchLockFile = nil
	}
	s.launchLockHeld = false

	return nil
}

// Load reads the persisted PIDs from the store file. A missing or empty
// file is not an error and results in an empty store.
func (s *PIDStore) Load() error {
	s.fileMu.Lock()
	defer s.fileMu.Unlock()

	parsed, err := readStore(s.path)
	if err != nil {
		return err
	}

	// A file that cannot be used carries no tracking data of its own, so it
	// must not cost the store the processes it already knows.
	switch {
	case parsed.entries == nil && !parsed.unusable:
		s.setData(make(map[string]trackedProcess))
	case parsed.unusable || len(parsed.dropped) > 0:
		s.mergeData(parsed.entries)
	default:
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

// readStore reads the tracking file and decodes it. A missing or an empty
// file is not an error and yields an empty result. A file that cannot be
// parsed is an error, and the file is left untouched, so that the processes
// it tracks are not orphaned.
func readStore(path string) (parsedStore, error) {
	//nolint:gosec // The pid store path is provided by the user.
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return parsedStore{}, nil
		}

		return parsedStore{}, fmt.Errorf("read pid store %s: %w", path, err)
	}
	if len(data) == 0 {
		return parsedStore{}, nil
	}

	parsed, err := parseStore(data)
	if err != nil {
		return parsedStore{}, fmt.Errorf("parse pid store %s: %w", path, err)
	}

	return parsed, nil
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

	err := s.update(func(data map[string]trackedProcess) {
		data[name] = entry
	})
	if err != nil {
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
	// Get the current entry to use as the snapshot for the conditional delete
	s.mu.Lock()
	entry, ok := s.data[name]
	s.mu.Unlock()

	if !ok {
		return
	}

	removed, err := s.remove(name, entry)
	if err != nil {
		s.log.Warn("failed to persist pid store", "path", s.path, "error", err)
	} else if !removed {
		s.log.Info("the entry was replaced by another invocation, keeping the new entry",
			"name", name, "pid", entry.PID)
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
		if identityStateOf(entry) == identityTracked {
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

	return identityStateOf(entry) == identityTracked
}

// confirmIdentity compares the tracked process with the process that
// currently owns its PID and pins the instance of that process, so that the
// signal cannot reach a process that took over the identifier.
//
// The start time is compared before and after the instance is pinned: a
// process that took over the identifier in between has a different start
// time, so the identity is reported as reused and the handle is released.
//
// The returned handle must be released by the caller.
func confirmIdentity(entry trackedProcess) (identityState, processHandle) {
	if entry.PID <= 0 {
		return identityGone, processHandle{}
	}

	if entry.StartTime == 0 {
		// The start time was not recorded, so only the liveness of the PID
		// can be checked. The identity of the process cannot be confirmed,
		// and a PID that was taken over by an unrelated process must never
		// be signaled.
		if IsProcessRunning(entry.PID) {
			return identityUnverifiable, processHandle{}
		}

		return identityGone, processHandle{}
	}

	startTime, ok := processStartTime(entry.PID)
	if !ok {
		if IsProcessRunning(entry.PID) {
			return identityUnverifiable, processHandle{}
		}

		return identityGone, processHandle{}
	}
	if startTime != entry.StartTime {
		return identityReused, processHandle{}
	}

	handle := openProcessHandle(entry.PID)
	if !handle.ok {
		// The platform cannot pin the instance, so the comparison above is
		// the strongest check that is available.
		return identityTracked, handle
	}

	if !handle.confirmed(entry.StartTime) {
		handle.close()
		if IsProcessRunning(entry.PID) {
			return identityReused, processHandle{}
		}

		return identityGone, processHandle{}
	}

	return identityTracked, handle
}

// identityStateOf reports the identity state of the tracked process and
// releases the handle that was opened for it.
func identityStateOf(entry trackedProcess) identityState {
	state, handle := confirmIdentity(entry)
	handle.close()

	return state
}

// update applies the given change to the tracked processes and persists the
// result.
//
// The whole read-modify-write is serialized with the other invocations of the
// tool through an advisory lock on a separate lock file, and the tracking
// file is read again under that lock, so that an entry written by another
// invocation is not lost.
//
// When the file cannot be locked, the tool warns that concurrent invocations
// may lose entries and writes the file without the lock.
func (s *PIDStore) update(change func(data map[string]trackedProcess)) error {
	s.fileMu.Lock()
	defer s.fileMu.Unlock()

	// If the launch lock is already held (by Lock()), this process already
	// holds s.lockPath, so re-acquiring it would deadlock. Skip the lock
	// acquisition in that case (T072).
	s.launchLockMu.Lock()
	lockHeld := s.launchLockHeld
	s.launchLockMu.Unlock()

	var lock *os.File
	if !lockHeld {
		var err error
		lock, err = acquireFileLock(s.lockPath)
		if err != nil {
			s.log.Warn("cannot lock the pid store, concurrent invocations may lose entries",
				"path", s.path, "error", err)
		} else {
			defer func() {
				if unlockErr := releaseFileLock(lock); unlockErr != nil {
					s.log.Warn("cannot release the lock of the pid store", "path", s.path, "error", unlockErr)
				}
			}()
		}
	}

	// The file is read again under the lock, so that the change is applied
	// to its current content and not to a stale copy of it.
	parsed, err := readStore(s.path)
	if err != nil {
		return err
	}
	s.applyBase(parsed)

	s.mu.Lock()
	change(s.data)
	entries := make(map[string]trackedProcess, len(s.data))
	for name, entry := range s.data {
		entries[name] = entry
	}
	s.mu.Unlock()

	return s.write(entries)
}

// applyBase replaces the tracked processes with the ones that were read, so
// that the change is applied to the current content of the file.
//
// A file that carries no usable tracking data of its own must not cost the
// store the processes it already knows, so the entries the store knows are
// kept in that case.
func (s *PIDStore) applyBase(parsed parsedStore) {
	switch {
	case parsed.entries == nil && !parsed.unusable:
		// The file does not exist or is empty. The store keeps what it
		// knows, because the processes it tracks may still be running.
		return
	case parsed.unusable || len(parsed.dropped) > 0:
		s.mergeData(parsed.entries)
	default:
		s.setData(parsed.entries)
	}
}

// write stores the given tracked processes in the store file. The file is
// written atomically, so that a reader never observes a partially written
// or unreadable file.
func (s *PIDStore) write(entries map[string]trackedProcess) error {
	data, err := json.Marshal(entries)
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

// removeIfSame deletes the entry for name only when it still identifies the
// same process (same pid and start time) as when the caller took the
// snapshot. It reports whether the entry was removed. The comparison happens
// inside the same locked read-modify-write that persists the removal, so an
// entry that was replaced by a concurrent invocation is never removed.
func (s *PIDStore) removeIfSame(name string, snapshot trackedProcess) (bool, error) {
	removed := false
	err := s.update(func(data map[string]trackedProcess) {
		current, ok := data[name]
		if !ok {
			return
		}
		if current.PID != snapshot.PID || current.StartTime != snapshot.StartTime {
			return
		}
		delete(data, name)
		removed = true
	})
	if err != nil {
		return false, err
	}

	return removed, nil
}

// removeTracked removes the entry for name only when it still identifies the
// given snapshot. A replaced entry is kept, because it belongs to a newer
// process that must stay tracked. Failures are logged instead of returned,
// so the caller can carry on with the stop result it already has.
func (s *PIDStore) removeTracked(name string, snapshot trackedProcess) {
	removed, err := s.removeIfSame(name, snapshot)
	switch {
	case err != nil:
		s.log.Warn("failed to persist pid store", "path", s.path, "error", err)
	case !removed:
		s.log.Info("the tracked entry was replaced by another invocation, keeping the new entry",
			"name", name, "pid", snapshot.PID)
	}
}

// remove deletes name from the store only when the entry still identifies
// the same process (same pid and start time) as when the snapshot was taken.
// It reports whether the entry was removed.
func (s *PIDStore) remove(name string, snapshot trackedProcess) (bool, error) {
	removed := false
	err := s.update(func(data map[string]trackedProcess) {
		current, ok := data[name]
		if !ok {
			return
		}
		if current.PID != snapshot.PID || current.StartTime != snapshot.StartTime {
			return
		}
		delete(data, name)
		removed = true
	})
	if err != nil {
		return false, err
	}

	return removed, nil
}

// Stop stops the process tracked under name: it sends SIGTERM to the process
// group, waits for the process to exit within the grace period, and escalates
// to SIGKILL otherwise. The entry is removed from the store once the process
// is gone. A PID that is owned by an unrelated process is never signaled.
//
// A process whose identity cannot be verified is not signaled either, unless
// the caller asks for it explicitly with StopOptions.AllowUnverified. The
// result reports whether the process was stopped, so that a process that was
// left untouched is not reported as stopped.
func (s *PIDStore) Stop(ctx context.Context, name string, opts StopOptions) (StopResult, error) {
	s.mu.Lock()
	entry, ok := s.data[name]
	s.mu.Unlock()
	if !ok {
		return StopResultLeftUntouched, fmt.Errorf("command %q: %w", name, ErrCommandNotTracked)
	}

	state, handle := confirmIdentity(entry)
	defer handle.close()

	result, proceed := s.checkIdentity(name, entry, state, opts)
	if !proceed {
		return result, nil
	}

	if err := s.terminateTracked(entry, handle, opts.AllowUnverified); err != nil {
		if errors.Is(err, os.ErrProcessDone) {
			s.removeTracked(name, entry)
			s.log.Info("process already stopped", "name", name, "pid", entry.PID)

			return StopResultGone, nil
		}

		return StopResultLeftUntouched, fmt.Errorf("stop command %q (pid %d): %w", name, entry.PID, err)
	}

	if err := s.waitForStop(ctx, entry, name, handle, opts.AllowUnverified); err != nil {
		return StopResultLeftUntouched, err
	}

	// Use conditional delete: remove only if PID+StartTime still match
	removed, err := s.remove(name, entry)
	switch {
	case err != nil:
		s.log.Warn("failed to persist pid store", "path", s.path, "error", err)
	case !removed:
		s.log.Info("the tracked entry was replaced by another invocation, keeping the new entry",
			"name", name, "pid", entry.PID)
	default:
		s.log.Info("process stopped", "name", name, "pid", entry.PID)
	}

	return StopResultStopped, nil
}

// checkIdentity inspects the identity of the tracked process and returns the
// outcome of the stop request together with the decision whether the process
// may be signaled. A process whose identifier was reused by an unrelated
// process is never signaled, and neither is a process whose identity cannot be
// verified, unless the caller asks for it with StopOptions.AllowUnverified.
func (s *PIDStore) checkIdentity(
	name string,
	entry trackedProcess,
	state identityState,
	opts StopOptions,
) (StopResult, bool) {
	switch state {
	case identityReused:
		// The PID was reused by an unrelated process: signaling it would
		// terminate a process that was never launched by launch-maestro.
		s.removeTracked(name, entry)
		s.log.Warn("pid reused by another process, leaving it untouched", "name", name, "pid", entry.PID)

		return StopResultLeftUntouched, false
	case identityUnverifiable:
		if !opts.AllowUnverified {
			// The identity of the process cannot be confirmed, so the
			// process is left alone and the entry stays in the store.
			s.log.Warn("cannot verify the process identity, leaving it untouched", "name", name, "pid", entry.PID)

			return StopResultLeftUntouched, false
		}
		s.log.Warn("cannot be verified, stopping it anyway", "name", name, "pid", entry.PID)

		return StopResultStopped, true
	case identityGone:
		s.removeTracked(name, entry)
		s.log.Info("process already stopped", "name", name, "pid", entry.PID)

		return StopResultGone, false
	case identityTracked:
	}

	return StopResultStopped, true
}

// terminateTracked sends the termination signal to the tracked process and
// to its process group, so that the children are stopped as well.
//
// The tracked process is signaled through the handle that pins its instance,
// so that a process that took over the identifier cannot receive the signal.
// The process group is signaled by raw pid, so its identity is re-verified
// first: a PID that was taken over by an unrelated process must never
// receive the group signal.
func (s *PIDStore) terminateTracked(entry trackedProcess, handle processHandle, allowUnverified bool) error {
	if handle.ok {
		// Signal the pinned instance through its handle, so that a process
		// that took over the identifier cannot receive the signal.
		_ = handle.signalTermination()
	}

	// The process group is signaled by raw pid, so re-verify the identity
	// immediately before the signal.
	return signalGroupAfterVerify(entry, allowUnverified, s.recheckStartTime, func(pid int) error {
		return killProcessGroupWithWatchdog(pid, false)
	})
}

// signalGroupAfterVerify re-checks the identity of entry and, only when the
// process still owns its identifier, signals the process group through sig.
//
// The pinned handle protects only the tracked instance itself, so a signal
// to the process group is sent by raw pid and must be preceded by a fresh
// identity check: a PID that was taken over by an unrelated process in the
// meantime must never receive the signal. An entry whose start time was
// never recorded cannot be re-checked, so the group signal is sent only
// when the operator explicitly allows unverified processes. When the leader
// is gone but its process group still contains children, the group signal is
// still delivered: the PID is not occupied by another process, so the group
// can be signaled without reaching an unrelated process. A process group
// that is already gone is reported as os.ErrProcessDone.
func signalGroupAfterVerify(
	entry trackedProcess,
	allowUnverified bool,
	recheckStartTime func(pid int) (uint64, bool),
	sig func(int) error,
) error {
	startTime, ok := recheckStartTime(entry.PID)
	if !ok {
		if IsProcessRunning(entry.PID) {
			if allowUnverified {
				return sig(entry.PID)
			}

			return errGroupIdentityUnverified
		}
		if processGroupAlive(entry.PID) {
			return sig(entry.PID)
		}

		return os.ErrProcessDone
	}
	if entry.StartTime == 0 {
		// The start time of the tracked entry was never recorded, so the
		// identity of the process that currently owns the PID cannot be
		// confirmed even though its start time is readable.
		if allowUnverified {
			return sig(entry.PID)
		}

		return errGroupIdentityUnverified
	}
	if startTime != entry.StartTime {
		return errGroupIdentityReused
	}

	return sig(entry.PID)
}

// logGroupSignalOutcome reports why a group signal was not delivered. A
// missing process group is not worth a warning: the tracked process is the
// one that matters and it was signaled through its handle or is gone.
func logGroupSignalOutcome(log *slog.Logger, entry trackedProcess, err error) {
	switch {
	case err == nil, errors.Is(err, os.ErrProcessDone):
	case errors.Is(err, errGroupIdentityUnverified), errors.Is(err, errGroupIdentityReused):
		log.Warn("skipped the process group signal, the identity of the tracked process could not be re-confirmed",
			"pid", entry.PID)
	default:
		log.Warn("could not signal the process group", "pid", entry.PID, "error", err)
	}
}

// waitForStop waits for the terminated process to exit and escalates to
// SIGKILL when it does not stop within the grace period.
func (s *PIDStore) waitForStop(ctx context.Context, entry trackedProcess, name string, handle processHandle, allowUnverified bool) error {
	if err := s.waitUntilExit(ctx, entry.PID, s.stopGrace); err != nil {
		if !errors.Is(err, errStopGraceExpired) {
			return err
		}

		// Grace period expired: force kill the pinned instance through its
		// handle (pidfd on Linux) first, so that a process that took over
		// the identifier cannot receive the kill.
		handle.forceTermination()

		// Then signal the process group by raw pid, after re-verifying the
		// identity: the tracked process exited and the PID may have been
		// reused by an unrelated process.
		if err := signalGroupAfterVerify(entry, allowUnverified, s.recheckStartTime, func(pid int) error {
			return killProcessGroupWithWatchdog(pid, true)
		}); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return fmt.Errorf("kill command %q (pid %d): %w", name, entry.PID, err)
		}

		if err := s.waitUntilExit(ctx, entry.PID, s.stopGrace); err != nil {
			return fmt.Errorf("command %q (pid %d) did not stop: %w", name, entry.PID, err)
		}
	}

	return nil
}

// StopAllReport summarizes the outcome of stopping all tracked processes.
type StopAllReport struct {
	// Stopped is the number of processes that were signaled and stopped.
	Stopped int
	// Gone is the number of processes that were already not running.
	Gone int
	// LeftUntouched is the number of processes that were left alone because
	// their identity could not be verified or their identifier was reused.
	LeftUntouched int
}

// Total returns the total number of processes in the report.
func (r StopAllReport) Total() int {
	return r.Stopped + r.Gone + r.LeftUntouched
}

// StopAll stops all tracked processes and returns a report of the outcomes
// together with all errors combined. The processes are stopped in parallel,
// so the total wait is bounded by the stop grace period instead of growing
// with the number of processes.
func (s *PIDStore) StopAll(ctx context.Context, opts StopOptions) (StopAllReport, error) {
	s.mu.Lock()
	names := make([]string, 0, len(s.data))
	for name := range s.data {
		names = append(names, name)
	}
	s.mu.Unlock()

	sort.Strings(names)

	return s.stopAll(ctx, names, opts)
}

// stopAll stops the given processes in parallel and returns all errors
// combined. A StopAllReport reports how many processes were stopped, already
// gone, or left untouched. At most maxStopConcurrency processes are stopped
// at the same time.
func (s *PIDStore) stopAll(ctx context.Context, names []string, opts StopOptions) (StopAllReport, error) {
	var waitGroup sync.WaitGroup
	errCh := make(chan error, len(names))
	resultCh := make(chan StopResult, len(names))
	semaphore := make(chan struct{}, maxStopConcurrency)

	for _, name := range names {
		waitGroup.Add(1)
		go func(name string) {
			defer waitGroup.Done()

			semaphore <- struct{}{}
			defer func() { <-semaphore }()

			result, err := s.Stop(ctx, name, opts)
			if err != nil {
				errCh <- fmt.Errorf("stop %q: %w", name, err)
			}
			resultCh <- result
		}(name)
	}

	waitGroup.Wait()
	close(errCh)
	close(resultCh)

	var errs []error
	for err := range errCh {
		errs = append(errs, err)
	}

	var report StopAllReport
	for result := range resultCh {
		switch result {
		case StopResultStopped:
			report.Stopped++
		case StopResultGone:
			report.Gone++
		case StopResultLeftUntouched:
			report.LeftUntouched++
		}
	}

	return report, errors.Join(errs...)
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
