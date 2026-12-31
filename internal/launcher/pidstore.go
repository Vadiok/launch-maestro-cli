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

// LivenessState reports the liveness of a tracked process entry, derived
// from the identity state of the entry.
type LivenessState int

const (
	// LivenessTracked means the tracked process is running and its
	// identity is confirmed.
	LivenessTracked LivenessState = iota
	// LivenessUnverifiable means the tracked process exists, but its
	// identity could not be confirmed.
	LivenessUnverifiable
	// LivenessGone means the tracked process is gone.
	LivenessGone
	// LivenessReused means the tracked process's identifier was reused
	// by an unrelated process.
	LivenessReused
	// LivenessNotTracked means no entry is tracked for the name.
	LivenessNotTracked
)

// String returns the name of the liveness state.
func (l LivenessState) String() string {
	switch l {
	case LivenessTracked:
		return "tracked-running"
	case LivenessUnverifiable:
		return "unverifiable"
	case LivenessGone:
		return "gone"
	case LivenessReused:
		return "reused"
	case LivenessNotTracked:
		return "not-tracked"
	default:
		return "unknown"
	}
}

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
	// lockPath is the file that carries the short advisory lock used by
	// update() and the other read-modify-write paths of the store. It is a
	// separate file, because the tracking file is replaced by a rename and
	// a lock on it would belong to the file that was replaced.
	lockPath string
	// launchLockPath is the file that carries the launch lock, acquired
	// by Lock and held by the caller across the launch guard.
	launchLockPath string
	data           map[string]trackedProcess
	// launchLockMu serializes Lock/Unlock calls so concurrent goroutines
	// in the same process do not race on the launch lock file.
	launchLockMu sync.Mutex
	// launchLockFile holds the advisory lock file of the launch lock
	// acquired by Lock. It is nil when the launch lock is not held.
	launchLockFile *os.File
	// lockFile is the function used to acquire advisory file locks. It is
	// injectable for tests; the default is the platform acquireFileLock.
	lockFile func(ctx context.Context, path string) (*os.File, error)
	// stopGrace is how long stop waits for a process to exit after SIGTERM
	// before escalating to SIGKILL.
	stopGrace time.Duration
	// recheckStartTime re-reads the start time of a process before a raw
	// process-group signal, so a reused PID is never signaled.
	recheckStartTime func(pid int) (uint64, bool)
	// groupAlive reports whether the process with the given PID is the
	// leader of a live process group. It is used to determine if the
	// tracked process group is still alive during the stop wait path.
	// The default is the platform processGroupAlive function.
	groupAlive func(pid int) bool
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

// WithGroupAlive sets the function used to check whether a process is the
// leader of a live process group. Tests use it to simulate group liveness
// behavior deterministically, such as a group that survives even SIGKILL.
func WithGroupAlive(alive func(pid int) bool) PIDStoreOption {
	return func(s *PIDStore) {
		s.groupAlive = alive
	}
}

// NewPIDStore creates a PIDStore backed by the given file. The store is
// not populated until Load is called.
func NewPIDStore(path string, log *slog.Logger, opts ...PIDStoreOption) *PIDStore {
	store := &PIDStore{
		log:              log,
		path:             path,
		lockPath:         path + ".lock",
		launchLockPath:   path + ".launch.lock",
		data:             make(map[string]trackedProcess),
		stopGrace:        defaultStopGracePeriod,
		recheckStartTime: processStartTime,
		groupAlive:       processGroupAlive,
		lockFile:         acquireFileLock,
	}
	for _, opt := range opts {
		opt(store)
	}

	return store
}

// Lock acquires the launch lock on the store's launch lock file
// (<store>.launch.lock), so that the check-then-launch of the launch
// guard is serialized across processes. The caller must call Unlock when
// done.
//
// When the advisory locking is unavailable (errFileLockUnavailable), a
// loud warning naming the lock path is logged and Lock returns nil: the
// launch proceeds without the lock, with the caveat that concurrent
// invocations may race.
func (s *PIDStore) Lock(ctx context.Context) error {
	s.launchLockMu.Lock()
	defer s.launchLockMu.Unlock()

	if s.launchLockFile != nil {
		return nil
	}

	file, err := s.lockFile(ctx, s.launchLockPath)
	if err != nil {
		if errors.Is(err, errFileLockUnavailable) {
			s.log.Warn("cannot lock the launch lock, concurrent invocations may race",
				"path", s.launchLockPath, "error", err)

			return nil
		}

		return fmt.Errorf("acquire launch lock: %w", err)
	}
	s.launchLockFile = file

	return nil
}

// Unlock releases the launch lock acquired by Lock.
func (s *PIDStore) Unlock() error {
	s.launchLockMu.Lock()
	defer s.launchLockMu.Unlock()

	if s.launchLockFile != nil {
		if err := releaseFileLock(s.launchLockFile); err != nil {
			s.launchLockFile = nil

			return fmt.Errorf("release launch lock: %w", err)
		}
		s.launchLockFile = nil
	}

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

// Put records the tracked process entry under name and persists it. The
// entry is stored as given: the caller captures the launch-time identity
// snapshot and passes it unchanged, so the stored start time is not
// re-read.
func (s *PIDStore) Put(name string, entry trackedProcess) {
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

// Delete removes name from the store only when the entry still identifies
// the same process as the given snapshot. A failure to persist the change
// is logged, because the caller cannot handle it.
func (s *PIDStore) Delete(name string, entry trackedProcess) {
	removed, err := s.removeIfSame(name, entry)
	switch {
	case err != nil:
		s.log.Warn("failed to persist pid store", "path", s.path, "error", err)
	case !removed:
		s.log.Info("the entry was replaced by another invocation, keeping the new entry",
			"name", name, "pid", entry.PID)
	}
}

// PruneNotRunning removes the entry for name when its liveness state is
// gone or reused, so that entries for processes that are no longer
// running or whose identifier was reused do not pile up. Entries whose
// identity cannot be verified are kept, because the process may still
// be alive.
func (s *PIDStore) PruneNotRunning(name string) {
	s.mu.Lock()
	entry, ok := s.data[name]
	s.mu.Unlock()
	if !ok {
		return
	}

	state := stateOfEntry(entry)
	if state == LivenessGone || state == LivenessReused {
		s.removeTracked(name, entry)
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
		state := identityStateOf(entry)
		if state == identityTracked || state == identityUnverifiable {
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

	state := identityStateOf(entry)

	return state == identityTracked || state == identityUnverifiable
}

// State returns the liveness state of the tracked process under name. It
// returns LivenessNotTracked when no entry is tracked under name.
func (s *PIDStore) State(name string) LivenessState {
	s.mu.Lock()
	entry, ok := s.data[name]
	s.mu.Unlock()
	if !ok {
		return LivenessNotTracked
	}

	return stateOfEntry(entry)
}

// States returns the liveness state of every tracked process, keyed by
// command name.
func (s *PIDStore) States() map[string]LivenessState {
	s.mu.Lock()
	defer s.mu.Unlock()

	states := make(map[string]LivenessState, len(s.data))
	for name, entry := range s.data {
		states[name] = stateOfEntry(entry)
	}

	return states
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

// stateOfEntry maps the identity state of a tracked process entry to the
// liveness state used for status and launch decisions.
func stateOfEntry(entry trackedProcess) LivenessState {
	switch identityStateOf(entry) {
	case identityTracked:
		return LivenessTracked
	case identityUnverifiable:
		return LivenessUnverifiable
	case identityGone:
		return LivenessGone
	case identityReused:
		return LivenessReused
	}

	return LivenessNotTracked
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

	lock, err := s.lockFile(context.Background(), s.lockPath)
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

// Stop stops the process tracked under name: it confirms the identity of
// the tracked process, sends one verified graceful group signal
// (SIGTERM), waits for the whole tracked process group to disappear
// within the stop grace period, and escalates to a verified forced
// group signal (SIGKILL) only after the grace period. The entry is
// removed from the store only when it still identifies the tracked
// instance.
//
// A process whose identity cannot be verified is not signaled either,
// unless the caller asks for it explicitly with StopOptions.AllowUnverified.
// The result reports whether the process was stopped, so that a process
// that was left untouched is not reported as stopped.
func (s *PIDStore) Stop(ctx context.Context, name string, opts StopOptions) (StopResult, error) {
	s.mu.Lock()
	entry, ok := s.data[name]
	s.mu.Unlock()
	if !ok {
		return StopResultLeftUntouched, fmt.Errorf("command %q: %w", name, ErrCommandNotTracked)
	}

	// Step 1: confirm the identity of the tracked process.
	//nolint:contextcheck // confirmStopEntry reaches the contextless store update path; threading it is tracked separately.
	result, proceed := s.confirmStopEntry(name, entry, opts)
	if !proceed {
		return result, nil
	}

	// Steps 2 to 4: send one verified graceful group signal,
	// wait for the whole tracked process group to disappear,
	// and escalate to a verified forced group signal after
	// the grace period.
	result, err := s.stopTrackedEntry(ctx, name, entry, opts)
	if err != nil || (result != StopResultStopped && result != StopResultGone) {
		return StopResultLeftUntouched, err
	}

	return result, nil
}

// confirmStopEntry performs the first step of the stop sequence: it
// confirms the identity of the tracked entry. It removes the entry
// when the tracked process is already gone or its identity was
// reused, and reports whether the stop should continue with the
// tracked entry.
func (s *PIDStore) confirmStopEntry(name string, entry trackedProcess, opts StopOptions) (StopResult, bool) {
	state, handle := confirmIdentity(entry)
	defer handle.close()

	switch state {
	case identityReused:
		// The PID was reused by an unrelated process: the tracked
		// process is gone, and the original process group cannot
		// exist.
		s.removeTracked(name, entry)
		s.log.Info("process already stopped", "name", name, "pid", entry.PID)

		return StopResultGone, false
	case identityGone:
		s.removeTracked(name, entry)
		s.log.Info("process already stopped", "name", name, "pid", entry.PID)

		return StopResultGone, false
	case identityUnverifiable:
		if !opts.AllowUnverified {
			s.log.Warn("cannot verify the process identity, leaving it untouched", "name", name, "pid", entry.PID)

			return StopResultLeftUntouched, false
		}

		s.log.Warn("cannot be verified, stopping it anyway", "name", name, "pid", entry.PID)
	case identityTracked:
		// The identity of the tracked process is confirmed; the
		// stop continues with the tracked entry.
	}

	return StopResultLeftUntouched, true
}

// stopTrackedEntry performs steps 2 to 4 of the stop sequence for a
// tracked entry whose identity was confirmed: it sends one verified
// graceful group signal (SIGTERM), waits for the whole tracked
// process group to disappear within the stop grace period, and
// escalates to a verified forced group signal (SIGKILL) only after
// the grace period. It returns the final stop result, or a
// LeftUntouched result with an error when the group survived the
// forced window or the context was canceled.
func (s *PIDStore) stopTrackedEntry(ctx context.Context, name string, entry trackedProcess, opts StopOptions) (StopResult, error) {
	// Step 2: send one verified graceful group signal.
	if err := s.terminateTracked(entry, opts.AllowUnverified, false); err != nil {
		if errors.Is(err, os.ErrProcessDone) {
			//nolint:contextcheck // removeTracked reaches the contextless store update path; threading it is tracked separately.
			s.removeTracked(name, entry)
			s.log.Info("process already stopped", "name", name, "pid", entry.PID)

			return StopResultGone, nil
		}

		s.log.Warn("could not signal the process group", "name", name, "pid", entry.PID, "error", err)

		return StopResultLeftUntouched, fmt.Errorf("stop command %q (pid %d): %w", name, entry.PID, err)
	}
	s.log.Info("stop signal delivered", "name", name, "pid", entry.PID)

	// Steps 3 and 4: wait for the whole tracked process group to
	// disappear, escalating to a verified forced group signal after
	// the grace period.
	result, err := s.waitForStop(ctx, entry, name, opts)
	if err != nil || (result != StopResultStopped && result != StopResultGone) {
		if err != nil {
			s.log.Warn("stop left the process untouched", "name", name, "pid", entry.PID, "error", err)
		}

		return StopResultLeftUntouched, err
	}

	// The tracked process is confirmed gone: remove the entry only
	// when it still identifies the tracked instance.
	//nolint:contextcheck // removeStoppedEntry reaches the contextless store update path; threading it is tracked separately.
	s.removeStoppedEntry(name, entry, result)

	return result, nil
}

// removeStoppedEntry removes the tracked entry after a stop that
// confirmed the tracked process is gone. The entry is removed only
// when it still identifies the tracked instance.
func (s *PIDStore) removeStoppedEntry(name string, entry trackedProcess, result StopResult) {
	removed, rmErr := s.remove(name, entry)
	switch {
	case rmErr != nil:
		s.log.Warn("failed to persist pid store", "path", s.path, "error", rmErr)
	case !removed:
		s.log.Info("the tracked entry was replaced by another invocation, keeping the new entry",
			"name", name, "pid", entry.PID)
	case result == StopResultGone:
		s.log.Info("process already stopped", "name", name, "pid", entry.PID)
	default:
		s.log.Info("process stopped", "name", name, "pid", entry.PID)
	}
}

// terminateTracked sends the termination signal to the tracked process
// group, so that the children are stopped as well. The signal is the
// group signal for force: SIGTERM when force is false, SIGKILL when
// force is true.
//
// The process group is signaled by raw pid, so its identity is
// re-verified first: a PID that was taken over by an unrelated
// process must never receive the group signal.
func (s *PIDStore) terminateTracked(entry trackedProcess, allowUnverified, force bool) error {
	return signalGroupAfterVerify(entry, allowUnverified, s.recheckStartTime, s.groupAlive, func(pid int) error {
		return killProcessGroupWithWatchdog(pid, force)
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
	groupAlive func(pid int) bool,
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
		if groupAlive(entry.PID) {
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

// waitForStop waits for the tracked process group to disappear. It
// escalates to a verified forced group signal after the grace period.
// It returns StopResultStopped when the whole tracked group is
// confirmed gone, StopResultGone when the tracked identity was
// reused (no forced signal is sent), or StopResultLeftUntouched
// with an error when the group survived the forced window, or the
// context was canceled.
func (s *PIDStore) waitForStop(ctx context.Context, entry trackedProcess, name string, opts StopOptions) (StopResult, error) {
	// Step 3: wait for the whole tracked process group to disappear
	// within the grace period.
	complete, reused, err := s.waitForStopPhase(ctx, entry)
	if err != nil {
		return StopResultLeftUntouched, err
	}
	if reused {
		// The tracked identity was reused: the tracked process
		// is gone and the original process group cannot exist.
		return StopResultGone, nil
	}
	if complete {
		return StopResultStopped, nil
	}

	// Step 4: the grace period expired. Re-verify the identity
	// before the forced group signal.
	if identityStateOf(entry) == identityReused {
		return StopResultGone, nil
	}

	s.log.Info("stop grace period expired, escalating to a forced group signal", "name", name, "pid", entry.PID)

	// Send the forced group signal (SIGKILL) to the process group.
	sigErr := s.terminateTracked(entry, opts.AllowUnverified, true)
	if sigErr != nil {
		return s.forcedSignalFailure(name, entry, sigErr)
	}

	// Wait a bounded forced window for the process group to disappear.
	complete, reused, err = s.waitForStopPhase(ctx, entry)
	if err != nil {
		return StopResultLeftUntouched, err
	}
	if reused {
		return StopResultGone, nil
	}
	if !complete {
		// The process group survived the forced window.
		s.log.Warn("the process group survived the forced window", "name", name, "pid", entry.PID)

		return StopResultLeftUntouched, fmt.Errorf("%w: command %q (pid %d) still has live processes", errStopGraceExpired, name, entry.PID)
	}

	return StopResultStopped, nil
}

// forcedSignalFailure reports the outcome of a failed forced group signal.
//
// A group that is already gone is reported as stopped. A reused identity
// means the tracked instance is gone: StopResultGone is reported and the
// caller removes the snapshot entry once, because the reused PID and its
// group must never receive the signal (BUG-04). Any other error leaves
// the process untouched and is reported as an error.
func (s *PIDStore) forcedSignalFailure(name string, entry trackedProcess, sigErr error) (StopResult, error) {
	switch {
	case errors.Is(sigErr, os.ErrProcessDone):
		// The process group is already gone.
		return StopResultStopped, nil

	case errors.Is(sigErr, errGroupIdentityReused):
		// The tracked process's PID was reused (start time changed) even
		// after the forced group signal. The tracked instance is treated
		// as gone and StopResultGone is reported: the caller removes the
		// snapshot entry once, so no second store write happens here. This
		// avoids reporting a false LeftUntouched when the original process
		// was stopped but its PID was quickly reused.
		s.log.Info("process group terminated but PID was reused", "name", name, "pid", entry.PID)

		return StopResultGone, nil

	default:
		s.log.Warn("could not signal the forced process group", "name", name, "pid", entry.PID, "error", sigErr)

		return StopResultLeftUntouched, fmt.Errorf("stop command %q (pid %d): %w", name, entry.PID, sigErr)
	}
}

// waitForStopPhase waits for the tracked process to become complete:
// the tracked identity was reused, or the whole tracked process group
// is gone. It returns when the completion is observed, when the
// context is canceled, or when the stop grace period expires.
func (s *PIDStore) waitForStopPhase(ctx context.Context, entry trackedProcess) (bool, bool, error) {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	timer := time.NewTimer(s.stopGrace)
	defer timer.Stop()

	for !stopComplete(entry, s.groupAlive) {
		select {
		case <-ctx.Done():
			return false, false, ctx.Err()
		case <-timer.C:
			return false, false, nil
		case <-tick.C:
		}
	}

	return true, identityStateOf(entry) == identityReused, nil
}

// stopComplete reports whether the tracked process is complete for
// stopping: the tracked identity was reused, or the whole tracked
// process group is gone.
func stopComplete(entry trackedProcess, groupAlive func(pid int) bool) bool {
	if identityStateOf(entry) == identityReused {
		return true
	}

	return !groupAlive(entry.PID)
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

	report, _, err := s.stopAll(ctx, names, opts)
	if err != nil {
		return report, err
	}

	return report, nil
}

// stopOutcome pairs the result of a stop with the name of the command.
type stopOutcome struct {
	name   string
	result StopResult
}

// stopAll stops the given processes in parallel and returns all errors
// combined. A StopAllReport reports how many processes were stopped,
// already gone, or left untouched. At most maxStopConcurrency processes
// are stopped at the same time.
// The per-name results are returned as well, so that callers can tell
// stopped/gone names from left-untouched ones.
func (s *PIDStore) stopAll(ctx context.Context, names []string, opts StopOptions) (StopAllReport, map[string]StopResult, error) {
	var waitGroup sync.WaitGroup
	errCh := make(chan error, len(names))
	outcomeCh := make(chan stopOutcome, len(names))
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
			outcomeCh <- stopOutcome{name: name, result: result}
		}(name)
	}

	waitGroup.Wait()
	close(errCh)
	close(outcomeCh)

	var errs []error
	for err := range errCh {
		errs = append(errs, err)
	}

	results := make(map[string]StopResult, len(names))
	var report StopAllReport
	for outcome := range outcomeCh {
		results[outcome.name] = outcome.result
		switch outcome.result {
		case StopResultStopped:
			report.Stopped++
		case StopResultGone:
			report.Gone++
		case StopResultLeftUntouched:
			report.LeftUntouched++
		}
	}

	return report, results, errors.Join(errs...)
}
