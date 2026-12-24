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
	"syscall"
	"testing"
	"time"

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

	store.Put("sleeper", 4242)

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
	store.Put("kept", 4242)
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
	store.Put("kept", 4242)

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

	store.Put("first", 1)
	store.Put("second", 2)

	if pid, ok := store.Get("first"); !ok || pid != 1 {
		t.Errorf("Get first: got %d, %v, want 1, true", pid, ok)
	}
	if pid, ok := store.Get("second"); !ok || pid != 2 {
		t.Errorf("Get second: got %d, %v, want 2, true", pid, ok)
	}
	if len(store.All()) != 2 {
		t.Errorf("expected 2 entries, got %d", len(store.All()))
	}

	store.Delete("first")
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
	if result != StopResultLeftUntouched {
		t.Errorf("result: got %v, want StopResultLeftUntouched", result)
	}

	// The unrelated process must not be terminated.
	if err := syscall.Kill(cmd.Process.Pid, syscall.Signal(0)); err != nil {
		t.Errorf("the unrelated process was terminated: %v", err)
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
	store.Put("alive", cmd.Process.Pid)
	store.Put("dead", 123456789)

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
	store.Put("gone", 123456789)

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
		store.Put(fmt.Sprintf("filler-%d", i), i+1)
	}

	var waitGroup sync.WaitGroup
	for i := range count {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			store.Put(fmt.Sprintf("cmd-%d", i), i+1)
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
					store.Put(name, 1000+storeIdx*entriesPerStore+j)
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

	store.Put("test-cmd", 42)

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
	store.Put("sleeper", cmd.Process.Pid)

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
		if err := syscall.Kill(pid, syscall.Signal(0)); err != nil {
			if errors.Is(err, syscall.ESRCH) {
				return nil
			}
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

// TestPIDStore_Put_WritesStartTime verifies that the entries written by Put
// carry the start time of the process, so that a later stop can confirm the
// identity of the process.
func TestPIDStore_Put_WritesStartTime(t *testing.T) {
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
	store.Put("tracked", cmd.Process.Pid)

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read pid store: %v", err)
	}

	var entries map[string]trackedProcess
	if err := json.Unmarshal(content, &entries); err != nil {
		t.Fatalf("decode pid store: %v", err)
	}
	entry, ok := entries["tracked"]
	if !ok {
		t.Fatalf("expected the entry to be persisted, got %s", content)
	}
	if entry.StartTime == 0 {
		t.Errorf("expected the entry to carry the start time, got %+v", entry)
	}
}
