package launcher

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vadiok/launch-maestro-cli/internal/config"
	"github.com/vadiok/launch-maestro-cli/internal/logger"
)

func TestPIDStore_Load_MissingFile(t *testing.T) {
	store := NewPIDStore(filepath.Join(t.TempDir(), "missing.json"), logger.New())

	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	if len(store.All()) != 0 {
		t.Error("expected empty store for missing file")
	}
}

func TestPIDStore_Load_EmptyFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	if len(store.All()) != 0 {
		t.Error("expected empty store for empty file")
	}
}

func TestPIDStore_Load_NullFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	if err := os.WriteFile(path, []byte("null"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	var logs bytes.Buffer
	store := NewPIDStore(path, logger.New(logger.WithWriter(&logs)))
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	if len(store.All()) != 0 {
		t.Errorf("expected an empty store for a null file, got %d entries", len(store.All()))
	}
	if !strings.Contains(logs.String(), path) {
		t.Errorf("expected the warning to name the file %q, got %q", path, logs.String())
	}

	// Reading the store must not repair the file: the repair happens when
	// the store is written.
	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	if string(content) != "null" {
		t.Errorf("expected the file to stay unchanged, got %q", content)
	}
}

func TestPIDStore_Put_NullFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	if err := os.WriteFile(path, []byte("null"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	store.Put("sleeper", trackedProcess{PID: 4242})

	if pid, ok := store.Get("sleeper"); !ok || pid != 4242 {
		t.Errorf("Get sleeper: got %d, %v, want 4242, true", pid, ok)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	var entries map[string]trackedProcess
	if err := json.Unmarshal(content, &entries); err != nil {
		t.Fatalf("parse file %q: %v", content, err)
	}
	if entries["sleeper"].PID != 4242 {
		t.Errorf("expected the file to hold the recorded process, got %q", content)
	}
}

func TestPIDStore_Load_NullEntry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	content := `{"dropped":null,"kept":{"pid":123}}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	var logs bytes.Buffer
	store := NewPIDStore(path, logger.New(logger.WithWriter(&logs)))
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	if _, ok := store.Get("dropped"); ok {
		t.Error("expected the entry without a process identity to be dropped")
	}
	if pid, ok := store.Get("kept"); !ok || pid != 123 {
		t.Errorf("Get kept: got %d, %v, want 123, true", pid, ok)
	}
	if !strings.Contains(logs.String(), path) {
		t.Errorf("expected the warning to name the file %q, got %q", path, logs.String())
	}
	if !strings.Contains(logs.String(), "dropped") {
		t.Errorf("expected the warning to name the dropped entry, got %q", logs.String())
	}
}

// TestPIDStore_Load_NullFileKeepsKnownEntries verifies that the processes the
// store already knows are not lost when it loads a tracking file that cannot
// be used.
func TestPIDStore_Load_NullFileKeepsKnownEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	store.Put("kept", trackedProcess{PID: 4242})
	if _, ok := store.Get("kept"); !ok {
		t.Fatal("expected the recorded process to be tracked before the unusable load")
	}

	if err := os.WriteFile(path, []byte("null"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	if err := store.Load(); err != nil {
		t.Fatalf("Load of an unusable file: %v", err)
	}

	pid, ok := store.Get("kept")
	if !ok {
		t.Error("expected the already tracked process to be kept when the tracking file is unusable")
	} else if pid != 4242 {
		t.Errorf("expected the tracked pid 4242, got %d", pid)
	}
}

// TestPIDStore_Load_NullEntryKeepsKnownEntries verifies that a tracking file
// that holds an entry without a process identity does not cost the store the
// processes it already knows.
func TestPIDStore_Load_NullEntryKeepsKnownEntries(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	content := `{"dropped":null}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	store.Put("kept", trackedProcess{PID: 4242})

	if err := store.Load(); err != nil {
		t.Fatalf("Load of a not fully usable file: %v", err)
	}

	if _, ok := store.Get("dropped"); ok {
		t.Error("expected the entry without a process identity to be dropped")
	}
	pid, ok := store.Get("kept")
	if !ok {
		t.Error("expected the already tracked process to be kept when the tracking file is not fully usable")
	} else if pid != 4242 {
		t.Errorf("expected the tracked pid 4242, got %d", pid)
	}
}

func TestPIDStore_Put_Get_Delete(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	store.Put("first", trackedProcess{PID: 1})
	store.Put("second", trackedProcess{PID: 2})

	if pid, ok := store.Get("first"); !ok || pid != 1 {
		t.Errorf("Get first: got %d, %v, want 1, true", pid, ok)
	}
	if pid, ok := store.Get("second"); !ok || pid != 2 {
		t.Errorf("Get second: got %d, %v, want 2, true", pid, ok)
	}
	if len(store.All()) != 2 {
		t.Errorf("expected 2 entries, got %d", len(store.All()))
	}

	store.Delete("first", trackedProcess{PID: 1})
	if _, ok := store.Get("first"); ok {
		t.Error("expected first to be deleted")
	}
	if len(store.All()) != 1 {
		t.Errorf("expected 1 entry, got %d", len(store.All()))
	}

	// The store must be persisted to disk.
	assertPIDStorePersisted(t, path, map[string]int{"second": 2})
}

// assertPIDStorePersisted verifies that the store at path contains the
// expected entries after being reloaded from disk.
func assertPIDStorePersisted(t *testing.T, path string, expected map[string]int) {
	t.Helper()

	reloaded := NewPIDStore(path, logger.New())
	if err := reloaded.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	for name, pid := range expected {
		if got, ok := reloaded.Get(name); !ok || got != pid {
			t.Errorf("reloaded Get %q: got %d, %v, want %d, true", name, got, ok, pid)
		}
	}
}

func TestPIDStore_Load_CorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	if err := os.WriteFile(path, []byte("not json"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	store := NewPIDStore(path, logger.New())
	err := store.Load()
	if err == nil {
		t.Error("expected error for corrupt pid store")
	}
}

func TestPIDStore_Load_LegacyFormat(t *testing.T) {
	// Older versions stored the PIDs without the start time of the process.
	path := filepath.Join(t.TempDir(), "pids.json")
	if err := os.WriteFile(path, []byte(`{"first":123,"second":456}`), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	if pid, ok := store.Get("first"); !ok || pid != 123 {
		t.Errorf("Get first: got %d, %v, want 123, true", pid, ok)
	}
	if pid, ok := store.Get("second"); !ok || pid != 456 {
		t.Errorf("Get second: got %d, %v, want 456, true", pid, ok)
	}
}

func TestPIDStore_Load_LegacyAndNullEntries(t *testing.T) {
	// A file can mix the older format, the current format and an entry
	// without a process identity.
	path := filepath.Join(t.TempDir(), "pids.json")
	content := `{"legacy":123,"current":{"pid":456},"dropped":null}`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}

	var logs bytes.Buffer
	store := NewPIDStore(path, logger.New(logger.WithWriter(&logs)))
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	if pid, ok := store.Get("legacy"); !ok || pid != 123 {
		t.Errorf("Get legacy: got %d, %v, want 123, true", pid, ok)
	}
	if pid, ok := store.Get("current"); !ok || pid != 456 {
		t.Errorf("Get current: got %d, %v, want 456, true", pid, ok)
	}
	if _, ok := store.Get("dropped"); ok {
		t.Error("expected the entry without a process identity to be dropped")
	}
	if !strings.Contains(logs.String(), "dropped") {
		t.Errorf("expected the warning to name the dropped entry, got %q", logs.String())
	}
}

func TestPIDStore_Stop_PIDReused(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	cmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	// A start time that does not match the process simulates a PID that was
	// reused by an unrelated process.
	path := filepath.Join(t.TempDir(), "pids.json")
	content := fmt.Sprintf(`{"reused":{"pid":%d,"startTime":1}}`, cmd.Process.Pid)
	if writeErr := os.WriteFile(path, []byte(content), 0o644); writeErr != nil {
		t.Fatalf("write pid store: %v", writeErr)
	}

	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	result, err := store.Stop(context.Background(), "reused", StopOptions{})
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultGone {
		t.Errorf("result: got %v, want StopResultGone", result)
	}

	// The unrelated process must not be terminated.
	if !IsProcessRunning(cmd.Process.Pid) {
		t.Error("the unrelated process was terminated")
	}
	if _, ok := store.Get("reused"); ok {
		t.Error("expected the stale entry to be removed")
	}
}

func TestPIDStore_Running(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process liveness test requires Linux process inspection")
	}

	cmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	store.Put("alive", trackedProcess{PID: cmd.Process.Pid})
	store.Put("dead", trackedProcess{PID: 123456789})

	running := store.Running()
	if pid, ok := running["alive"]; !ok || pid != cmd.Process.Pid {
		t.Errorf("Running alive: got %d, %v, want %d, true", pid, ok, cmd.Process.Pid)
	}
	if _, ok := running["dead"]; ok {
		t.Error("a process that does not exist must not be reported as running")
	}
	if !store.IsRunning("alive") {
		t.Error("expected alive to be running")
	}
	if store.IsRunning("dead") {
		t.Error("expected dead not to be running")
	}
}

func TestPIDStore_Stop_Unknown(t *testing.T) {
	store := NewPIDStore(filepath.Join(t.TempDir(), "pids.json"), logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	_, err := store.Stop(context.Background(), "missing", StopOptions{})
	if err == nil {
		t.Error("expected error for unknown command")
	}
}

func TestPIDStore_Stop_AlreadyGone(t *testing.T) {
	// A pid that is very unlikely to exist on the test machine.
	store := NewPIDStore(filepath.Join(t.TempDir(), "pids.json"), logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	store.Put("gone", trackedProcess{PID: 123456789})

	result, err := store.Stop(context.Background(), "gone", StopOptions{})
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultGone {
		t.Errorf("result: got %v, want StopResultGone", result)
	}
	if _, ok := store.Get("gone"); ok {
		t.Error("expected entry to be removed when process is already gone")
	}
}

func TestPIDStore_ConcurrentSaves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	const count = 20
	// The store is filled with entries, so that every save writes a file
	// big enough for the writes of the goroutines to overlap.
	for i := range 100 {
		store.Put(fmt.Sprintf("filler-%d", i), trackedProcess{PID: i + 1})
	}

	var waitGroup sync.WaitGroup
	for i := range count {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			store.Put(fmt.Sprintf("cmd-%d", i), trackedProcess{PID: i + 1})
		}()
	}
	waitGroup.Wait()

	// Every entry must be persisted: a save that commits stale data would
	// drop the entries of the other goroutines.
	reloaded := NewPIDStore(path, logger.New())
	if err := reloaded.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(reloaded.All()) != count+100 {
		t.Errorf("expected %d entries, got %d", count+100, len(reloaded.All()))
	}
}

// TestPIDStore_ConcurrentStores verifies that ten concurrent store instances
// recording different commands into the same file lose no entry, across the
// 100 consecutive repetitions that SC-002 requires. A short run repeats the
// scenario fewer times.
func TestPIDStore_ConcurrentStores(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")

	const stores = 10
	const entriesPerStore = 20
	const repeats = 100

	repetitionCount := repeats
	if testing.Short() {
		repetitionCount = 20
	}

	for rep := range repetitionCount {
		if err := os.WriteFile(path, nil, 0o644); err != nil {
			t.Fatalf("clear store file: %v", err)
		}

		var waitGroup sync.WaitGroup
		for storeIndex := range stores {
			waitGroup.Add(1)
			go func(storeIdx int) {
				defer waitGroup.Done()
				store := NewPIDStore(path, logger.New())
				if err := store.Load(); err != nil {
					t.Errorf("store %d load: %v", storeIdx, err)

					return
				}
				for j := range entriesPerStore {
					name := fmt.Sprintf("rep-%d-store-%d-entry-%d", rep, storeIdx, j)
					store.Put(name, trackedProcess{PID: 1000 + storeIdx*entriesPerStore + j})
				}
			}(storeIndex)
		}
		waitGroup.Wait()

		// Every entry must be persisted across all concurrent stores.
		expected := stores * entriesPerStore
		reloaded := NewPIDStore(path, logger.New())
		if err := reloaded.Load(); err != nil {
			t.Fatalf("rep %d reload: %v", rep, err)
		}
		if len(reloaded.All()) != expected {
			t.Errorf("rep %d: expected %d entries, got %d", rep, expected, len(reloaded.All()))

			return
		}
	}
}

// TestPIDStore_CannotLockWarnsAndWrites verifies that when the advisory
// lock on the tracking file cannot be acquired, the tool emits a warning,
// still writes the file, and the entries remain readable afterwards.
func TestPIDStore_CannotLockWarnsAndWrites(t *testing.T) {
	// Pre-create the lock file with read-only permissions so that
	// acquireFileLock cannot open it for reading and writing. This makes the
	// lock unavailable while leaving the directory writable, so the tracking
	// file itself can still be written.
	tmpDir := t.TempDir()
	lockPath := filepath.Join(tmpDir, "pids.json.lock")
	if err := os.WriteFile(lockPath, nil, 0o444); err != nil {
		t.Fatalf("create lock file: %v", err)
	}

	var buf bytes.Buffer
	log := logger.New(logger.WithWriter(&buf))
	path := filepath.Join(tmpDir, "pids.json")
	store := NewPIDStore(path, log)
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	store.Put("test-cmd", trackedProcess{PID: 42})

	// Reload and verify the entry is still there despite the lock failure.
	reloaded := NewPIDStore(path, logger.New())
	if err := reloaded.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	entries := reloaded.All()
	if _, ok := entries["test-cmd"]; !ok {
		t.Error("expected test-cmd entry to persist despite lock failure")
	}

	// Verify a warning about the lock was emitted.
	warnings := buf.String()
	if !strings.Contains(warnings, "cannot lock the pid store") {
		t.Errorf("expected warning about lock failure, got: %q", warnings)
	}
}

func TestPIDStore_StopAll_Empty(t *testing.T) {
	store := NewPIDStore(filepath.Join(t.TempDir(), "pids.json"), logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	if _, err := store.StopAll(context.Background(), StopOptions{}); err != nil {
		t.Fatalf("StopAll: %v", err)
	}
}

func TestPIDStore_Stop_RealProcess(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process signaling test requires Linux")
	}

	cmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())
	startTime, ok := processStartTime(cmd.Process.Pid)
	if !ok {
		t.Fatal("cannot read the start time of the process")
	}
	store.Put("sleeper", trackedProcess{PID: cmd.Process.Pid, StartTime: startTime})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Reap the process while Stop waits for it to exit, so it does not
	// linger as a zombie child of the test binary.
	reap := make(chan error, 1)
	go func() { reap <- cmd.Wait() }()

	if _, err := store.Stop(ctx, "sleeper", StopOptions{}); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	// Wait was terminated by SIGTERM delivered by Stop; that is expected.
	<-reap

	if err := waitProcessGone(cmd.Process.Pid); err != nil {
		t.Fatalf("process did not stop: %v", err)
	}

	if _, ok := store.Get("sleeper"); ok {
		t.Error("expected entry to be removed after stop")
	}
}

// startSleepProcess starts a sleep process that outlives the test helper.
func startSleepProcess() (*exec.Cmd, error) {
	cmd := exec.CommandContext(context.Background(), "sleep", "10")
	// The process becomes its own process group leader, so that
	// group signals reach it.
	cmd.SysProcAttr = sysProcAttr(false)
	if err := cmd.Start(); err != nil {
		return nil, err
	}

	return cmd, nil
}

// errProcessStillRunning is returned when a process is still running after
// the wait deadline.
var errProcessStillRunning = errors.New("process still running")

// waitProcessGone waits until the process with pid no longer exists.
func waitProcessGone(pid int) error {
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !IsProcessRunning(pid) {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}

	return errProcessStillRunning
}

// TestPIDStore_Stop_UnverifiableEntry verifies that an entry without a start
// time is not signaled, stays in the tracking file and is reported as not
// stopped, even though the process is alive.
func TestPIDStore_Stop_UnverifiableEntry(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	cmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	path := filepath.Join(t.TempDir(), "pids.json")
	// An entry written by an older version of the tool: it carries no start
	// time, so the identity of the process cannot be confirmed.
	content := fmt.Sprintf(`{"legacy":%d}`, cmd.Process.Pid)
	if writeErr := os.WriteFile(path, []byte(content), 0o644); writeErr != nil {
		t.Fatalf("write pid store: %v", writeErr)
	}

	var logs bytes.Buffer
	store := NewPIDStore(path, logger.New(logger.WithWriter(&logs)))
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	result, err := store.Stop(context.Background(), "legacy", StopOptions{})
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultLeftUntouched {
		t.Errorf("result: got %v, want StopResultLeftUntouched", result)
	}
	if !IsProcessRunning(cmd.Process.Pid) {
		t.Error("a process whose identity cannot be verified must not be signaled")
	}
	if _, ok := store.Get("legacy"); !ok {
		t.Error("expected the entry to stay in the tracking file")
	}
	if !strings.Contains(logs.String(), "cannot verify the process identity") {
		t.Errorf("expected a warning about the unverified identity, got %q", logs.String())
	}
}

// TestPIDStore_Stop_AllowUnverified verifies that the override signals a
// process whose identity cannot be verified and reports it as stopped.
func TestPIDStore_Stop_AllowUnverified(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	cmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()
	// Reap the process so that it does not linger as a zombie.
	reap := make(chan error, 1)
	go func() { reap <- cmd.Wait() }()

	path := filepath.Join(t.TempDir(), "pids.json")
	content := fmt.Sprintf(`{"legacy":%d}`, cmd.Process.Pid)
	if writeErr := os.WriteFile(path, []byte(content), 0o644); writeErr != nil {
		t.Fatalf("write pid store: %v", writeErr)
	}

	var logs bytes.Buffer
	store := NewPIDStore(path, logger.New(logger.WithWriter(&logs)))
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	result, err := store.Stop(ctx, "legacy", StopOptions{AllowUnverified: true})
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultStopped {
		t.Errorf("result: got %v, want StopResultStopped", result)
	}
	if IsProcessRunning(cmd.Process.Pid) {
		t.Error("the process must be signaled when the override is used")
	}
	if _, ok := store.Get("legacy"); ok {
		t.Error("expected the entry to be removed after the process stopped")
	}
	if !strings.Contains(logs.String(), "cannot be verified, stopping it anyway") {
		t.Errorf("expected a loud warning before the signal, got %q", logs.String())
	}
}

// TestPIDStore_Put_StoresEntry verifies that Put stores the entry as
// given: the caller captures the launch-time identity snapshot and Put
// does not re-read the start time of the process.
func TestPIDStore_Put_StoresEntry(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	cmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())

	// The entry carries no start time: Put must persist it unchanged,
	// so that the entry stays unverifiable.
	store.Put("legacy", trackedProcess{PID: cmd.Process.Pid})

	// The entry carries the launch-time start time: Put must persist
	// it unchanged, so that a later stop can confirm the identity.
	startTime, ok := processStartTime(cmd.Process.Pid)
	if !ok {
		t.Fatal("cannot read the start time of the process")
	}
	store.Put("tracked", trackedProcess{PID: cmd.Process.Pid, StartTime: startTime})

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read pid store: %v", err)
	}

	var entries map[string]trackedProcess
	if err := json.Unmarshal(content, &entries); err != nil {
		t.Fatalf("decode pid store: %v", err)
	}
	if got := entries["legacy"]; got.StartTime != 0 || got.PID != cmd.Process.Pid {
		t.Errorf("legacy entry was modified by Put: %+v", got)
	}
	if got := entries["tracked"]; got.StartTime != startTime || got.PID != cmd.Process.Pid {
		t.Errorf("tracked entry was modified by Put: %+v", got)
	}
}

// TestPIDStore_LockAndUnlock verifies that Lock acquires the launch lock and
// Unlock releases it, so a subsequent Lock can acquire it again.
func TestPIDStore_LockAndUnlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())

	if err := store.Lock(context.Background()); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	if err := store.Unlock(); err != nil {
		t.Fatalf("Unlock: %v", err)
	}

	// After unlock, lock again should succeed.
	if err := store.Lock(context.Background()); err != nil {
		t.Fatalf("second Lock: %v", err)
	}
	if err := store.Unlock(); err != nil {
		t.Fatalf("second Unlock: %v", err)
	}
}

// TestPIDStore_Lock_Idempotent verifies that calling Lock twice on the same
// store is a no-op the second time and does not block.
func TestPIDStore_Lock_Idempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())

	if err := store.Lock(context.Background()); err != nil {
		t.Fatalf("first Lock: %v", err)
	}
	// Calling Lock again while already held must not block or error.
	if err := store.Lock(context.Background()); err != nil {
		t.Fatalf("second Lock (already held): %v", err)
	}
	if err := store.Unlock(); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
}

// TestPIDStore_Lock_ExcludesConcurrentAcquirer verifies that holding the
// launch lock blocks another acquirer of the same lock file, simulating a
// concurrent process trying to launch the same configuration (BUG-05).
func TestPIDStore_Lock_ExcludesConcurrentAcquirer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())

	if err := store.Lock(context.Background()); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	defer store.Unlock()

	// Another acquirer of the same lock file should block.
	acquired := make(chan error, 1)
	go func() {
		_, err := acquireFileLock(context.Background(), store.launchLockPath)
		acquired <- err
	}()

	select {
	case err := <-acquired:
		t.Errorf("expected the concurrent acquirer to block, got: %v", err)
	case <-time.After(2 * time.Second):
		// The acquirer is correctly blocked while the lock is held.
	}
}

// TestLauncher_ConcurrentLaunchRefused verifies that a second launcher
// instance sharing the same PID store cannot acquire the launch lock while
// the first holds it, simulating a concurrent process (BUG-05, FR-2).
func TestLauncher_ConcurrentLaunchRefused(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	yamlContent := `
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    detach: true
`
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	pidFile := filepath.Join(tmpDir, "pids.json")
	launch1 := New(logger.New(), cfg, WithPIDStore(pidFile))
	launch2 := New(logger.New(), cfg, WithPIDStore(pidFile))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// First launcher acquires the lock and launches.
	if err := launch1.PIDStore().Lock(context.Background()); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	defer launch1.PIDStore().Unlock()

	if err := launch1.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	// The guarded launch released the launch lock, so hold it again for
	// the check below.
	if err := launch1.PIDStore().Lock(context.Background()); err != nil {
		t.Fatalf("Lock: %v", err)
	}

	// A second launcher with the same store should block on the lock
	// (simulating a concurrent process). Use a timeout so the test does not
	// hang if the lock is not exclusive.
	lockResult := make(chan error, 1)
	go func() {
		lockResult <- launch2.PIDStore().Lock(context.Background())
	}()
	select {
	case err := <-lockResult:
		if err == nil {
			launch2.PIDStore().Unlock()
			t.Error("expected the second launcher to be blocked by the launch lock")
		}
	case <-time.After(2 * time.Second):
		// Lock correctly blocked: the second process cannot launch while
		// the first holds the lock.
	}
}

// TestLauncher_PIDNotOverwrittenByConcurrentLaunch verifies that when the
// launch lock is held, a second launcher cannot overwrite the PID records
// of the first (BUG-05, FR-2).
func TestLauncher_PIDNotOverwrittenByConcurrentLaunch(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	yamlContent := `
commands:
  - name: "sleeper"
    cmd: "sleep"
    args: ["100"]
    detach: true
`
	if err := os.WriteFile(configPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load config: %v", err)
	}

	pidFile := filepath.Join(tmpDir, "pids.json")
	launch1 := New(logger.New(), cfg, WithPIDStore(pidFile))

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := launch1.PIDStore().Lock(context.Background()); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	defer launch1.PIDStore().Unlock()

	if err := launch1.LaunchAll(ctx); err != nil {
		t.Fatalf("LaunchAll: %v", err)
	}

	pids1 := launch1.GetPIDs()
	pid1, ok := pids1["sleeper"]
	if !ok {
		t.Fatal("missing PID for sleeper")
	}

	// The guarded launch released the launch lock, so hold it again for
	// the check below.
	if err := launch1.PIDStore().Lock(context.Background()); err != nil {
		t.Fatalf("Lock: %v", err)
	}

	// A second launcher should block on the lock (not overwrite PIDs).
	launch2 := New(logger.New(), cfg, WithPIDStore(pidFile))
	assertLaunchLockBlocks(t, launch2)

	// The first launcher's PID must still be intact.
	pids1Again := launch1.GetPIDs()
	if pid, ok := pids1Again["sleeper"]; !ok || pid != pid1 {
		t.Errorf("PID was overwritten by concurrent launch: expected %d, got %v", pid1, pid)
	}

	// Clean up the launched process.
	if proc, err := os.FindProcess(pid1); err == nil {
		_ = proc.Kill()
	}
}

// assertLaunchLockBlocks verifies that a second launcher cannot acquire the
// launch lock while the first launcher holds it. The lock must block (not
// overwrite PIDs) for the duration of the grace window.
func assertLaunchLockBlocks(t *testing.T, launch2 *Launcher) {
	t.Helper()
	lockResult := make(chan error, 1)
	go func() {
		lockResult <- launch2.PIDStore().Lock(context.Background())
	}()
	select {
	case err := <-lockResult:
		if err == nil {
			launch2.PIDStore().Unlock()
			t.Error("expected the second launcher to be blocked by the launch lock")
		}
	case <-time.After(2 * time.Second):
		// Lock correctly blocked.
	}
}

// TestSignalGroupAfterVerify_ZeroStartTime verifies that a tracked entry
// whose start time was never recorded is not signaled through its group even
// when the current process start time is readable, unless unverified signals
// are explicitly allowed (T089, FR-1).
func TestSignalGroupAfterVerify_ZeroStartTime(t *testing.T) {
	recheckReturnsStartTime := func(_ int) (uint64, bool) { return 12345, true }

	tests := []struct {
		name            string
		allowUnverified bool
		wantErr         error
		wantSignaled    bool
	}{
		{
			name:            "withheld by default",
			allowUnverified: false,
			wantErr:         errGroupIdentityUnverified,
			wantSignaled:    false,
		},
		{
			name:            "allowed explicitly",
			allowUnverified: true,
			wantErr:         nil,
			wantSignaled:    true,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			signaled := false
			sig := func(int) error {
				signaled = true

				return nil
			}

			err := signalGroupAfterVerify(
				trackedProcess{PID: os.Getpid(), StartTime: 0},
				testCase.allowUnverified,
				recheckReturnsStartTime,
				processGroupAlive,
				sig,
			)
			if !errors.Is(err, testCase.wantErr) {
				t.Errorf("error: got %v, want %v", err, testCase.wantErr)
			}
			if signaled != testCase.wantSignaled {
				t.Errorf("signaled: got %v, want %v", signaled, testCase.wantSignaled)
			}
		})
	}
}

// TestPIDStore_Stop_PIDReuseDuringGrace verifies that when a tracked process
// exits and its PID is reused by an unrelated process during the stop grace
// period, the group SIGKILL is withheld and no signal reaches the unrelated
// process group (BUG-01).
func TestPIDStore_Stop_PIDReuseDuringGrace(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	// A shell that ignores SIGTERM, so it survives the termination signal and
	// the group signal is what matters.
	cmd := exec.CommandContext(context.Background(), "sh", "-c", "trap '' TERM; sleep 100")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sh: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()
	go func() { _ = cmd.Wait() }()

	path := filepath.Join(t.TempDir(), "pids.json")
	// Shorten the grace period so the watchdog escalates quickly, and
	// simulate PID reuse: the start time recheck reports a different start
	// time, so the group signal is withheld.
	store := NewPIDStore(
		path,
		logger.New(),
		WithStopGracePeriod(20*time.Millisecond),
		WithStartTimeRecheck(fixedStartTime),
	)
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	startTime, ok := processStartTime(cmd.Process.Pid)
	if !ok {
		t.Fatal("cannot read the start time of the process")
	}
	store.Put("sleeper", trackedProcess{PID: cmd.Process.Pid, StartTime: startTime})

	result, err := store.Stop(context.Background(), "sleeper", StopOptions{})
	if err == nil {
		t.Fatal("expected an error when the group identity cannot be re-confirmed")
	}
	if result != StopResultLeftUntouched {
		t.Errorf("result: got %v, want StopResultLeftUntouched", result)
	}
	if processGone(cmd.Process.Pid) {
		t.Error("the process was killed although its identity was reused during the grace period")
	}
}

// TestPIDStore_Stop_IdentityReusedAtEscalation verifies the BUG-04
// acceptance path: the graceful group signal is delivered while the
// identity still matches, and the injected start-time recheck flips to a
// different start time afterwards, so the forced group signal is withheld
// because the PID appears to belong to an unrelated process. The tracked
// instance is treated as gone: Stop returns StopResultGone promptly, the
// snapshot entry is removed, and no signal reaches the unrelated
// PID/group (FR-005, BUG-04).
func TestPIDStore_Stop_IdentityReusedAtEscalation(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	// The ready file is touched after the trap is installed, so the
	// graceful group signal meets a process that survives it: only the
	// escalation window can end the test's process.
	ready := filepath.Join(t.TempDir(), "ready")
	cmd, startTime := startGroupCommand(t, "sh", "-c",
		"trap '' TERM; touch \"$1\"; sleep 30", "sh", ready)
	defer func() { _ = cmd.Process.Kill() }()
	waitForReadyFile(t, ready)

	// The injected recheck confirms the identity on its first call (the
	// graceful signal is delivered) and flips to a different start time
	// afterwards, simulating that the PID was taken over by an unrelated
	// process before the forced group signal. The stop sequence calls the
	// recheck synchronously, so the plain counter is race-free.
	calls := 0
	recheck := func(_ int) (uint64, bool) {
		calls++
		if calls == 1 {
			return startTime, true
		}

		return startTime + 1, true
	}

	logs, logBuf := newCapturedLogger()
	store := NewPIDStore(
		filepath.Join(t.TempDir(), "pids.json"),
		logs,
		WithStopGracePeriod(50*time.Millisecond),
		WithStartTimeRecheck(recheck),
	)
	store.Put("reused", trackedProcess{PID: cmd.Process.Pid, StartTime: startTime})

	start := time.Now()
	result, err := store.Stop(context.Background(), "reused", StopOptions{})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultGone {
		t.Errorf("result: got %v, want StopResultGone", result)
	}
	if elapsed > 2*time.Second {
		t.Errorf("Stop took %v, want the reused identity to be reported promptly", elapsed)
	}

	// The escalation window was reached and the forced signal was
	// attempted: the grace period must have expired for the fix path to
	// run.
	if !strings.Contains(logBuf.String(), "escalating to a forced group signal") {
		t.Errorf("the escalation window was not reached: %s", logBuf.String())
	}

	// The reused identity is reported once, and the stop path removes the
	// entry once: no duplicate store removal and no misleading "replaced by
	// another invocation" log may appear (T073).
	assertPIDReuseStopLogs(t, logBuf.String())

	// The snapshot entry is removed.
	if _, ok := store.Get("reused"); ok {
		t.Error("expected the entry to be removed after the reused identity was reported")
	}

	// No signal reached the process: the forced group signal was withheld
	// because the PID appeared to belong to an unrelated process.
	if processGone(cmd.Process.Pid) {
		t.Error("the forced group signal reached the process although its identity was reported reused")
	}

	_ = cmd.Process.Kill()
	waitForProcessGone(t, cmd.Process.Pid)
}

// assertPIDReuseStopLogs verifies the T073 log contract of the reused
// identity path: the PID reuse is reported exactly once, and the stop path
// removes the entry once, so no misleading "replaced by another invocation"
// log may appear.
func assertPIDReuseStopLogs(t *testing.T, logs string) {
	t.Helper()

	if !strings.Contains(logs, "process group terminated but PID was reused") {
		t.Errorf("expected the PID reuse to be reported: %s", logs)
	}
	if strings.Contains(logs, "the tracked entry was replaced by another invocation") {
		t.Errorf("the entry was removed twice, producing a misleading log: %s", logs)
	}
}

// TestPIDStore_StopAndPut_ConcurrentSameName verifies that stopping an old
// entry interleaved with Put of a new entry under the same name leaves the
// new entry in the store (BUG-02).
func TestPIDStore_StopAndPut_ConcurrentSameName(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	oldCmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start old sleep: %v", err)
	}
	defer func() { _ = oldCmd.Process.Kill() }()

	newCmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start new sleep: %v", err)
	}
	defer func() { _ = newCmd.Process.Kill() }()

	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())
	if loadErr := store.Load(); loadErr != nil {
		t.Fatalf("Load: %v", loadErr)
	}
	store.Put("sleeper", trackedProcess{PID: oldCmd.Process.Pid})

	// Snapshot the old entry for the conditional delete, the same snapshot
	// that Stop would take.
	store.mu.Lock()
	oldEntry := store.data["sleeper"]
	store.mu.Unlock()

	done := make(chan struct{}, 2)
	var removeErr error
	go func() {
		_, removeErr = store.remove("sleeper", oldEntry)
		done <- struct{}{}
	}()
	go func() {
		store.Put("sleeper", trackedProcess{PID: newCmd.Process.Pid})
		done <- struct{}{}
	}()
	<-done
	<-done

	if removeErr != nil {
		t.Fatalf("conditional remove: %v", removeErr)
	}

	// Whichever operation ran first, the new entry must survive: the
	// conditional remove never deletes a replaced entry.
	pid, ok := store.Get("sleeper")
	if !ok {
		t.Fatal("expected the sleeper entry to survive the concurrent stop and put")
	}
	if pid != newCmd.Process.Pid {
		t.Errorf("expected the new PID %d, got %d", newCmd.Process.Pid, pid)
	}
}

// TestPIDStore_FileStoresOnlyIdentity verifies that the PID store file
// persists only the process identity (PID and start time), never command
// arguments or environment secret values (constitution Technical Constraints,
// T052b/T071).
func TestPIDStore_FileStoresOnlyIdentity(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())

	store.Put("secret-cmd", trackedProcess{PID: 12345})

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read store: %v", err)
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatalf("parse store: %v", err)
	}

	entry, ok := raw["secret-cmd"]
	if !ok {
		t.Fatal("expected entry for secret-cmd")
	}

	// The entry must contain pid and startTime only.
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(entry, &fields); err != nil {
		t.Fatalf("parse entry: %v", err)
	}

	for k := range fields {
		if k != "pid" && k != "startTime" {
			t.Errorf("unexpected field %q in PID store entry; only pid and startTime are allowed", k)
		}
	}

	// The entry must not contain any argument or env secret values.
	entryStr := string(entry)
	if strings.Contains(entryStr, "super-secret") {
		t.Error("PID store entry must not contain secret values")
	}
}

// fixedStartTime always reports a fixed, non-matching start time, simulating
// that the PID was reused by an unrelated process between the tracked start
// time observation and the group signal escalation.
func fixedStartTime(_ int) (uint64, bool) {
	return 424242, true
}

// startGroupCommand starts the given command in its own process group and
// returns the command together with the launch-time start time of its
// leader.
func startGroupCommand(t *testing.T, args ...string) (*exec.Cmd, uint64) {
	t.Helper()

	cmd := exec.CommandContext(context.Background(), args[0], args[1:]...)
	cmd.SysProcAttr = sysProcAttr(false)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start %s: %v", args[0], err)
	}

	startTime, ok := processStartTime(cmd.Process.Pid)
	if !ok {
		t.Fatalf("cannot read the start time of pid %d", cmd.Process.Pid)
	}

	return cmd, startTime
}

// newTestPIDStore creates a PIDStore in a temp directory.
func newTestPIDStore(t *testing.T) *PIDStore {
	t.Helper()

	return NewPIDStore(filepath.Join(t.TempDir(), "pids.json"), logger.New())
}

// TestTerminateTree_StopPathCanceledContext verifies that a canceled
// context aborts the grace wait of the stop path, reporting the context
// error without escalating to a forced group signal.
func TestTerminateTree_StopPathCanceledContext(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	log, _ := newCapturedLogger()
	store := NewPIDStore(filepath.Join(t.TempDir(), "pids.json"), log,
		WithStopGracePeriod(testStopGrace),
		WithGroupAlive(func(int) bool { return true }),
	)

	cmd, startTime := startGroupCommand(t, "sleep", "10")
	defer func() { _ = cmd.Process.Kill() }()

	entry := trackedProcess{PID: cmd.Process.Pid, StartTime: startTime}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	outcome := terminateTree(ctx, store.stopTerminationRequest("sleeper", entry, StopOptions{}))
	if outcome.state != terminationContextCanceled {
		t.Fatalf("expected outcome %v, got %v (%v)", terminationContextCanceled, outcome.state, outcome.err)
	}
	if !errors.Is(outcome.err, context.Canceled) {
		t.Errorf("expected the context canceled error, got %v", outcome.err)
	}
}

// TestPIDStore_Stop_GroupSignalESRCHIsGone verifies that a graceful group
// signal to a process that has no process group (the group does not exist)
// is reported as the group being gone, without signaling the single
// process with the same PID.
func TestPIDStore_Stop_GroupSignalESRCHIsGone(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	cmd := exec.CommandContext(context.Background(), "sleep", "10")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	startTime, ok := processStartTime(cmd.Process.Pid)
	if !ok {
		t.Fatal("cannot read the start time of the process")
	}

	store := newTestPIDStore(t)
	store.Put("lonely", trackedProcess{PID: cmd.Process.Pid, StartTime: startTime})

	result, err := store.Stop(context.Background(), "lonely", StopOptions{})
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultGone {
		t.Errorf("result: got %v, want StopResultGone", result)
	}
	if !IsProcessRunning(cmd.Process.Pid) {
		t.Error("the process must not be signaled by the raw PID fallback")
	}
	if _, ok := store.Get("lonely"); ok {
		t.Error("expected the entry to be removed")
	}
}

// TestPIDStore_Delete_ConditionalPreservesReplacement verifies that
// Delete with an outdated snapshot does not remove a replacement entry.
func TestPIDStore_Delete_ConditionalPreservesReplacement(t *testing.T) {
	store := newTestPIDStore(t)
	store.Put("cmd", trackedProcess{PID: 111111})
	store.Put("cmd", trackedProcess{PID: 222222})

	store.Delete("cmd", trackedProcess{PID: 111111})

	if pid, ok := store.Get("cmd"); !ok || pid != 222222 {
		t.Errorf("Delete with the old snapshot removed the replacement entry: got %d, %v", pid, ok)
	}

	store.Delete("cmd", trackedProcess{PID: 222222})
	if _, ok := store.Get("cmd"); ok {
		t.Error("expected the replacement entry to be removed by its own snapshot")
	}
}

// TestPIDStore_Stop_GracefulSignalReturnsBeforeExit verifies that stop
// sends one graceful group signal and returns as soon as the tracked
// process group is confirmed gone, without waiting for the grace
// period.
func TestPIDStore_Stop_GracefulSignalReturnsBeforeExit(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	cmd, startTime := startGroupCommand(t, "sleep", "30")
	defer func() { _ = cmd.Process.Kill() }()

	store := newTestPIDStore(t)
	store.Put("sleeper", trackedProcess{PID: cmd.Process.Pid, StartTime: startTime})

	start := time.Now()
	result, err := store.Stop(context.Background(), "sleeper", StopOptions{})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultStopped {
		t.Errorf("result: got %v, want StopResultStopped", result)
	}
	if elapsed > 2*time.Second {
		t.Errorf("stop took %v, want the graceful exit to be observed quickly", elapsed)
	}

	waitForProcessGone(t, cmd.Process.Pid)
	if _, ok := store.Get("sleeper"); ok {
		t.Error("expected the entry to be removed after the process stopped")
	}
}

// TestPIDStore_Stop_GraceThenEscalation verifies that stop waits the
// full stop grace period for a process group that ignores SIGTERM,
// and only then escalates to a forced group signal (SIGKILL).
func TestPIDStore_Stop_GraceThenEscalation(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	store := newShortGracePIDStore(t)

	// The ready file is touched after the trap is installed, so the group
	// signal is guaranteed to meet the ignored disposition: the test can
	// neither pass nor fail on a trap-setup race.
	ready := filepath.Join(t.TempDir(), "ready")
	cmd, startTime := startGroupCommand(t, "sh", "-c",
		"trap '' TERM; touch \"$1\"; while :; do :; done", "sh", ready)
	defer func() { _ = cmd.Process.Kill() }()
	waitForReadyFile(t, ready)

	store.Put("stubborn", trackedProcess{PID: cmd.Process.Pid, StartTime: startTime})

	start := time.Now()
	result, err := store.Stop(context.Background(), "stubborn", StopOptions{})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultStopped {
		t.Errorf("result: got %v, want StopResultStopped", result)
	}
	if elapsed < testStopGrace {
		t.Errorf("stop returned after %v, want at least the grace period %v", elapsed, testStopGrace)
	}

	// The whole process group is gone, not only the leader.
	waitForGroupGone(t, cmd.Process.Pid)
	if _, ok := store.Get("stubborn"); ok {
		t.Error("expected the entry to be removed after the process stopped")
	}
}

// TestPIDStore_Stop_CancelDuringGrace verifies that a context
// cancellation during the grace wait leaves the process untouched:
// the result is LeftUntouched, the error wraps the context error,
// and the entry stays in the store.
func TestPIDStore_Stop_CancelDuringGrace(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	store := newShortGracePIDStore(t)

	// The ready file is touched after the trap is installed, so the group
	// signal is guaranteed to meet the ignored disposition: the test can
	// neither pass nor fail on a trap-setup race.
	ready := filepath.Join(t.TempDir(), "ready")
	cmd, startTime := startGroupCommand(t, "sh", "-c",
		"trap '' TERM; touch \"$1\"; while :; do :; done", "sh", ready)
	defer func() { _ = cmd.Process.Kill() }()
	waitForReadyFile(t, ready)

	store.Put("stubborn", trackedProcess{PID: cmd.Process.Pid, StartTime: startTime})

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()

	result, err := store.Stop(ctx, "stubborn", StopOptions{})
	if err == nil {
		t.Fatal("expected an error for the canceled stop")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected the context deadline error, got %v", err)
	}
	if result != StopResultLeftUntouched {
		t.Errorf("result: got %v, want StopResultLeftUntouched", result)
	}
	if _, ok := store.Get("stubborn"); !ok {
		t.Error("expected the entry to stay in the store")
	}
	if !IsProcessRunning(cmd.Process.Pid) {
		t.Error("the process should still be running after the canceled stop")
	}
}

// TestPIDStore_Stop_LeaderExitsWithSurvivingDescendant verifies that
// stop does not report success while the tracked process group still
// has live members, even when the leader has already exited.
func TestPIDStore_Stop_LeaderExitsWithSurvivingDescendant(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	store := newShortGracePIDStore(t)

	// The ready file is touched by the surviving descendant after its
	// trap is installed, so the group signal is guaranteed to meet the
	// ignored disposition: the test can neither pass nor fail on a
	// trap-setup race.
	ready := filepath.Join(t.TempDir(), "ready")
	cmd, startTime := startGroupCommand(t, "sh", "-c",
		"(trap '' TERM; touch \"$1\"; while :; do :; done) & exit 0", "sh", ready)
	defer func() { _ = cmd.Process.Kill() }()
	waitForReadyFile(t, ready)

	store.Put("orphan", trackedProcess{PID: cmd.Process.Pid, StartTime: startTime})

	start := time.Now()
	result, err := store.Stop(context.Background(), "orphan", StopOptions{})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultStopped {
		t.Errorf("result: got %v, want StopResultStopped", result)
	}
	if elapsed < testStopGrace {
		t.Errorf("stop returned after %v, want at least the grace period %v", elapsed, testStopGrace)
	}

	// The whole process group is gone, not only the surviving descendant.
	waitForGroupGone(t, cmd.Process.Pid)
}

// startLiveSleepProcess starts a detached sleep process that outlives the
// test, and returns its PID.
func startLiveSleepProcess(t *testing.T) int {
	t.Helper()

	cmd, err := startSleepProcess()
	if err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill() })

	return cmd.Process.Pid
}

// deadProcessPID returns the PID of a process that has already exited.
func deadProcessPID(t *testing.T) int {
	t.Helper()

	cmd := exec.CommandContext(context.Background(), "sleep", "0.01")
	if err := cmd.Run(); err != nil {
		t.Fatalf("run sleep: %v", err)
	}

	return cmd.Process.Pid
}

// newLivenessStateStore creates a store holding entries for the liveness
// state scenarios: tracked (a live process with a matching start time),
// unverifiable (a live process without a start time), gone (a dead pid)
// and reused (a live pid with a wrong start time).
func newLivenessStateStore(t *testing.T) *PIDStore {
	t.Helper()

	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())
	if err := store.Load(); err != nil {
		t.Fatalf("load store: %v", err)
	}

	trackedCmd, trackedStartTime := startGroupCommand(t, "sleep", "10")
	defer func() { _ = trackedCmd.Process.Kill() }()

	unverifiablePID := startLiveSleepProcess(t)
	reusedPID := startLiveSleepProcess(t)
	gonePID := deadProcessPID(t)

	store.Put("tracked", trackedProcess{PID: trackedCmd.Process.Pid, StartTime: trackedStartTime})
	store.Put("unverifiable", trackedProcess{PID: unverifiablePID})
	store.Put("gone", trackedProcess{PID: gonePID})
	store.Put("reused", trackedProcess{PID: reusedPID, StartTime: 1})

	return store
}

// TestPIDStore_State_CoversAllLivenessStates verifies State and States
// for the tracked-running, unverifiable-live, gone, reused and
// not-tracked cases.
func TestPIDStore_State_CoversAllLivenessStates(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	store := newLivenessStateStore(t)

	wantStates := map[string]LivenessState{
		"tracked":      LivenessTracked,
		"unverifiable": LivenessUnverifiable,
		"gone":         LivenessGone,
		"reused":       LivenessReused,
	}

	for name, want := range wantStates {
		if got := store.State(name); got != want {
			t.Errorf("State(%s): got %v, want %v", name, got, want)
		}
	}

	if got := store.State("missing"); got != LivenessNotTracked {
		t.Errorf("State(missing): got %v, want %v", got, LivenessNotTracked)
	}

	states := store.States()
	if len(states) != len(wantStates) {
		t.Errorf("States(): got %d entries, want %d", len(states), len(wantStates))
	}
	for name, want := range wantStates {
		if got := states[name]; got != want {
			t.Errorf("States()[%s]: got %v, want %v", name, got, want)
		}
	}
}

// TestPIDStore_RunningAndIsRunning_SafeSemantics verifies that Running and
// IsRunning report a possibly-live unverifiable process as running.
func TestPIDStore_RunningAndIsRunning_SafeSemantics(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	store := newLivenessStateStore(t)

	running := store.Running()
	for _, name := range []string{"tracked", "unverifiable"} {
		if _, ok := running[name]; !ok {
			t.Errorf("Running() must report %s as running", name)
		}
	}
	for _, name := range []string{"gone", "reused"} {
		if _, ok := running[name]; ok {
			t.Errorf("Running() must not report %s as running", name)
		}
	}

	want := map[string]bool{
		"tracked":      true,
		"unverifiable": true,
		"gone":         false,
		"reused":       false,
		"missing":      false,
	}
	for name, expected := range want {
		if got := store.IsRunning(name); got != expected {
			t.Errorf("IsRunning(%s): got %v, want %v", name, got, expected)
		}
	}
}

// TestPIDStore_LegacyEntryWithoutStartTimeIsUnverifiableAndProtected
// verifies that a legacy entry with startTime == 0 is classified
// unverifiable when the PID is alive, reported as running by the safe
// predicates, and kept by PruneNotRunning.
func TestPIDStore_LegacyEntryWithoutStartTimeIsUnverifiableAndProtected(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	path := filepath.Join(t.TempDir(), "pids.json")
	pid := startLiveSleepProcess(t)

	content := fmt.Sprintf(`{"legacy":%d}`, pid)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write store: %v", err)
	}

	store := NewPIDStore(path, logger.New())
	if err := store.Load(); err != nil {
		t.Fatalf("load store: %v", err)
	}

	if got := store.State("legacy"); got != LivenessUnverifiable {
		t.Errorf("State(legacy): got %v, want %v", got, LivenessUnverifiable)
	}
	if !store.IsRunning("legacy") {
		t.Error("IsRunning(legacy) must be true for a live legacy entry")
	}
	if _, ok := store.Running()["legacy"]; !ok {
		t.Error("Running() must include the live legacy entry")
	}

	store.PruneNotRunning("legacy")

	if _, ok := store.Get("legacy"); !ok {
		t.Error("the unverifiable entry must be kept by PruneNotRunning")
	}
}

// TestPIDStore_LockModel_PathSeparation verifies that the short store-update
// lock (<store>.lock) and the launch lock (<store>.launch.lock) are
// dedicated files, per the data-model lock model.
func TestPIDStore_LockModel_PathSeparation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())

	if store.lockPath != path+".lock" {
		t.Errorf("lockPath = %q, want %q", store.lockPath, path+".lock")
	}
	if store.launchLockPath != path+".launch.lock" {
		t.Errorf("launchLockPath = %q, want %q", store.launchLockPath, path+".launch.lock")
	}
}

// TestPIDStore_UpdateSucceedsWhileLaunchLockHeld verifies that update()
// (which uses the short store-update lock) succeeds while the launch
// lock is held, so the two locks do not deadlock each other.
func TestPIDStore_UpdateSucceedsWhileLaunchLockHeld(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())

	if err := store.Lock(context.Background()); err != nil {
		t.Fatalf("Lock: %v", err)
	}
	defer func() { _ = store.Unlock() }()

	// The update path takes only the short lock, so it must not block.
	store.Put("cmd", trackedProcess{PID: 1})

	reloaded := NewPIDStore(path, logger.New())
	if err := reloaded.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if _, ok := reloaded.Get("cmd"); !ok {
		t.Error("the entry must be persisted despite the held launch lock")
	}
}

// TestPIDStore_TwoStoresSerializeOnLaunchLock verifies that two store
// instances for one path serialize through the launch lock without
// self-deadlock.
func TestPIDStore_TwoStoresSerializeOnLaunchLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store1 := NewPIDStore(path, logger.New())
	store2 := NewPIDStore(path, logger.New())

	if err := store1.Lock(context.Background()); err != nil {
		t.Fatalf("store1 Lock: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		done <- store2.Lock(context.Background())
	}()

	select {
	case err := <-done:
		t.Fatalf("the second store acquired the launch lock while held: %v", err)
	case <-time.After(200 * time.Millisecond):
	}

	if err := store1.Unlock(); err != nil {
		t.Fatalf("store1 Unlock: %v", err)
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("store2 Lock: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("store2 Lock did not acquire the launch lock after store1 released it")
	}

	if err := store2.Unlock(); err != nil {
		t.Fatalf("store2 Unlock: %v", err)
	}
}

// TestPIDStore_Lock_CanceledPendingAcquisitionAborts verifies that a
// canceled pending acquisition aborts within <= 1s.
func TestPIDStore_Lock_CanceledPendingAcquisitionAborts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, logger.New())

	// The injected lockFile blocks until the context is canceled.
	store.lockFile = func(ctx context.Context, _ string) (*os.File, error) {
		<-ctx.Done()

		return nil, ctx.Err()
	}

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()

	start := time.Now()
	err := store.Lock(ctx)
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("expected an error from the canceled Lock")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}
	if elapsed > time.Second {
		t.Errorf("the canceled acquisition took %v, want <= 1s", elapsed)
	}
}

// TestPIDStore_Lock_AbortsWhilePendingOnContendedRealLock verifies that a
// cancellable acquisition aborts promptly when the launch lock is held
// elsewhere and the context is canceled.
func TestPIDStore_Lock_AbortsWhilePendingOnContendedRealLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pids.json")
	store1 := NewPIDStore(path, logger.New())
	store2 := NewPIDStore(path, logger.New())

	if err := store1.Lock(context.Background()); err != nil {
		t.Fatalf("store1 Lock: %v", err)
	}
	defer func() { _ = store1.Unlock() }()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- store2.Lock(ctx)
	}()

	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-done:
		if err == nil || !errors.Is(err, context.Canceled) {
			t.Errorf("expected a context.Canceled error, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("the pending Lock did not abort after cancel")
	}
}

// TestPIDStore_Lock_DegradedModeWarnsAndProceeds verifies that an
// injected lockFile returning errFileLockUnavailable makes Lock log a
// warning naming the lock path and proceed without the lock, and that
// update() degrades with its own warning and still writes.
func TestPIDStore_Lock_DegradedModeWarnsAndProceeds(t *testing.T) {
	var buf bytes.Buffer
	log := logger.New(logger.WithWriter(&buf))
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, log)

	store.lockFile = func(_ context.Context, lockPath string) (*os.File, error) {
		return nil, fmt.Errorf("%w: %s: simulated unavailable advisory locking", errFileLockUnavailable, lockPath)
	}

	if err := store.Lock(context.Background()); err != nil {
		t.Fatalf("Lock must proceed in degraded mode, got %v", err)
	}
	if !strings.Contains(buf.String(), store.launchLockPath) {
		t.Errorf("the degraded warning must name the lock path, got %q", buf.String())
	}

	// The store update also degrades and still writes the entry.
	store.Put("cmd", trackedProcess{PID: 1})
	if !strings.Contains(buf.String(), "cannot lock the pid store") {
		t.Errorf("the update must warn about the pid store lock, got %q", buf.String())
	}
	reloaded := NewPIDStore(path, logger.New())
	if err := reloaded.Load(); err != nil {
		t.Fatalf("Load: %v", err)
	}
	if _, ok := reloaded.Get("cmd"); !ok {
		t.Error("the entry must be persisted despite the degraded locking")
	}
}

// TestPIDStore_Stop_WithGracePeriod verifies that stop with a short grace
// period correctly handles a process with a child that ignores SIGTERM:
// the graceful group signal cannot stop the group, the grace period is
// observed, the escalation to the forced group signal terminates the whole
// group, and the entry is removed, resulting in StopResultStopped
// (BUG-01, FR-001, FR-002).
//
// The script touches the ready file only after the trap is installed, so
// Stop never signals the shell before it ignores SIGTERM: a SIGTERM that
// beats trap setup would kill the leader and let the test pass vacuously.
func TestPIDStore_Stop_WithGracePeriod(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	const testGrace = 500 * time.Millisecond

	tmpDir := t.TempDir()
	ready := filepath.Join(tmpDir, "ready")

	// The shell ignores SIGTERM and the child it execs inherits the
	// ignored disposition, so only the forced signal can stop the group.
	cmd := exec.CommandContext(context.Background(), "sh", "-c",
		"trap '' TERM; touch \"$1\"; sleep 30", "sh", ready)
	cmd.SysProcAttr = sysProcAttr(false)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sh: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	// Wait until the trap is installed, so the group signal is guaranteed
	// to meet the ignored disposition.
	waitForReadyFile(t, ready)

	path := filepath.Join(tmpDir, "pids.json")
	startTime, ok := processStartTime(cmd.Process.Pid)
	if !ok {
		t.Fatal("cannot read the start time of the process")
	}
	store := NewPIDStore(path, logger.New(),
		WithStopGracePeriod(testGrace),
	)
	store.Put("ignoring_termer", trackedProcess{PID: cmd.Process.Pid, StartTime: startTime})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	result, err := store.Stop(ctx, "ignoring_termer", StopOptions{})
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultStopped {
		t.Errorf("result: got %v, want StopResultStopped", result)
	}

	// The whole process group is gone, not only the leader.
	waitForGroupGone(t, cmd.Process.Pid)

	// The entry should have been removed.
	if _, ok := store.Get("ignoring_termer"); ok {
		t.Error("expected the entry to be removed after stop")
	}
}

// TestPIDStore_Stop_GracePeriodRespected verifies that when the leader of a
// process group traps SIGTERM and exits gracefully about 300 ms later,
// within the grace period, Stop waits for the whole group to disappear,
// reports StopResultStopped, and never escalates to the forced group
// signal (BUG-01, FR-001, FR-002).
func TestPIDStore_Stop_GracePeriodRespected(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	// The grace period must exceed the graceful leader exit, so the
	// escalation window is never reached: Stop returning within the
	// grace period proves that no SIGKILL was sent.
	const testGrace = time.Second

	tmpDir := t.TempDir()
	ready := filepath.Join(tmpDir, "ready")

	logs, logBuf := newCapturedLogger()

	// The leader traps SIGTERM and exits gracefully about 300 ms later;
	// the background sleep dies from the graceful group signal.
	cmd := exec.CommandContext(context.Background(), "sh", "-c",
		"trap 'sleep 0.3; exit 0' TERM; touch \"$1\"; sleep 30 & wait", "sh", ready)
	cmd.SysProcAttr = sysProcAttr(false)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start sh: %v", err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	// Wait until the trap is installed, so the group signal is guaranteed
	// to meet the handler instead of the default disposition.
	waitForReadyFile(t, ready)

	path := filepath.Join(tmpDir, "pids.json")
	startTime, ok := processStartTime(cmd.Process.Pid)
	if !ok {
		t.Fatal("cannot read the start time of the process")
	}
	store := NewPIDStore(path, logs,
		WithStopGracePeriod(testGrace),
	)
	store.Put("leader_exit_soon", trackedProcess{PID: cmd.Process.Pid, StartTime: startTime})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	start := time.Now()
	result, err := store.Stop(ctx, "leader_exit_soon", StopOptions{})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if result != StopResultStopped {
		t.Errorf("result: got %v, want StopResultStopped", result)
	}

	// The graceful group signal was delivered, and the escalation to the
	// forced group signal (SIGKILL) never happened: the escalation is
	// logged right before the forced signal, and it can only run after
	// the grace period expired.
	if !strings.Contains(logBuf.String(), "stop signal delivered") {
		t.Errorf("the graceful group signal was not logged: %s", logBuf.String())
	}
	if strings.Contains(logBuf.String(), "escalating to a forced group signal") {
		t.Error("the forced group signal was sent although the leader exited within the grace period")
	}
	if elapsed >= testGrace {
		t.Errorf("Stop took %v, it must return within the %v grace period", elapsed, testGrace)
	}

	// The whole process group is gone and the entry is removed.
	waitForGroupGone(t, cmd.Process.Pid)
	if _, ok := store.Get("leader_exit_soon"); ok {
		t.Error("expected the entry to be removed after stop")
	}
}

// TestPIDStore_Stop_ForcedWindowSurvival verifies that when the tracked
// process group survives even the SIGKILL escalation window, the stop path
// reports an honest StopResultLeftUntouched with an error wrapping
// errStopGraceExpired, and the entry is kept in the store (BUG-03, FR-003).
func TestPIDStore_Stop_ForcedWindowSurvival(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("process identity test requires Linux process inspection")
	}

	logger, _ := newCapturedLogger()
	store := NewPIDStore(
		filepath.Join(t.TempDir(), "pidstore.json"),
		logger,
		WithStopGracePeriod(100*time.Millisecond),
		WithGroupAlive(func(int) bool { return true }),
	)

	// The ready file is touched after the trap is installed, so the group
	// signal is guaranteed to meet the ignored disposition and the
	// forced window is exercised against a prepared process.
	ready := filepath.Join(t.TempDir(), "ready")
	cmd, startTime := startGroupCommand(t, "sh", "-c",
		"trap '' TERM; touch \"$1\"; while :; do :; done", "sh", ready)
	defer func() { _ = cmd.Process.Kill() }()
	waitForReadyFile(t, ready)

	store.Put("survivor", trackedProcess{PID: cmd.Process.Pid, StartTime: startTime})

	result, err := store.Stop(context.Background(), "survivor", StopOptions{})
	if err == nil {
		t.Fatal("expected an error when the group survives the forced window")
	}
	if !errors.Is(err, errStopGraceExpired) {
		t.Errorf("error: got %v, want errStopGraceExpired", err)
	}
	if result != StopResultLeftUntouched {
		t.Errorf("result: got %v, want StopResultLeftUntouched", result)
	}

	// The entry should be kept in the store.
	if _, ok := store.Get("survivor"); !ok {
		t.Error("expected the entry to be kept after the stop failure")
	}

	// Clean up the actual process.
	_ = cmd.Process.Kill()
	waitForProcessGone(t, cmd.Process.Pid)
}

// errLockSeamFailed is the static error injected through the lock
// acquisition seam, standing in for an arbitrary locking failure.
var errLockSeamFailed = errors.New("the seam refused to lock")

// TestPIDStore_LockAcquisitionSeam verifies the injected lock
// acquisition seam (WithLockAcquisition) against the launch lock
// behavior: an unavailable lock warns and continues, any other failure
// aborts the launch, and a canceled context surfaces the interrupted
// path (FR-005b).
func TestPIDStore_LockAcquisitionSeam(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		cancel  bool
		acquire func(ctx context.Context, path string) (*os.File, error)
		wantErr error
		wantLog string
	}{
		{
			name: "unavailable lock warns and continues",
			acquire: func(context.Context, string) (*os.File, error) {
				return nil, fmt.Errorf("%w: seam injection", errFileLockUnavailable)
			},
			wantErr: nil,
			wantLog: "concurrent invocations may race",
		},
		{
			name: "acquisition failure aborts the launch",
			acquire: func(context.Context, string) (*os.File, error) {
				return nil, errLockSeamFailed
			},
			wantErr: errLockSeamFailed,
		},
		{
			name:   "canceled context aborts the launch",
			cancel: true,
			acquire: func(ctx context.Context, _ string) (*os.File, error) {
				return nil, ctx.Err()
			},
			wantErr: context.Canceled,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			log, buf := newCapturedLogger()
			store := NewPIDStore(filepath.Join(t.TempDir(), "pids.json"), log,
				WithLockAcquisition(test.acquire))

			ctx := context.Background()
			if test.cancel {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}

			err := store.Lock(ctx)

			if test.wantErr == nil {
				if err != nil {
					t.Fatalf("expected the degraded warn-and-continue path, got: %v", err)
				}
			} else if !errors.Is(err, test.wantErr) {
				t.Fatalf("expected the error to wrap %v, got: %v", test.wantErr, err)
			}
			if test.wantLog != "" && !strings.Contains(buf.String(), test.wantLog) {
				t.Errorf("expected the log to contain %q, got: %q", test.wantLog, buf.String())
			}
		})
	}
}

// TestPIDStore_UpdateWithFailedLockStillPersists verifies the
// warn-and-continue behavior of the store update path when the lock
// acquisition seam fails: the update warns that concurrent invocations
// may lose entries, and the change is still persisted (FR-005b).
func TestPIDStore_UpdateWithFailedLockStillPersists(t *testing.T) {
	t.Parallel()

	log, buf := newCapturedLogger()
	path := filepath.Join(t.TempDir(), "pids.json")
	store := NewPIDStore(path, log,
		WithLockAcquisition(func(context.Context, string) (*os.File, error) {
			return nil, errLockSeamFailed
		}))

	entry := trackedProcess{PID: 4242, StartTime: 77}
	store.Put("worker", entry)

	if want := "cannot lock the pid store, concurrent invocations may lose entries"; !strings.Contains(buf.String(), want) {
		t.Errorf("expected the log to contain %q, got: %q", want, buf.String())
	}

	reloaded := NewPIDStore(path, logger.New())
	if err := reloaded.Load(); err != nil {
		t.Fatalf("reload the persisted store: %v", err)
	}
	if pid, ok := reloaded.Get("worker"); !ok || pid != entry.PID {
		t.Errorf("expected the entry %q with pid %d to be persisted, got pid %d, present %v", "worker", entry.PID, pid, ok)
	}
}
